package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/config"
	"github.com/bukahou/melete/backend/internal/userid"
)

// accountRow 直接从库里读回的账号行。
type accountRow struct {
	Username              string  `db:"username"`
	Kind                  int     `db:"kind"`
	PasswordHash          *string `db:"password_hash"`
	InternalID            *string `db:"internal_id"`
	Email                 *string `db:"email"`
	EmailVerified         bool    `db:"email_verified"`
	UpstreamEmail         *string `db:"upstream_email"`
	UpstreamEmailVerified bool    `db:"upstream_email_verified"`
	DisplayName           *string `db:"display_name"`
	AvatarURL             *string `db:"avatar_url"`
	LoggedIn              bool    `db:"logged_in"`
}

func (e *loginEnv) account(id string) accountRow {
	e.t.Helper()
	var row accountRow
	if err := e.db.Get(&row, `SELECT username, kind, password_hash, internal_id, email, email_verified, upstream_email,
		upstream_email_verified, display_name, avatar_url, last_login_at IS NOT NULL AS logged_in FROM users WHERE id = ?`, userid.UserID(id)); err != nil {
		e.t.Fatalf("读账号 %s: %v", id, err)
	}
	return row
}

func text(s *string) string {
	if s == nil {
		return "<NULL>"
	}
	return *s
}

// 第一次登录自动建号，再次登录进同一个账号并刷新资料；用户名取自显示名，⛔ 不露出邮箱。
func TestDirectLoginFirstThenAgainIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	who := e.person("alice")
	landing := e.browser().signIn(e.google, who, "/banks/x?tab=1")
	if next := landing.Query().Get("next"); next != "/banks/x?tab=1" {
		t.Errorf("带回的 next = %q", next)
	}
	first := e.redeem(landing)

	row := e.account(first.accountID)
	if row.Kind != account.KindThirdParty || row.PasswordHash != nil || text(row.InternalID) == "<NULL>" || !row.LoggedIn {
		t.Errorf("新账号：种类 %d，有口令 %v，有稳定键 %v，记了登录时间 %v", row.Kind, row.PasswordHash != nil, row.InternalID != nil, row.LoggedIn)
	}
	if row.Email != nil || row.EmailVerified || text(row.UpstreamEmail) != who.Email || !row.UpstreamEmailVerified {
		t.Errorf("上游的邮箱只能写 upstream_email：email=%s verified=%v upstream=%s/%v", text(row.Email), row.EmailVerified, text(row.UpstreamEmail), row.UpstreamEmailVerified)
	}
	if row.Username != who.Name || text(row.DisplayName) != who.Name || text(row.AvatarURL) != who.Picture {
		t.Errorf("新账号的资料：用户名 %q，显示名 %q，头像 %q", row.Username, text(row.DisplayName), text(row.AvatarURL))
	}
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND device_info = 'oidc/web'", userid.UserID(first.accountID)); n != 1 {
		t.Errorf("oidc/web 的会话 %d 条，期望 1", n)
	}

	who.Name, who.Picture, who.Email = "改了名字", "https://img.example.test/new", "mail-new-"+e.tag+"@example.test"
	again := e.opened(e.browser().signIn(e.google, who, nativeReturn+"?then=/me"))
	if again.accountID != first.accountID {
		t.Errorf("再次登录进了账号 %s，第一次是 %s", again.accountID, first.accountID)
	}
	refreshed := e.account(first.accountID)
	if text(refreshed.DisplayName) != who.Name || text(refreshed.AvatarURL) != who.Picture || text(refreshed.UpstreamEmail) != who.Email || refreshed.Username != row.Username {
		t.Errorf("再次登录后的资料：%q %q %q，用户名 %q", text(refreshed.DisplayName), text(refreshed.AvatarURL), text(refreshed.UpstreamEmail), refreshed.Username)
	}
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND device_info = 'oidc/ios'", userid.UserID(first.accountID)); n != 1 {
		t.Errorf("oidc/ios 的会话 %d 条，期望 1", n)
	}
	if n := e.accounts(); n != 1 {
		t.Errorf("两次登录之后有 %d 个账号", n)
	}
}

// 网页拿到的票据只能换一次。
func TestDirectLoginTicketWorksOnceIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	landing := e.browser().signIn(e.google, e.person("ticket"), "")
	if landing.Query().Has("next") {
		t.Errorf("没带 next 却回来了 %q", landing.Query().Get("next"))
	}
	e.redeem(landing)
	if status, body := e.call(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": landing.Query().Get("ticket")}); status != http.StatusUnauthorized {
		t.Errorf("同一张票据又换了一次：%d %s，期望 401", status, body)
	}
}

// 同一个新来的人在几个浏览器里同时登录：都登得进，只有一个账号、一条身份。
func TestDirectLoginConcurrentFirstLoginIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	who := e.person("race")
	const browsers = 6
	var (
		wg       sync.WaitGroup
		start    = make(chan struct{})
		landings = make([]*url.URL, browsers)
		errs     = make([]error, browsers)
	)
	for i := range browsers {
		// 先各自走到「上游已同意、还没回调」，再一起回来：撞的就是建号那一步
		b := e.browser()
		callback := b.approve(e.google, b.leave(nativeReturn), who)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			landings[i], errs[i] = b.open(callback.String())
		}()
	}
	close(start)
	wg.Wait()
	accounts := map[string]bool{}
	for i, landing := range landings {
		if errs[i] != nil {
			t.Fatalf("第 %d 个浏览器：%v", i, errs[i])
		}
		accounts[e.opened(landing).accountID] = true
	}
	if len(accounts) != 1 || e.accounts() != 1 {
		t.Errorf("登进了 %d 个账号，库里有 %d 个；期望都是 1", len(accounts), e.accounts())
	}
	if n := e.count("SELECT COUNT(*) FROM upstream_identities WHERE subject = ?", who.Key); n != 1 {
		t.Errorf("留下 %d 条身份，期望 1", n)
	}
}

// 登录之后能回到哪里：本站路径与 App 的回调；外站地址与近似的写法一律丢掉，票据只会落到自己的网页。
func TestDirectLoginReturnTargetsIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	who := e.person("next")
	for next, want := range map[string]struct{ base, next string }{
		"/banks/x?tab=1":              {webOrigin + "/auth/callback", "/banks/x?tab=1"},
		nativeReturn:                  {nativeReturn, ""},
		nativeReturn + "?then=/me":    {nativeReturn, ""},
		"https://evil.example.test/":  {webOrigin + "/auth/callback", ""},
		"//evil.example.test":         {webOrigin + "/auth/callback", ""},
		"melete://auth/callback.evil": {webOrigin + "/auth/callback", ""},
		"/auth/callback?attempt=a1":   {webOrigin + "/auth/callback", ""},
	} {
		landing := e.browser().signIn(e.google, who, next)
		base, _, _ := strings.Cut(landing.String(), "?")
		base, _, _ = strings.Cut(base, "#")
		if base != want.base || landing.Query().Get("next") != want.next {
			t.Errorf("next=%q：落在 %s，带回 next=%q；期望 %q，%q", next, base, landing.Query().Get("next"), want.base, want.next)
		}
		if strings.Contains(next, "attempt") && (landing.Query().Get("attempt") != "a1" || landing.Query().Get("ticket") == "") {
			t.Errorf("网页挂在回调地址上的没有原样带回：%s", landing.Redacted())
		}
	}
}

// 用户在上游取消：送回发起方。
func TestDirectLoginCancelledIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	for next, want := range map[string]string{
		"/banks/x":                  webOrigin + "/auth/login?oidc_error=cancelled",
		"/auth/callback?attempt=a1": webOrigin + "/auth/callback?attempt=a1&oidc_error=cancelled",
		nativeReturn:                nativeReturn + "?oidc_error=cancelled",
	} {
		b := e.browser()
		landsOn(t, b.cancel(b.leave(next)), want)
	}
	if n := e.accounts(); n != 0 {
		t.Errorf("取消之后有 %d 个账号", n)
	}
}

// 往返状态对不上（同一个回调再打开一次、换了浏览器、乱填的状态）：只能落到网页的登录页，这时不知道发起方是谁。
func TestDirectLoginStateMismatchIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	want := webOrigin + "/auth/login?oidc_error=state"
	b := e.browser()
	callback := b.approve(e.google, b.leave(nativeReturn), e.person("state"))
	landsOn(t, e.browser().mustOpen(callback.String()), want) // 别的浏览器拿到这个回调地址
	e.opened(b.mustOpen(callback.String()))
	landsOn(t, b.mustOpen(callback.String()), want) // 本人再打开一次
	landsOn(t, b.mustOpen(e.url+apiBase+"/auth/federation/google/callback?code=x&state=made-up"), want)
}

// 停用、软删的账号登不进，也不留下能用的会话。
func TestDirectLoginDisabledAccountIntegration(t *testing.T) {
	for label, disable := range map[string]string{
		"停用": "UPDATE users SET status = 3 WHERE id = ?",
		"软删": "UPDATE users SET deleted_at = UTC_TIMESTAMP() WHERE id = ?",
	} {
		t.Run(label, func(t *testing.T) {
			e := newLoginEnv(t, loginOptions{})
			who := e.person("banned")
			in := e.opened(e.browser().signIn(e.google, who, nativeReturn))
			if _, err := e.db.Exec(disable, userid.UserID(in.accountID)); err != nil {
				t.Fatal(err)
			}
			landsOn(t, e.browser().signIn(e.google, who, nativeReturn), nativeReturn+"?oidc_error=banned")
			landsOn(t, e.browser().signIn(e.google, who, "/banks/x"), webOrigin+"/auth/login?oidc_error=banned")
			if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", userid.UserID(in.accountID)); n != 1 {
				t.Errorf("会话变成 %d 条，期望仍是停用之前的 1 条", n)
			}
		})
	}
}

// 上游取不到：服务照常起来，点登录回到发起方并说明暂时不可用。
func TestDirectLoginUpstreamDownIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{googleDown: true})
	landsOn(t, e.browser().leave("/banks/x"), webOrigin+"/auth/login?oidc_error=upstream")
	landsOn(t, e.browser().leave(nativeReturn), nativeReturn+"?oidc_error=upstream")
}

// 没配 Google：直连的两个地址说明暂时不可用，不是 404；登录照旧走 akasha。
func TestDirectLoginNotConfiguredIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{route: config.SocialLoginAkasha, googleOff: true})
	for path, want := range map[string]string{
		"/auth/federation/google/start?next=/banks/x":                   webOrigin + "/auth/login?oidc_error=upstream",
		"/auth/federation/google/start?next=" + nativeReturn:            nativeReturn + "?oidc_error=upstream",
		"/auth/federation/google/start?next=https://evil.example.test":  webOrigin + "/auth/login?oidc_error=upstream",
		"/auth/federation/google/callback?code=x&state=y&next=/banks/x": webOrigin + "/auth/login?oidc_error=upstream",
	} {
		landsOn(t, e.browser().mustOpen(e.url+apiBase+path), want)
	}
	e.redeem(e.browser().signIn(e.akasha, e.person("legacy"), ""))
}

// 开关是 akasha 时，原来那条往返照旧：建号、再次登录、取消、状态失效、回到哪里。
func TestAkashaLoginUnchangedIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{route: config.SocialLoginAkasha})
	who := e.person("legacy")
	b := e.browser()
	authorize := b.leave("/banks/x?tab=1")
	if !strings.HasPrefix(authorize.String(), e.akasha.URL+"/authorize?") || authorize.Query().Get("redirect_uri") != e.url+apiBase+"/auth/oidc/callback" {
		t.Fatalf("出发去了 %s", authorize.Redacted())
	}
	landing := b.mustOpen(b.approve(e.akasha, authorize, who).String())
	if next := landing.Query().Get("next"); next != "/banks/x?tab=1" {
		t.Errorf("带回的 next = %q", next)
	}
	first := e.redeem(landing)
	row := e.account(first.accountID)
	if row.Kind != account.KindThirdParty || row.InternalID != nil || row.Username != who.Name || text(row.UpstreamEmail) != who.Email {
		t.Errorf("建出的账号：种类 %d，稳定键 %s，用户名 %q，上游邮箱 %s", row.Kind, text(row.InternalID), row.Username, text(row.UpstreamEmail))
	}
	if again := e.opened(e.browser().signIn(e.akasha, who, nativeReturn)); again.accountID != first.accountID {
		t.Errorf("再次登录进了 %s，期望 %s", again.accountID, first.accountID)
	}
	if n := e.count("SELECT COUNT(*) FROM upstream_identities WHERE subject = ?", who.Key); n != 0 {
		t.Errorf("往直连上游的身份表里写了 %d 行", n)
	}
	for next, want := range map[string]string{
		"https://evil.example.test/": webOrigin + "/auth/login?oidc_error=cancelled",
		nativeReturn:                 nativeReturn + "?oidc_error=cancelled",
	} {
		b := e.browser()
		landsOn(t, b.cancel(b.leave(next)), want)
	}
	landsOn(t, e.browser().mustOpen(e.url+apiBase+"/auth/oidc/callback?code=x&state=made-up"), webOrigin+"/auth/login?oidc_error=state")
}

// 停用的账号经 akasha 也进不来：App 与网页都按 banned 送回，不交令牌，也不留下能用的会话。
func TestAkashaLoginDisabledAccountIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{route: config.SocialLoginAkasha})
	who := e.person("banned")
	in := e.opened(e.browser().signIn(e.akasha, who, nativeReturn))
	if _, err := e.db.Exec("UPDATE users SET status = 3 WHERE id = ?", userid.UserID(in.accountID)); err != nil {
		t.Fatal(err)
	}
	landsOn(t, e.browser().signIn(e.akasha, who, nativeReturn), nativeReturn+"?oidc_error=banned")
	landsOn(t, e.browser().signIn(e.akasha, who, "/banks/x"), webOrigin+"/auth/login?oidc_error=banned")
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND revoked_at IS NULL", userid.UserID(in.accountID)); n != 1 {
		t.Errorf("没吊销的会话有 %d 条，期望只有停用之前的 1 条", n)
	}
}

// 切换开关的那一刻正在途中的登录，两个方向都能走完。
func TestLoginInFlightSurvivesSwitchIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{route: config.SocialLoginAkasha})
	viaAkasha, viaGoogle := e.browser(), e.browser()
	akashaCallback := viaAkasha.approve(e.akasha, viaAkasha.leave(nativeReturn), e.person("old-way"))
	e.deploy(loginOptions{route: config.SocialLoginGoogle})
	e.opened(viaAkasha.mustOpen(akashaCallback.String()))

	googleCallback := viaGoogle.approve(e.google, viaGoogle.leave(nativeReturn), e.person("new-way"))
	e.deploy(loginOptions{route: config.SocialLoginAkasha})
	e.opened(viaGoogle.mustOpen(googleCallback.String()))
}

// ⭐ 老账号：先前经 akasha 登录过、又在直连上游的身份表里补了一行的，两条路进同一个账号，做题记录还在；没补的建新账号。
func TestExistingAccountKeepsItsRecordsIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{route: config.SocialLoginAkasha})
	slug, questionID := e.publicQuestion()
	mapped, unmapped := e.person("mapped"), e.person("unmapped")
	before := e.redeem(e.browser().signIn(e.akasha, mapped, ""))
	left := e.redeem(e.browser().signIn(e.akasha, unmapped, ""))
	if status, body := e.call(http.MethodPost, "/attempts", before.access, map[string]any{"questionId": questionID, "chosen": "A"}); status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("交一次作答：%d %s", status, body)
	}

	// 同一个人在 Google 的编号与在 akasha 的不同
	onGoogle := mapped
	onGoogle.Key += "-google"
	if _, err := e.db.Exec(`INSERT INTO upstream_identities (provider, subject, user_id, created_at) VALUES ('google', ?, ?, UTC_TIMESTAMP())`,
		onGoogle.Key, userid.UserID(before.accountID)); err != nil {
		t.Fatal(err)
	}
	e.deploy(loginOptions{route: config.SocialLoginGoogle})
	after := e.redeem(e.browser().signIn(e.google, onGoogle, ""))
	if after.accountID != before.accountID {
		t.Fatalf("经 Google 登录进了 %s，期望原来的 %s", after.accountID, before.accountID)
	}
	if n := e.attemptsSeenBy(after.access, slug); n != 1 {
		t.Errorf("登进来看到 %d 次作答，期望 1", n)
	}
	if row := e.account(after.accountID); row.InternalID != nil {
		t.Error("登录给老账号补上了稳定键")
	}

	fresh := unmapped
	fresh.Key += "-google"
	stranger := e.redeem(e.browser().signIn(e.google, fresh, ""))
	if stranger.accountID == left.accountID || stranger.accountID == before.accountID {
		t.Error("没补过的人登进了已有的账号")
	}
	if n := e.attemptsSeenBy(stranger.access, slug); n != 0 {
		t.Errorf("新账号看到了 %d 次作答", n)
	}
	if username := e.account(stranger.accountID).Username; !strings.HasPrefix(username, unmapped.Name+"_") {
		t.Errorf("显示名相同时的用户名 = %q，期望加了随机后缀", username)
	}

	// 退回去：原来那条路仍进原来的账号
	e.deploy(loginOptions{route: config.SocialLoginAkasha})
	if back := e.redeem(e.browser().signIn(e.akasha, mapped, "")); back.accountID != before.accountID {
		t.Errorf("退回之后进了 %s，期望 %s", back.accountID, before.accountID)
	}
	if n := e.accounts(); n != 3 {
		t.Errorf("一共 %d 个账号，期望 3", n)
	}
}

// publicQuestion 建一个公开题库与其中一道题。
func (e *loginEnv) publicQuestion() (slug string, questionID int64) {
	e.t.Helper()
	slug = fmt.Sprintf("t-login-%d", time.Now().UnixNano()%1e9)
	insert := func(query string, args ...any) int64 {
		res, err := e.db.Exec(query, args...)
		if err != nil {
			e.t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	bankID := insert(`INSERT INTO bank (slug, name, locale, kind, visibility) VALUES (?, ?, 'zh', 'cert', 'public')`, slug, slug)
	questionID = insert(`INSERT INTO question (bank_id, external_no, stem, kind, pick_count) VALUES (?, 1, '题干', 'single', 1)`, bankID)
	insert(`INSERT INTO choice (question_id, label, body) VALUES (?, 'A', '甲'), (?, 'B', '乙')`, questionID, questionID)
	e.t.Cleanup(func() {
		_, _ = e.db.Exec(`DELETE FROM choice WHERE question_id = ?`, questionID)
		_, _ = e.db.Exec(`DELETE FROM question WHERE id = ?`, questionID)
		_, _ = e.db.Exec(`DELETE FROM bank WHERE id = ?`, bankID)
	})
	return slug, questionID
}

func (e *loginEnv) attemptsSeenBy(access, slug string) int {
	e.t.Helper()
	status, body := e.call(http.MethodGet, "/me/progress?bank="+slug, access, nil)
	var progress struct{ AttemptCount int }
	if err := json.Unmarshal(body, &progress); status != http.StatusOK || err != nil {
		e.t.Fatalf("读学习进度：%d %s（%v）", status, body, err)
	}
	return progress.AttemptCount
}

// 授权码、往返状态、令牌、稳定键、上游编号、邮箱不进日志；走一遍成功、失败与撞约束。
func TestLoginSecretsStayOutOfLogsIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	who := e.person("secret")
	secrets := map[string]string{}
	remember := func(label, value string) {
		if len(value) < 8 {
			t.Fatalf("%s 太短，搜它说明不了什么", label)
		}
		secrets[label] = value
	}
	b := e.browser()
	authorize := b.leave(nativeReturn)
	remember("状态", authorize.Query().Get("state"))
	remember("nonce", authorize.Query().Get("nonce"))
	callback := b.approve(e.google, authorize, who)
	remember("授权码", callback.Query().Get("code"))
	in := e.opened(b.mustOpen(callback.String()))
	remember("访问令牌", in.access)
	remember("续期令牌", in.refresh)
	remember("稳定键", text(e.account(in.accountID).InternalID))
	remember("上游编号", who.Key)
	remember("邮箱", who.Email)
	remember("客户端密钥", e.google.ClientSecret)
	b.mustOpen(callback.String()) // 状态失效那条路
	remember("票据", e.browser().signIn(e.google, who, "").Query().Get("ticket"))

	// 撞稳定键：身份行没了、账号行还在，这个人再来登录 —— 数据库报唯一约束冲突，原文里带着那个值
	if _, err := e.db.Exec("DELETE FROM upstream_identities WHERE subject = ?", who.Key); err != nil {
		t.Fatal(err)
	}
	e.opened(e.browser().signIn(e.google, who, nativeReturn))

	// 出错那条路：身份指向一个不是第三方的账号
	if _, err := e.db.Exec("UPDATE users SET kind = 0 WHERE username LIKE ?", e.tag+"%"); err != nil {
		t.Fatal(err)
	}
	landsOn(t, e.browser().signIn(e.google, who, nativeReturn), nativeReturn+"?oidc_error=application")

	logs := e.logs.String()
	for label, value := range secrets {
		for _, form := range []string{value, url.QueryEscape(value)} {
			if strings.Contains(logs, form) {
				t.Errorf("%s 进了日志", label)
			}
		}
	}
	// 对照：该有的都在 —— 搜不到不是因为没收到日志
	for _, want := range []string{
		`"event":"upstream.signed_in"`, `"event":"upstream.failed"`, `"reason":"state"`, `"reason":"internal"`,
		`"provider":"google"`, `"event":"account.stable_key_randomized"`, in.accountID,
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("对照失效：日志里没有 %s", want)
		}
	}
}

// 公网地址写错路径、根密钥太短，都起不来；走 akasha 时没有公网地址照常起得来。
func TestNewAppRejectsBrokenLoginConfigIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	assemble := func(change func(*config.Config)) error {
		cfg := e.config(loginOptions{})
		change(cfg)
		_, err := newApp(context.Background(), cfg, e.db, e.externals(loginOptions{}), e.log)
		return err
	}
	for label, breakIt := range map[string]func(*config.Config){
		"公网地址没有路径":          func(c *config.Config) { c.APIPublicBase = e.url },
		"公网地址路径不对":          func(c *config.Config) { c.APIPublicBase = e.url + "/api/v2" },
		"公网地址路径不对，走 akasha": func(c *config.Config) { c.APIPublicBase, c.SocialLogin = e.url+"/api", config.SocialLoginAkasha },
		"根密钥太短":             func(c *config.Config) { c.JWTSecret = "short" },
	} {
		if err := assemble(breakIt); err == nil {
			t.Errorf("%s：装配成功了", label)
		}
	}
	for label, change := range map[string]func(*config.Config){
		"配齐": func(*config.Config) {},
		"走 akasha，没有公网地址，配了 Google": func(c *config.Config) { c.APIPublicBase, c.SocialLogin = "", config.SocialLoginAkasha },
		"走 akasha，什么都没配": func(c *config.Config) {
			c.APIPublicBase, c.GoogleClientID, c.GoogleClientSecret, c.SocialLogin = "", "", "", config.SocialLoginAkasha
		},
	} {
		if err := assemble(change); err != nil {
			t.Errorf("%s：%v", label, err)
		}
	}
}

// 用 id_token 换令牌的端点已经没有了：登录过的人打过去是 404，匿名的过不了认证。
func TestIDTokenExchangeIsGoneIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	in := e.opened(e.browser().signIn(e.google, e.person("sso"), nativeReturn))
	for access, want := range map[string]int{in.access: http.StatusNotFound, "": http.StatusUnauthorized} {
		if status, _ := e.call(http.MethodPost, "/auth/sso", access, map[string]string{"idToken": "x"}); status != want {
			t.Errorf("带令牌 = %v：%d，期望 %d", access != "", status, want)
		}
	}
}
