package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/conformance"
	"github.com/bukahou/akasha/pkg/idp/conformance/fakeupstream"
	"github.com/bukahou/akasha/pkg/idp/federation"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/clientsource"
	"github.com/bukahou/melete/backend/internal/config"
	"github.com/bukahou/melete/backend/internal/mailer/smtptest"
	"github.com/bukahou/melete/backend/internal/session"
	"github.com/bukahou/melete/backend/internal/sourcelimit"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 第三方登录的完整往返：浏览器 → 真的路由（newApp 的那一份装配，连真的数据库）→ 假的上游。
// 假上游起两个：一个当 Google，一个当 akasha。

const (
	webOrigin    = "https://web.example.test"
	nativeReturn = "melete://auth/callback"
)

// loginEnv 一套起好的服务 + 两个假上游。
type loginEnv struct {
	t              *testing.T
	db             *sqlx.DB
	google, akasha *fakeupstream.Server
	mail           *smtptest.Server // 收信端：寄出去的信都到这里
	url            string           // 服务的地址，不带路径
	tag            string           // 本用例独有：上游编号、显示名（⇒ 用户名）都以它开头
	logs           *lockedBuffer
	log            *slog.Logger
	handler        atomic.Pointer[http.Handler]
	app            *app      // 正在跑的那一份装配
	started        time.Time // 用例开始的时刻，到秒
}

type loginOptions struct {
	route config.SocialLoginRoute
	// googleOff 没配 Google 客户端
	googleOff bool
	// googleDown Google 从一开始就连不上
	googleDown bool
	// passwordOff 密码登录没打开
	passwordOff bool
	// password 密码登录的频率额度；零值 = 线上的缺省
	password sourcelimit.Quota
	// registration 谁能注册；空 = 开放
	registration config.RegistrationMode
	// mailOff 没配发信
	mailOff bool
	// mailHourlyLimit 注册与验证邮箱的信每小时几封；0 = 大到碰不到（计数是全站的，几个用例、几次运行共用一份）
	mailHourlyLimit int
	// breached 这个密码在别处泄露过
	breached string
	// breachLookup 换掉泄露检查（查不成的样子）；nil = 只认 breached 的那个假的
	breachLookup localaccount.BreachChecker
}

func newLoginEnv(t *testing.T, opts loginOptions) *loginEnv {
	t.Helper()
	dsn := os.Getenv("MELETE_TEST_DSN")
	if dsn == "" {
		t.Skip("未设 MELETE_TEST_DSN，跳过")
	}
	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		t.Fatalf("连接: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := &loginEnv{
		t: t, db: db, google: fakeupstream.New(t), akasha: fakeupstream.New(t), mail: smtptest.New(t),
		tag: fmt.Sprintf("rt%d", time.Now().UnixNano()), logs: &lockedBuffer{},
		started: time.Now().UTC().Truncate(time.Second),
	}
	e.log = slog.New(slog.NewJSONHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	previous := slog.Default()
	slog.SetDefault(e.log)
	t.Cleanup(func() { slog.SetDefault(previous) })
	t.Cleanup(e.deleteRows)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*e.handler.Load()).ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	e.url = srv.URL
	e.deploy(opts)
	return e
}

// config 一份配齐的配置；用例按需要改。
func (e *loginEnv) config(opts loginOptions) *config.Config {
	cfg := &config.Config{
		JWTSecret: strings.Repeat("x", 32), VerificationPepper: strings.Repeat("x", 16),
		OIDCIssuer: e.akasha.URL, OIDCClientID: e.akasha.ClientID, OIDCClientSecret: e.akasha.ClientSecret,
		OIDCRedirectURL: e.url + apiBase + "/auth/oidc/callback", WebOrigin: webOrigin, APIPublicBase: e.url + apiBase,
		SocialLogin: opts.route, GoogleClientID: e.google.ClientID, GoogleClientSecret: e.google.ClientSecret,
		PasswordLogin: "on",
		// 用例里的请求都不带来源地址，限不到；专门测限频率的用例自己改
		LimitPasswordLogin: sourcelimit.Quota{PerMinute: 30, Burst: 30}, LimitSocialStart: sourcelimit.Quota{PerMinute: 60, Burst: 60},
		LimitRegistration: sourcelimit.Quota{PerMinute: 30, Burst: 30}, LimitRecovery: sourcelimit.Quota{PerMinute: 30, Burst: 30},
		SMTPHost: e.mail.Host, SMTPPort: e.mail.Port, SMTPUsername: smtptest.Username, SMTPPassword: smtptest.Password, SMTPFrom: "noreply@example.test",
		MailHourlyLimit: 1_000_000, Registration: config.RegistrationOpen,
	}
	if cfg.SocialLogin == "" {
		cfg.SocialLogin = config.SocialLoginGoogle
	}
	if opts.passwordOff {
		cfg.PasswordLogin = ""
	}
	if opts.password != (sourcelimit.Quota{}) {
		cfg.LimitPasswordLogin = opts.password
	}
	if opts.registration != "" {
		cfg.Registration = opts.registration
	}
	if opts.mailOff {
		cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom = "", 0, "", "", ""
	}
	if opts.mailHourlyLimit != 0 {
		cfg.MailHourlyLimit = opts.mailHourlyLimit
	}
	if opts.googleOff {
		cfg.GoogleClientID, cfg.GoogleClientSecret = "", ""
	}
	return cfg
}

// deploy 用这份配置装配一遍，换掉正在跑的那一份（地址不变）—— 等于改了配置重启一次。
func (e *loginEnv) deploy(opts loginOptions) {
	e.t.Helper()
	e.deployConfig(e.config(opts), opts)
}

func (e *loginEnv) deployConfig(cfg *config.Config, opts loginOptions) {
	e.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	e.t.Cleanup(cancel)
	app, err := newApp(ctx, cfg, e.db, e.externals(opts), e.log)
	if err != nil {
		e.t.Fatalf("装配: %v", err)
	}
	app.runBackground(ctx, e.log)
	e.app = app
	e.handler.Store(&app.handler)
}

// openDatabase 用同一个账号连另一个库。
func (e *loginEnv) openDatabase(name string) *sqlx.DB {
	e.t.Helper()
	dsn, err := mysql.ParseDSN(os.Getenv("MELETE_TEST_DSN"))
	if err != nil {
		e.t.Fatal(err)
	}
	dsn.DBName = name
	db, err := sqlx.Connect("mysql", dsn.FormatDSN())
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = db.Close() })
	return db
}

// sessions 与线上同一把根密钥的会话表，给自己装配 auth.Service 的用例。
func (e *loginEnv) sessions() *session.Store {
	e.t.Helper()
	store, err := session.NewStore(e.db, e.config(loginOptions{}).JWTSecret)
	if err != nil {
		e.t.Fatal(err)
	}
	return store
}

func (e *loginEnv) externals(opts loginOptions) externals {
	out := externals{google: e.fakeGoogle(opts), breach: fakeBreaches{opts.breached}, mailRoots: e.mail.Roots}
	if opts.breachLookup != nil {
		out.breach = opts.breachLookup
	}
	return out
}

// fakeBreaches 不出网的泄露检查：只有 password 这一个泄露过（空 = 什么都没泄露过）。
type fakeBreaches struct{ password string }

func (f fakeBreaches) Check(_ context.Context, password string) (localaccount.BreachResult, error) {
	if f.password != "" && password == f.password {
		return localaccount.BreachResult{Verdict: localaccount.BreachFound, Count: 3}, nil
	}
	return localaccount.BreachResult{Verdict: localaccount.BreachClean}, nil
}

func (fakeBreaches) Kind() string { return "none" }

func (e *loginEnv) fakeGoogle(opts loginOptions) upstreamFactory {
	return func(clientID, clientSecret string) federation.OIDCUpstream {
		upstream := federation.Google(clientID, clientSecret)
		upstream.IssuerURL = e.google.URL
		if opts.googleDown {
			upstream.IssuerURL = "http://" + closedAddr(e.t)
		}
		return upstream
	}
}

// mineOnly 本用例建的账号；mine 是它的参数。⚠️ 名字是中文的，内部的用户名里没有本用例的标记，邮箱里一定有。
const mineOnly = "(username LIKE ? OR email LIKE ?)"

func (e *loginEnv) mine() []any { return []any{e.tag + "%", e.tag + "%"} }

// deleteRows 只删本用例建的：用户名（或邮箱）与上游编号都带着它的标记。
func (e *loginEnv) deleteRows() {
	mine := "SELECT id FROM users WHERE " + mineOnly
	var ids [][]byte
	_ = e.db.Select(&ids, mine, e.mine()...)
	for _, raw := range ids {
		if id, err := userid.Decode(raw); err == nil {
			_, _ = e.db.Exec("DELETE FROM idp_local_epochs WHERE epoch_key = ?", id)
			_, _ = e.db.Exec("DELETE FROM idp_local_codes WHERE subject LIKE ? OR payload LIKE ?", "%"+id+"%", "%"+id+"%")
		}
	}
	_, _ = e.db.Exec("DELETE FROM idp_local_codes WHERE subject LIKE ?", "%"+e.tag+"%") // 注册的验证码记在邮箱名下
	// 失败计数的键：登录名、它折叠大小写之后的写法（前面有别的字节），与本用例独有的来源
	_, _ = e.db.Exec("DELETE FROM idp_local_counters WHERE counter_key LIKE ? OR counter_key LIKE ?", "%"+e.tag+"%", "%"+e.network()+"%")
	_, _ = e.db.Exec("DELETE FROM mail_deliveries WHERE sent_at >= ?", e.started) // 没有别的记号：本用例跑的这段时间里记下的
	for _, table := range []string{"user_sessions", "attempt", "card", "user_permissions"} {
		_, _ = e.db.Exec("DELETE FROM "+table+" WHERE user_id IN ("+mine+")", e.mine()...)
	}
	for _, table := range []string{"identities", "upstream_identities"} {
		_, _ = e.db.Exec("DELETE FROM "+table+" WHERE subject LIKE ?", e.tag+"%")
	}
	_, _ = e.db.Exec("DELETE FROM users WHERE "+mineOnly, e.mine()...)
}

// person 上游那边的一个人。⭐ 邮箱 @ 前面那段与显示名不同：用户名取自哪一个看得出来。
func (e *loginEnv) person(label string) conformance.TestUser {
	return conformance.TestUser{
		Key: e.tag + "-" + label, Email: "mail-" + e.tag + "-" + label + "@example.test",
		Name: e.tag + "-" + label, Picture: "https://img.example.test/" + label,
	}
}

func (e *loginEnv) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.Get(&n, query, args...); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *loginEnv) accounts() int {
	return e.count("SELECT COUNT(*) FROM users WHERE "+mineOnly, e.mine()...)
}

// ============ 浏览器 ============

// browser 一个有自己 cookie 的浏览器；一步一步走，不自动跟随跳转。
type browser struct {
	e      *loginEnv
	client *http.Client
}

func (e *loginEnv) browser() *browser {
	jar, err := cookiejar.New(nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return &browser{e: e, client: &http.Client{Jar: jar, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// open 打开一个地址，返回它跳去哪里。不是 302 就是错误。
func (b *browser) open(address string) (*url.URL, error) {
	resp, err := b.client.Get(address)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusFound {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("%s: 状态码 %d，期望 302；%s", resp.Request.URL.Path, resp.StatusCode, body)
	}
	return resp.Location()
}

func (b *browser) mustOpen(address string) *url.URL {
	b.e.t.Helper()
	location, err := b.open(address)
	if err != nil {
		b.e.t.Fatal(err)
	}
	return location
}

// leave 从固定入口出发，走到离开本站为止（上游的授权页，或失败时的落点）。
func (b *browser) leave(next string) *url.URL {
	b.e.t.Helper()
	location := b.mustOpen(b.e.url + apiBase + "/auth/oidc/start?next=" + url.QueryEscape(next))
	for strings.HasPrefix(location.String(), b.e.url) {
		location = b.mustOpen(location.String())
	}
	return location
}

// approve 这个人在上游同意登录，返回上游把浏览器送回的回调地址（带授权码）。
func (b *browser) approve(upstream *fakeupstream.Server, authorize *url.URL, who conformance.TestUser) *url.URL {
	b.e.t.Helper()
	upstream.Approve(authorize.Query().Get("state"), who)
	return b.mustOpen(authorize.String())
}

// signIn 走完一次登录，返回最后落在哪（网页或 App 的地址）。
func (b *browser) signIn(upstream *fakeupstream.Server, who conformance.TestUser, next string) *url.URL {
	b.e.t.Helper()
	return b.mustOpen(b.approve(upstream, b.leave(next), who).String())
}

// cancel 在上游的授权页点取消，返回最后落在哪。
func (b *browser) cancel(authorize *url.URL) *url.URL {
	b.e.t.Helper()
	q := url.Values{"error": {"access_denied"}, "state": {authorize.Query().Get("state")}}
	return b.mustOpen(authorize.Query().Get("redirect_uri") + "?" + q.Encode())
}

// ============ 登录之后 ============

// signedIn 客户端拿到的一对令牌，与它属于哪个账号。
type signedIn struct {
	accountID       string
	access, refresh string
}

// redeem 网页那一段：从落点取出票据，像 web 服务端那样去 /auth/refresh 换一对。
func (e *loginEnv) redeem(landing *url.URL) signedIn {
	e.t.Helper()
	ticket := landing.Query().Get("ticket")
	if !strings.HasPrefix(landing.String(), webOrigin+"/auth/callback?") || ticket == "" {
		e.t.Fatalf("没有登录成功，落在 %s", landing.Redacted())
	}
	status, body := e.call(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": ticket})
	if status != http.StatusOK {
		e.t.Fatalf("票据换不到令牌：%d %s", status, body)
	}
	var pair struct{ AccessToken, RefreshToken, AccountId string }
	if err := json.Unmarshal(body, &pair); err != nil {
		e.t.Fatal(err)
	}
	return e.verified(signedIn{pair.AccountId, pair.AccessToken, pair.RefreshToken})
}

// opened App 那一段：令牌直接在落点的 fragment 里。
func (e *loginEnv) opened(landing *url.URL) signedIn {
	e.t.Helper()
	fragment, err := url.ParseQuery(landing.Fragment)
	if err != nil || landing.Scheme != "melete" || fragment.Get("access_token") == "" {
		e.t.Fatalf("没有登录成功，落在 %s（%v）", landing.Redacted(), err)
	}
	if fragment.Get("expires_in") != "900" {
		e.t.Errorf("expires_in = %q，期望 900", fragment.Get("expires_in"))
	}
	access := fragment.Get("access_token")
	return e.verified(signedIn{subjectOf(e.t, access), access, fragment.Get("refresh_token")})
}

// verified 拿令牌真的调一次要登录的接口。
func (e *loginEnv) verified(in signedIn) signedIn {
	e.t.Helper()
	if in.accountID == "" || subjectOf(e.t, in.access) != in.accountID {
		e.t.Fatalf("令牌属于 %q，回答里说是 %q", subjectOf(e.t, in.access), in.accountID)
	}
	if status, body := e.call(http.MethodGet, "/me/profile", in.access, nil); status != http.StatusOK {
		e.t.Fatalf("登录之后调接口：%d %s", status, body)
	}
	return in
}

// network 本用例独有的一段 IPv6 地址（文档专用的 2001:db8::/32 里），到 /48。
func (e *loginEnv) network() string {
	n, _ := strconv.Atoi(e.tag[len(e.tag)-9:])
	return fmt.Sprintf("2001:db8:%x", 0x1000+n/1000%0xe000)
}

// source 本用例独有的第 n 个来源地址，各在不同的 /64。
func (e *loginEnv) source(n int) string { return fmt.Sprintf("%s:%x::7", e.network(), n+1) }

// call 直接调接口（不是浏览器导航），不带来源地址。
func (e *loginEnv) call(method, path, accessToken string, payload any) (int, []byte) {
	e.t.Helper()
	return e.callFrom("", method, path, accessToken, payload)
}

// callFrom 从某个来源地址调接口。
func (e *loginEnv) callFrom(source, method, path, accessToken string, payload any) (int, []byte) {
	e.t.Helper()
	var reqBody io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			e.t.Fatal(err)
		}
		reqBody = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.url+apiBase+path, reqBody)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	if source != "" {
		req.Header.Set(clientsource.Header, source)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp.StatusCode, body
}

// subjectOf 令牌里写着的账号编号（不验签：验签由真的接口做）。
func subjectOf(t *testing.T, access string) string {
	t.Helper()
	parts := strings.Split(access, ".")
	if len(parts) != 3 {
		t.Fatal("access token 不是 JWT")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims struct{ Sub string }
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	return claims.Sub
}

func landsOn(t *testing.T, landing *url.URL, want string) {
	t.Helper()
	if landing.String() != want {
		t.Errorf("落在 %s，期望 %s", landing, want)
	}
}

// lockedBuffer 能被并发写的缓冲。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// closedAddr 一个没有人在听的本机地址。
func closedAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}
