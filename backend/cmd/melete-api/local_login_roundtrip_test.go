package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/config"
	"github.com/bukahou/melete/backend/internal/identitykernel"
	"github.com/bukahou/melete/backend/internal/session"
	"github.com/bukahou/melete/backend/internal/sourcelimit"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 用户名 + 密码登录，全部经对外的接口、连真的数据库。

const goodPassword = "correct-horse-battery"

// answered 一次密码登录的回答。
type answered struct {
	status     int
	raw        string
	Reason     string
	RetryAfter int
	Device     struct {
		Credential string
		ExpiresIn  int
	}
	AccessToken, RefreshToken, AccountID string
}

func (a answered) in() signedIn { return signedIn{a.AccountID, a.AccessToken, a.RefreshToken} }

// passwordLogin 从 source 登录；device 是这台设备存着的凭据，没有就空着。
func (e *loginEnv) passwordLogin(source, identifier, password, device string) answered {
	e.t.Helper()
	payload := map[string]string{"username": identifier, "password": password, "deviceInfo": "test"}
	if device != "" {
		payload["deviceCredential"] = device
	}
	status, body := e.callFrom(source, http.MethodPost, "/auth/password", "", payload)
	out := answered{status: status, raw: string(body)}
	if err := json.Unmarshal(body, &out); err != nil {
		e.t.Fatalf("%d %s: %v", status, body, err)
	}
	return out
}

func (e *loginEnv) mustLogIn(source, identifier, password, device string) answered {
	e.t.Helper()
	out := e.passwordLogin(source, identifier, password, device)
	if out.status != http.StatusOK {
		e.t.Fatalf("登录：%d %s", out.status, out.raw)
	}
	return out
}

// failUntilLocked 一直输错，直到被锁；返回错了几次。
func (e *loginEnv) failUntilLocked(source, identifier string) (attempts int, last answered) {
	e.t.Helper()
	for attempts = 1; attempts <= 20; attempts++ {
		if last = e.passwordLogin(source, identifier, "wrong-password", ""); last.status == http.StatusTooManyRequests {
			return attempts, last
		}
	}
	e.t.Fatalf("输错 20 次还没被锁：%d %s", last.status, last.raw)
	return 0, last
}

func (e *loginEnv) passwordHash(accountID string) (hash string) {
	e.t.Helper()
	if err := e.db.Get(&hash, "SELECT password_hash FROM users WHERE id = ?", userid.UserID(accountID)); err != nil {
		e.t.Fatal(err)
	}
	return hash
}

func freeQuota() sourcelimit.Quota { return sourcelimit.Quota{PerMinute: 100_000, Burst: 100_000} }

// 旧的 bcrypt 口令照样登录，登录时就地换成 argon2id，之后再登录也行；用户名不分大小写，验证过的邮箱也能登录。
func TestLegacyPasswordIsUpgradedIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	username, id := e.seedPasswordAccount("legacy", goodPassword)
	if !strings.HasPrefix(e.passwordHash(id), "$2") {
		t.Fatal("对照：一开始应是 bcrypt")
	}
	first := e.verified(e.mustLogIn(e.source(0), username, goodPassword, "").in())
	upgraded := e.passwordHash(id)
	if !strings.HasPrefix(upgraded, "$argon2id$") {
		t.Errorf("登录之后没有升级：%.12s", upgraded)
	}
	e.verified(e.mustLogIn(e.source(0), strings.ToUpper(username), goodPassword, "").in())
	if e.passwordHash(id) != upgraded {
		t.Error("已经升级过的不该再换")
	}
	e.mustRenew("升级不算改口令：之前的会话照常", first.refresh)

	email := e.tag + "@example.test"
	e.exec("UPDATE users SET email = ?, email_verified = 0 WHERE id = ?", email, userid.UserID(id))
	if got := e.passwordLogin(e.source(0), email, goodPassword, ""); got.status != http.StatusUnauthorized {
		t.Errorf("没验证过的邮箱不能登录：%d", got.status)
	}
	e.exec("UPDATE users SET email_verified = 1 WHERE id = ?", userid.UserID(id))
	e.mustLogIn(e.source(0), email, goodPassword, "")

	// 会话里记着什么时候认证的、从哪里来；密码登录没有上游
	if n := e.count(`SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND upstream IS NULL AND client_ip = ?
		AND authenticated_at BETWEEN ? AND ?`, userid.UserID(id), e.source(0), time.Now().UTC().Add(-time.Minute), time.Now().UTC().Add(time.Second)); n != 3 {
		t.Errorf("记着认证时刻与来源的会话有 %d 条，期望 3 条", n)
	}
	if n := e.count("SELECT COUNT(*) FROM users WHERE id = ? AND last_login_at IS NOT NULL", userid.UserID(id)); n != 1 {
		t.Error("没记登录时间")
	}
}

// 第三方登录的会话记着上游与认证时刻，两条路都是。
func TestThirdPartySessionKeepsOriginIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	for _, tc := range []struct {
		upstream string
		route    loginOptions
	}{{"google", loginOptions{}}, {"akasha", loginOptions{route: "akasha"}}} {
		e.deploy(tc.route)
		server := e.google
		if tc.upstream == "akasha" {
			server = e.akasha
		}
		in := e.redeem(e.browser().signIn(server, e.person(tc.upstream), ""))
		if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND upstream = ? AND authenticated_at BETWEEN ? AND ?",
			userid.UserID(in.accountID), tc.upstream, time.Now().UTC().Add(-time.Minute), time.Now().UTC().Add(time.Second)); n != 1 {
			t.Errorf("经 %s 登录的会话没记着来历", tc.upstream)
		}
	}
}

// 用户名不存在、密码不对、第三方账号的用户名与邮箱、没有密码的账号、空的、超长的：回答一字不差。
func TestFailedLoginsLookTheSameIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	username, _ := e.seedPasswordAccount("real", goodPassword)
	noPassword, id := e.seedPasswordAccount("nopass", goodPassword)
	e.exec("UPDATE users SET password_hash = NULL WHERE id = ?", userid.UserID(id))
	social := e.device("social")
	who := e.person("social")
	var socialName string
	if err := e.db.Get(&socialName, "SELECT username FROM users WHERE id = ?", userid.UserID(social.accountID)); err != nil {
		t.Fatal(err)
	}
	seen := map[string][]string{}
	tooLong := e.tag + strings.Repeat("x", 300)
	t.Cleanup(func() { // 这两个的计数键里没有本用例的标记
		_, _ = e.db.Exec("DELETE FROM idp_local_counters WHERE counter_key IN ('', ?, ?)", localaccount.BoundCounterKey(tooLong), localaccount.BoundCounterKey("\x00fold:"+tooLong))
	})
	for i, identifier := range []string{username, e.tag + "-nobody", noPassword, socialName, who.Email, "", tooLong, e.tag + "不是-ascii"} {
		got := e.passwordLogin(e.source(i), identifier, "wrong-password", "")
		key := fmt.Sprintf("%d %s", got.status, got.raw)
		seen[key] = append(seen[key], fmt.Sprint(i))
	}
	if len(seen) != 1 {
		t.Fatalf("回答有 %d 种，分得出账号在不在：%v", len(seen), seen)
	}
	for key := range seen {
		if !strings.Contains(key, "401") || !strings.Contains(key, `"reason":"invalid_credentials"`) {
			t.Errorf("回答是 %s", key)
		}
	}
	// 第三方账号哪怕被写上了口令（⛔ 不该有），也不能用密码登进去
	hash := e.passwordHash(e.mustLogIn(e.source(20), username, goodPassword, "").AccountID)
	e.exec("UPDATE users SET password_hash = ? WHERE id = ?", hash, userid.UserID(social.accountID))
	if got := e.passwordLogin(e.source(21), socialName, goodPassword, ""); got.status != http.StatusUnauthorized {
		t.Errorf("用密码登进了第三方账号：%d", got.status)
	}
}

// 停用的：密码对了才说停用，密码不对时与别人一样。
func TestDisabledAccountCannotLogInIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	username, id := e.seedPasswordAccount("banned", goodPassword)
	e.exec("UPDATE users SET status = ? WHERE id = ?", account.StatusBanned, userid.UserID(id))
	if got := e.passwordLogin(e.source(0), username, goodPassword, ""); got.status != http.StatusForbidden || got.Reason != "account_disabled" {
		t.Errorf("%d %s", got.status, got.raw)
	}
	if got := e.passwordLogin(e.source(0), username, "wrong", ""); got.Reason != "invalid_credentials" {
		t.Errorf("密码不对时不能说停用：%s", got.raw)
	}
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", userid.UserID(id)); n != 0 {
		t.Errorf("留下 %d 条会话", n)
	}

	e.exec("UPDATE users SET status = ?, must_change = 1 WHERE id = ?", account.StatusActive, userid.UserID(id))
	if got := e.passwordLogin(e.source(0), username, goodPassword, ""); got.status != http.StatusConflict || got.Reason != "action_required" || got.AccessToken != "" {
		t.Errorf("要先改密码的不能直接进来：%d %s", got.status, got.raw)
	}
}

// 连错到锁住：密码对了也进不来；登录过的设备不受连累；换来源没用；过了时间自己解开；不存在的名字同样会被锁。
func TestLockoutIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	username, _ := e.seedPasswordAccount("target", goodPassword)
	home := e.mustLogIn(e.source(0), username, goodPassword, "")
	if home.Device.Credential == "" || home.Device.ExpiresIn != 180*24*3600 {
		t.Fatalf("登录成功要给设备凭据：%+v", home.Device)
	}

	attempts, locked := e.failUntilLocked(e.source(1), username)
	if attempts != 11 || locked.Reason != "throttled" || locked.RetryAfter < 60 || locked.RetryAfter > 3600 {
		t.Errorf("第 %d 次被锁，回答 %s", attempts, locked.raw)
	}
	if got := e.passwordLogin(e.source(1), username, goodPassword, ""); got.status != http.StatusTooManyRequests {
		t.Errorf("锁着时密码对了也不放行：%d", got.status)
	}
	if got := e.passwordLogin(e.source(2), strings.ToUpper(username), goodPassword, ""); got.status != http.StatusTooManyRequests {
		t.Errorf("换来源、换大小写都没用：%d", got.status)
	}
	if got := e.passwordLogin(e.source(2), username, goodPassword, "made-up.credential"); got.status != http.StatusTooManyRequests {
		t.Errorf("编出来的设备凭据没用：%d", got.status)
	}
	again := e.mustLogIn(e.source(0), username, goodPassword, home.Device.Credential)
	if again.Device.Credential == "" || again.Device.Credential == home.Device.Credential {
		t.Error("每次登录成功都要给新的凭据")
	}
	e.mustRenew("已经登录着的不受影响", home.RefreshToken)
	other, _ := e.seedPasswordAccount("bystander", goodPassword)
	if got := e.passwordLogin(e.source(2), other, goodPassword, home.Device.Credential); got.status != http.StatusOK {
		t.Errorf("别的账号不受影响：%d", got.status)
	}

	// 过了时间：把计数的起点往前挪一小时，等于等了一小时
	e.exec("UPDATE idp_local_counters SET decay_from = decay_from - 3600, first_fail_at = first_fail_at - 3600 WHERE counter_key LIKE ?", "%"+e.tag+"%")
	e.mustLogIn(e.source(1), username, goodPassword, "")

	if n, got := e.failUntilLocked(e.source(3), e.tag+"-ghost"); n != attempts || got.Reason != "throttled" {
		t.Errorf("不存在的名字在第 %d 次被锁，存在的在第 %d 次：看得出账号在不在", n, attempts)
	}
}

// 一个来源错得太多，只拦这个来源；没有来源地址的请求不会把所有人锁在一起；同一个 /64 是一个来源。
func TestSourcesAreIndependentIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	username, _ := e.seedPasswordAccount("a", goodPassword)
	spray := func(source func(i int) string) {
		var wg sync.WaitGroup
		work := make(chan int)
		for range 4 {
			wg.Go(func() {
				for i := range work {
					e.passwordLogin(source(i), fmt.Sprintf("%s-spray-%d", e.tag, i), "wrong-password", "")
				}
			})
		}
		for i := range 56 { // 门槛 50
			work <- i
		}
		close(work)
		wg.Wait()
	}
	block := strings.TrimSuffix(e.source(1), "7") // 同一个 /64 里换着地址
	spray(func(i int) string { return fmt.Sprintf("%s%x", block, i+1) })
	if got := e.passwordLogin(e.source(1), username, goodPassword, ""); got.status != http.StatusTooManyRequests {
		t.Errorf("这个来源合计错了 56 次，应当被拦：%d", got.status)
	}
	e.mustLogIn(e.source(2), username, goodPassword, "")

	spray(func(int) string { return "" })
	e.mustLogIn("", username, goodPassword, "")
	if !strings.Contains(e.logs.String(), "login.ip_source_unavailable") {
		t.Error("认不出来源要留痕")
	}
}

func TestPasswordLoginRateLimitIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: sourcelimit.Quota{PerMinute: 60, Burst: 3}})
	username, _ := e.seedPasswordAccount("a", goodPassword)
	statuses := map[int]int{}
	for range 6 {
		statuses[e.passwordLogin(e.source(0), username, goodPassword, "").status]++
	}
	if statuses[http.StatusTooManyRequests] < 2 {
		t.Errorf("一个来源登录得太快：%v", statuses)
	}
	e.mustLogIn(e.source(1), username, goodPassword, "")
}

// 开关关着：密码登录 404（匿名、带来源、换写法都一样），第三方登录、续期照常。
func TestPasswordLoginSwitchedOffIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{passwordOff: true})
	username, _ := e.seedPasswordAccount("a", goodPassword)
	for range 40 { // 比频率的额度多：关着时也不该看得出这里有东西
		status, body := e.callFrom(e.source(0), http.MethodPost, "/auth/password", "", map[string]string{"username": username, "password": goodPassword})
		if status != http.StatusNotFound {
			t.Fatalf("%d %s", status, body)
		}
	}
	in := e.device("google-user")
	e.mustRenew("第三方登录照常", in.refresh)
}

// ============ 踢人之后多久失效 ============

// gone 从现在起，这张访问令牌过多久不能用了。
func (e *loginEnv) gone(access string) time.Duration {
	e.t.Helper()
	start := time.Now()
	for time.Since(start) < 10*time.Second {
		if status, _ := e.call(http.MethodGet, "/me/profile", access, nil); status == http.StatusUnauthorized {
			return time.Since(start)
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatal("10 秒了还能用")
	return 0
}

func (e *loginEnv) kick(accountID string) {
	e.t.Helper()
	if _, err := e.app.local.Admin.RevokeSessions(context.Background(), kernel.UserID(accountID), "test"); err != nil {
		e.t.Fatal(err)
	}
}

func TestRevokedAccessTokenDiesQuicklyIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	username, id := e.seedPasswordAccount("a", goodPassword)
	login := func() signedIn { return e.verified(e.mustLogIn(e.source(0), username, goodPassword, "").in()) }
	const immediate = 500 * time.Millisecond

	mine, other := login(), login()
	if status, _ := e.call(http.MethodPost, "/auth/sessions/revoke-others", mine.access, nil); status != http.StatusOK {
		t.Fatal(status)
	}
	if d := e.gone(other.access); d > immediate {
		t.Errorf("登出其它设备：%v 之后才失效", d)
	}
	e.verified(mine)

	if status, _ := e.call(http.MethodPost, "/auth/logout", "", map[string]string{"refreshToken": mine.refresh}); status != http.StatusNoContent {
		t.Fatal(status)
	}
	if d := e.gone(mine.access); d > immediate {
		t.Errorf("自己登出：%v 之后才失效", d)
	}

	kicked := login()
	e.kick(id)
	if d := e.gone(kicked.access); d > immediate {
		t.Errorf("踢掉全部：%v 之后才失效", d)
	}
	login() // 刚踢完就登录，令牌当场能用（纪元已经推到下一秒）

	// 改口令
	before := login()
	step, err := e.app.local.Password.Change(context.Background(), localaccount.PasswordChange{UserID: kernel.UserID(id), Current: goodPassword, New: goodPassword + "-2"})
	if err != nil || step == nil {
		t.Fatal(err)
	}
	if d := e.gone(before.access); d > immediate {
		t.Errorf("改口令：%v 之后才失效", d)
	}
	e.mustNotRenew("改口令之前的会话", before.refresh)
	after := e.verified(e.mustLogIn(e.source(0), username, goodPassword+"-2", "").in())
	e.mustRenew("改完马上登录、马上续期", after.refresh)

	// 直接改库停用：没有人通知本进程，最多晚 auth.RevocationLag
	banned := e.verified(e.mustLogIn(e.source(0), username, goodPassword+"-2", "").in())
	e.exec("UPDATE users SET status = ? WHERE id = ?", account.StatusBanned, userid.UserID(id))
	d := e.gone(banned.access)
	t.Logf("直接改库停用：%v 之后失效", d.Round(10*time.Millisecond))
	if d > auth.RevocationLag+immediate {
		t.Errorf("直接改库停用：%v 之后才失效", d)
	}
	e.mustNotRenew("停用之后", banned.refresh)
}

// 重放：偷的那一方手里的访问令牌也马上失效。
func TestReplayKillsAccessTokensIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	stolen := e.device("a")
	thief := e.mustRenew("偷到令牌的一方先续", stolen.refresh)
	e.age(stolen.accountID, session.ReuseGrace+time.Second)
	e.mustNotRenew("本人后到", stolen.refresh)
	if d := e.gone(thief.access); d > 500*time.Millisecond {
		t.Errorf("%v 之后才失效", d)
	}
	e.device("a") // 本人重新登录
}

// ============ 撞在一起 ============

// 几台设备正在不停续期时踢人（并停用），反复几十轮：每一轮踢完，之前与踢的途中签出的令牌都不能用，会话一条不剩。
func TestKickWhileRenewingIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	username, id := e.seedPasswordAccount("a", goodPassword)
	for round := range 30 {
		devices := make([]signedIn, 4)
		for i := range devices {
			devices[i] = e.mustLogIn(e.source(0), username, goodPassword, "").in()
		}
		var mu sync.Mutex
		var issued []signedIn
		var wg sync.WaitGroup
		stop := make(chan struct{})
		for _, device := range devices {
			issued = append(issued, device)
			wg.Go(func() {
				current := device
				for {
					select {
					case <-stop:
						return
					default:
					}
					status, body := e.call(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": current.refresh})
					if status == http.StatusUnauthorized {
						return
					}
					if status != http.StatusOK {
						t.Errorf("第 %d 轮续期：%d %s", round, status, body)
						return
					}
					var pair struct{ AccessToken, RefreshToken, AccountID string }
					_ = json.Unmarshal(body, &pair)
					replaced := current.refresh
					current = signedIn{pair.AccountID, pair.AccessToken, pair.RefreshToken}
					again := signedIn{accountID: pair.AccountID, access: pair.AccessToken}
					// 当作回答丢了、拿换下的那张再来一次：宽限内另签的访问令牌同样要失效
					if status, body := e.call(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": replaced}); status == http.StatusOK {
						_ = json.Unmarshal(body, &pair)
						again.access = pair.AccessToken
					}
					mu.Lock()
					issued = append(issued, current, again)
					mu.Unlock()
				}
			})
		}
		time.Sleep(time.Duration(round%5) * 3 * time.Millisecond)
		if round%2 == 0 { // 停用：先改状态，再踢
			e.exec("UPDATE users SET status = ? WHERE id = ?", account.StatusBanned, userid.UserID(id))
		}
		e.kick(id)
		time.Sleep(5 * time.Millisecond)
		close(stop)
		wg.Wait()
		if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND revoked_at IS NULL", userid.UserID(id)); n != 0 {
			t.Fatalf("第 %d 轮踢完还剩 %d 条会话", round, n)
		}
		for i, one := range issued {
			if status, _ := e.call(http.MethodGet, "/me/profile", one.access, nil); status != http.StatusUnauthorized {
				t.Fatalf("第 %d 轮：%d 张里的第 %d 张踢完还能用（%d）", round, len(issued), i+1, status)
			}
		}
		if round%2 == 0 {
			e.exec("UPDATE users SET status = ? WHERE id = ?", account.StatusActive, userid.UserID(id))
		}
	}
}

// changedRightAfter 内核刚说完「口令对」，口令就换掉了：把那几毫秒的空档固定住。
type changedRightAfter struct {
	auth.PasswordVerifier
	change func()
}

func (c changedRightAfter) WithPassword(ctx context.Context, req localaccount.PasswordSignIn) (*localaccount.Step, error) {
	step, err := c.PasswordVerifier.WithPassword(ctx, req)
	if err == nil {
		c.change()
	}
	return step, err
}

// 口令在「内核核对完」与「会话写进库」之间换掉：这次登录不算，不留会话。同一秒里换的也认得出。
func TestPasswordChangedBeforeSessionIsWrittenIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	username, id := e.seedPasswordAccount("a", goodPassword)
	local := e.app.local
	login := func(change func()) (*auth.Pair, error) {
		svc, err := auth.NewService(auth.Config{
			Accounts: account.NewMySQLRepository(e.db), Sessions: e.sessions(), Passwords: changedRightAfter{local.SignIn, change},
			Evictor: local.Admin, Epochs: local.Epochs, Revocations: local.Revocations, Events: identitykernel.EventLogger(e.log), JWTSecret: strings.Repeat("x", 32),
		})
		if err != nil {
			t.Fatal(err)
		}
		return svc.Login(context.Background(), auth.PasswordLogin{Identifier: username, Password: goodPassword})
	}
	if _, err := login(func() {}); err != nil {
		t.Fatalf("对照：没换时登得进：%v", err)
	}
	pair, err := login(func() {
		if _, err := local.Password.Change(context.Background(), localaccount.PasswordChange{UserID: kernel.UserID(id), Current: goodPassword, New: goodPassword + "-2"}); err != nil {
			t.Fatal(err)
		}
	})
	if pair != nil || localaccount.CodeOf(err) != localaccount.CodeInvalidCredentials {
		t.Errorf("得到 %v %v", pair, err)
	}
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND revoked_at IS NULL", userid.UserID(id)); n != 0 {
		t.Errorf("留下 %d 条旧口令登进来的会话", n)
	}
}

// 登录与改口令撞在一起，反复几十轮，每轮错开一点：改完之后，不能剩下用旧口令登进来的会话。
func TestLoginRacingPasswordChangeIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	username, id := e.seedPasswordAccount("a", goodPassword)
	e.mustLogIn(e.source(0), username, goodPassword, "") // 先升级哈希
	current, outcomes := goodPassword, map[int]int{}
	for round := range 40 {
		next := fmt.Sprintf("%s-%d", goodPassword, round)
		results := make(chan answered, 4)
		var wg sync.WaitGroup
		for i := range cap(results) {
			wg.Go(func() {
				time.Sleep(time.Duration(round*2+i*7) * time.Millisecond)
				results <- e.passwordLogin(e.source(0), username, current, "")
			})
		}
		if _, err := e.app.local.Password.Change(context.Background(), localaccount.PasswordChange{UserID: kernel.UserID(id), Current: current, New: next}); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		close(results)
		if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND revoked_at IS NULL", userid.UserID(id)); n != 0 {
			t.Fatalf("第 %d 轮：改完口令还剩 %d 条旧口令登进来的会话", round, n)
		}
		for one := range results {
			outcomes[one.status]++
			if one.status != http.StatusOK {
				continue
			}
			if status, _ := e.call(http.MethodGet, "/me/profile", one.AccessToken, nil); status != http.StatusUnauthorized {
				t.Fatalf("第 %d 轮：旧口令登录拿到的令牌改完还能用", round)
			}
		}
		current = next
		// 清掉这一轮输错的计数：测的不是锁定
		e.exec("DELETE FROM idp_local_counters WHERE counter_key LIKE ?", "%"+e.tag+"%")
	}
	t.Logf("各种回答的次数：%v", outcomes)
	if outcomes[http.StatusOK] == 0 || outcomes[http.StatusUnauthorized] == 0 {
		t.Error("没有撞上：要么全都赶在前面，要么全都晚了")
	}
}

// ============ 日志 ============

// 走完登录、输错、锁住、续期、重放、登出，日志里搜不到口令、令牌、设备凭据，也搜不到误填进用户名那一格的口令。
func TestLogsHoldNoSecretsIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	username, id := e.seedPasswordAccount("logs", goodPassword)
	secrets := map[string]string{"口令": goodPassword, "误填进用户名的口令": "Typed-Into-Username-" + e.tag, "输错的口令": "wrong-password", "口令哈希": e.passwordHash(id)}
	e.passwordLogin(e.source(0), secrets["误填进用户名的口令"], "x", "")
	first := e.mustLogIn(e.source(0), username, goodPassword, "")
	secrets["设备凭据"], secrets["访问令牌"], secrets["续期令牌"] = first.Device.Credential, first.AccessToken, first.RefreshToken
	e.failUntilLocked(e.source(1), username)
	second := e.mustLogIn(e.source(0), username, goodPassword, first.Device.Credential)
	secrets["第二份设备凭据"] = second.Device.Credential
	next := e.mustRenew("续期", first.RefreshToken)
	secrets["续来的令牌"], secrets["续来的访问令牌"] = next.refresh, next.access
	secrets["回答丢了、另签的访问令牌"] = e.mustRenew("回答丢了再来", first.RefreshToken).access
	secrets["网址里的票据"] = e.browser().signIn(e.google, e.person("logs-web"), "").Query().Get("ticket")
	e.age(id, session.ReuseGrace+time.Second)
	e.mustNotRenew("重放", first.RefreshToken)
	e.call(http.MethodPost, "/auth/logout", "", map[string]string{"refreshToken": second.RefreshToken})

	logs := e.logs.String()
	for label, secret := range secrets {
		if secret == "" {
			t.Fatalf("%s 是空的，搜不出东西", label)
		}
		if strings.Contains(logs, secret) {
			t.Errorf("日志里有%s", label)
		}
	}
	// 对照：该有的都在，说明搜的地方没错
	for _, kind := range []string{"login.allowed", "login.denied", "login.locked", "password.rehashed", "session.reuse_grace", "session.replay_detected", "session.revoked", id, strings.TrimSuffix(e.source(1), "7")} {
		if !strings.Contains(logs, kind) {
			t.Errorf("日志里没有 %s", kind)
		}
	}
}

// ============ 启动 ============

// 内核的表没建好时拒绝启动，说得出缺什么。用一个空的库。
func TestStartupNeedsKernelTablesIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	empty := e.tag + "_empty"
	if _, err := e.db.Exec("CREATE DATABASE " + empty); err != nil {
		t.Skipf("建不了空的库：%v", err)
	}
	t.Cleanup(func() { _, _ = e.db.Exec("DROP DATABASE " + empty) })
	db := e.openDatabase(empty)
	if _, err := newApp(context.Background(), e.config(loginOptions{}), db, e.externals(loginOptions{}), e.log); err == nil || !strings.Contains(err.Error(), "身份内核的表没建好") {
		t.Errorf("得到 %v", err)
	}
}

// 密钥太短也起不来。
func TestStartupRejectsShortKeysIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{}) // 对照：配齐了起得来
	for label, spoil := range map[string]func(*config.Config){
		"根密钥":    func(c *config.Config) { c.JWTSecret = "short" },
		"验证码的密钥": func(c *config.Config) { c.VerificationPepper = "short" },
	} {
		cfg := e.config(loginOptions{googleOff: true, route: config.SocialLoginAkasha})
		spoil(cfg)
		if _, err := newApp(context.Background(), cfg, e.db, e.externals(loginOptions{}), e.log); err == nil {
			t.Errorf("%s太短却起来了", label)
		}
	}
}
