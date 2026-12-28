package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/identitykernel"
	"github.com/bukahou/melete/backend/internal/session"
	"github.com/bukahou/melete/backend/internal/userid"
)

const newPassword = "fresh-horse-battery-2"

// askRecovery 申请找回，交回信里的验证码与链接。
func (e *loginEnv) askRecovery(v visitor, email string) (code, link string) {
	e.t.Helper()
	e.mustPost(http.StatusNoContent, v, "/auth/recovery/code", body{"email": email})
	letter := e.nextLetter(email, map[string]string{"zh": "重设密码", "ja": "パスワードの再設定"}[v.lang])
	return codeIn(e.t, letter), linkIn(e.t, letter)
}

// 找回走完，凭验证码与凭链接各一遍，两种语言：其他设备退出，这台直接登录，旧密码作废，本人收到通知。
// 之前的验证码与链接都作废；另一个标签页拿旧令牌来，不会把刚登录的踢掉。
func TestRecoveryIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	for i, tc := range []struct {
		lang   string
		byLink bool
		notice string
	}{{"zh", false, "密码已重设"}, {"ja", true, "パスワードを再設定しました"}} {
		a := e.localAccount("owner-"+tc.lang, 2)
		v := visitor{source: e.source(i), lang: tc.lang}
		_, earlierLink := e.askRecovery(v, a.email)
		e.later(2 * time.Minute)
		// 换着大小写填，信照样寄到存着的地址
		e.mustPost(http.StatusNoContent, v, "/auth/recovery/code", body{"email": strings.ToUpper(a.email[:4]) + a.email[4:]})
		letter := e.nextLetter(a.email, map[string]string{"zh": "重设密码", "ja": "パスワードの再設定"}[tc.lang])
		code, link := codeIn(t, letter), linkIn(t, letter)
		// 信里的时长取自内核；页面说的（/auth/options 的 recoveryLinkExpiresIn）要与它一样
		if want := map[string]string{"zh": "24 小时内有效", "ja": "24 時間有効"}[tc.lang]; !strings.Contains(letter.Text, want) {
			t.Errorf("链接的有效时长变了，recoveryLinkTTL 要跟着改：\n%s", letter.Text)
		}
		proof := func(password string) body {
			if tc.byLink {
				return body{"link": link, "newPassword": password}
			}
			return body{"email": a.email, "code": code, "newPassword": password}
		}

		// 密码不合格、没交密码（只是打开了页面）都不用掉它
		for password, want := range map[string]string{"": "too_short", "password123": "common", a.username: "same_as_identifier"} {
			if got := e.refused(http.StatusBadRequest, "password_rejected", v, "/auth/recovery/complete", proof(password)); len(got.Problems) == 0 || got.Problems[0].Problem != want {
				t.Errorf("%q：%s", password, got.raw)
			}
		}
		e.refused(http.StatusBadRequest, "invalid_request", v, "/auth/recovery/complete", body{"newPassword": newPassword})
		e.refused(http.StatusBadRequest, "invalid_request", v, "/auth/recovery/complete", body{"email": a.email, "code": code, "link": link, "newPassword": newPassword})
		e.refused(http.StatusBadRequest, "invalid_code", v, "/auth/recovery/complete", body{"email": a.email, "code": wrongCode(code), "newPassword": newPassword})
		if got := e.refused(http.StatusBadRequest, "invalid_code", v, "/auth/recovery/complete", body{"link": link + "x", "newPassword": newPassword}); !strings.Contains(got.Message, "链接") {
			t.Errorf("凭链接的要说链接失效：%s", got.raw)
		}

		done := e.mustPost(http.StatusOK, v, "/auth/recovery/complete", proof(newPassword))
		if done.Session == nil || done.Session.AccountID != a.id || done.Session.Device.Credential == "" {
			t.Fatalf("设好要直接登录：%s", done.raw)
		}
		in := e.verified(done.in())
		e.nextLetter(a.email, tc.notice)
		for n, device := range a.devices {
			if e.works(device.access) {
				t.Errorf("第 %d 台设备还能用", n+1)
			}
			e.mustNotRenew("别的设备、别的标签页拿旧令牌来", a.refresh[n])
		}
		if !e.works(in.access) || e.liveSessions(a.id) != 1 {
			t.Errorf("刚登录的被踢掉了，或留下了别的会话（%d 条）", e.liveSessions(a.id))
		}
		e.mustRenew("刚登录的这台", in.refresh)
		if got := e.passwordLogin(v.source, a.username, goodPassword, ""); got.status != http.StatusUnauthorized {
			t.Errorf("旧密码还能用：%d", got.status)
		}
		e.mustLogIn(v.source, a.username, newPassword, "")

		// 用过一次、密码改过之后：这一封的与更早那一封的都作废
		for label, stale := range map[string]body{
			"回答丢了再交一次":  proof(newPassword + "3"),
			"同一封信里的另一种": {"email": a.email, "code": code, "newPassword": newPassword + "3"},
			"同一封信里的链接":  {"link": link, "newPassword": newPassword + "3"},
			"更早那一封的链接":  {"link": earlierLink, "newPassword": newPassword + "3"},
		} {
			if got := e.post(v, "/auth/recovery/complete", stale); got.status != http.StatusBadRequest || got.Reason != "invalid_code" {
				t.Errorf("%s：%d %s", label, got.status, got.raw)
			}
		}
		e.mustLogIn(v.source, a.username, newPassword, "")
	}
	e.mail.NoMore(100 * time.Millisecond)
}

// 有没有账号回答都一样；没有账号、只有第三方账号、没有密码的、邮箱没验证过的、停用的，都收不到信。
func TestRecoveryDoesNotTellWhoHasAnAccountIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	e.device("social")
	noPassword, unverified, disabled := e.localAccount("nopass", 0), e.localAccount("unverified", 0), e.localAccount("disabled", 0)
	e.exec("UPDATE users SET password_hash = NULL WHERE id = ?", userid.UserID(noPassword.id))
	e.exec("UPDATE users SET email_verified = 0 WHERE id = ?", userid.UserID(unverified.id))
	e.exec("UPDATE users SET status = 3 WHERE id = ?", userid.UserID(disabled.id))
	real := e.localAccount("real", 0)
	want := e.mustPost(http.StatusNoContent, e.visitor(0), "/auth/recovery/code", body{"email": real.email})
	e.nextLetter(real.email, "重设密码")
	for i, email := range []string{e.address("nobody"), e.person("social").Email, noPassword.email, unverified.email, disabled.email, "不是邮箱"} {
		if got := e.post(e.visitor(i+1), "/auth/recovery/code", body{"email": email}); got.status != want.status || got.raw != want.raw {
			t.Errorf("第 %d 个：%d %s", i, got.status, got.raw)
		}
	}
	e.mail.NoMore(500 * time.Millisecond)
}

// 同一个邮箱两边各有一个账号：找回只动本地那个，第三方账号的登录不受影响。
func TestRecoveryLeavesThirdPartyAloneIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	social := e.device("both")
	a := e.localAccount("local", 0)
	email := e.person("both").Email
	e.exec("UPDATE users SET email = ? WHERE id = ?", email, userid.UserID(a.id))
	_, link := e.askRecovery(e.visitor(0), email)
	done := e.mustPost(http.StatusOK, e.visitor(0), "/auth/recovery/complete", body{"link": link, "newPassword": newPassword})
	if done.Session.AccountID != a.id {
		t.Fatalf("找回到了 %s", done.Session.AccountID)
	}
	if !e.works(social.access) || e.count("SELECT COUNT(*) FROM users WHERE id = ? AND password_hash IS NULL", userid.UserID(social.accountID)) != 1 {
		t.Error("动到了第三方账号")
	}
	e.mustRenew("第三方账号照常", social.refresh)
}

// 登录过的设备：验证码记在它自己名下，别人把同一个邮箱的名额用光、把码试废都碰不到它。没带凭据的另一台用不了它的码，用链接可以。
func TestRecoveryOnKnownDeviceIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	a := e.localAccount("owner", 1)
	home := visitor{source: e.source(0), lang: "zh", device: a.devices[0].device}
	for i := range 3 {
		e.mustPost(http.StatusNoContent, e.visitor(1), "/auth/recovery/code", body{"email": a.email})
		e.nextLetter(a.email, "重设密码")
		if i < 2 {
			e.later(61 * time.Second)
		}
	}
	e.refused(http.StatusTooManyRequests, "throttled", e.visitor(2), "/auth/recovery/code", body{"email": a.email})
	code, link := e.askRecovery(home, a.email)
	e.refused(http.StatusBadRequest, "invalid_code", e.visitor(3), "/auth/recovery/complete", body{"email": a.email, "code": code, "newPassword": newPassword})
	done := e.mustPost(http.StatusOK, home, "/auth/recovery/complete", body{"email": a.email, "code": code, "newPassword": newPassword})
	if done.Session.Device.Credential == "" || done.Session.Device.Credential == home.device {
		t.Error("改过密码，设备凭据要换新的")
	}
	e.refused(http.StatusBadRequest, "invalid_code", e.visitor(3), "/auth/recovery/complete", body{"link": link, "newPassword": newPassword + "3"})
}

// 过期的验证码不能用。
func TestRecoveryCodeExpiresIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	a := e.localAccount("owner", 0)
	code, link := e.askRecovery(e.visitor(0), a.email)
	expire := func(purpose string) {
		e.exec("UPDATE idp_local_codes SET expires_at = 1 WHERE purpose = ? AND (subject = ? OR payload LIKE ?)", purpose, a.id, "%"+a.id)
	}
	expire("recover_password")
	e.refused(http.StatusBadRequest, "invalid_code", e.visitor(0), "/auth/recovery/complete", body{"email": a.email, "code": code, "newPassword": newPassword})
	expire("recover_password_link")
	e.refused(http.StatusBadRequest, "invalid_code", e.visitor(0), "/auth/recovery/complete", body{"link": link, "newPassword": newPassword})
	e.mustLogIn(e.source(1), a.username, goodPassword, "") // 密码没动
}

// ============ 凭设定码设密码 ============

// setupCode 管理员那一步还没有接口，直接调内核。
func (e *loginEnv) setupCode(id kernel.UserID, reason localaccount.SetupReason, delivery localaccount.SetupDelivery, locale string) string {
	e.t.Helper()
	issued, err := e.app.local.Admin.IssueSetupCode(context.Background(), localaccount.SetupRequest{UserID: id, Reason: reason, Delivery: delivery, Locale: locale})
	if err != nil {
		e.t.Fatal(err)
	}
	return issued.Code
}

// 管理员新建的账号、管理员发起的重置：凭登录名与设定码设密码，设好直接登录。没开放注册时也能用。
func TestSetupPasswordIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{registration: "admin_only"})
	v := e.visitor(0)
	id, err := e.app.local.Admin.CreateAccount(context.Background(), localaccount.AdminCreate{Username: e.tag + "-made", Email: e.address("made"), EmailVerified: true, Name: "小明"})
	if err != nil {
		t.Fatal(err)
	}
	code := e.setupCode(id, localaccount.SetupInvite, localaccount.SetupReturn, "")
	fields := func(identifier, code, password string) body {
		return body{"identifier": identifier, "code": code, "newPassword": password}
	}
	e.refused(http.StatusBadRequest, "password_rejected", v, "/auth/setup-password", fields(e.tag+"-made", code, "short"))
	for label, wrong := range map[string]body{"码不对": fields(e.tag+"-made", "WRONG"+code[5:], goodPassword), "登录名不对": fields(e.tag+"-nobody", code, goodPassword)} {
		if got := e.refused(http.StatusBadRequest, "invalid_code", v, "/auth/setup-password", wrong); !strings.Contains(got.Message, "登录名或设定码") {
			t.Errorf("%s：%s", label, got.raw)
		}
	}
	// 照着纸抄的：带空格、小写
	done := e.mustPost(http.StatusOK, v, "/auth/setup-password", fields(e.tag+"-made", strings.ToLower(code[:5]+" "+code[5:]), goodPassword))
	if done.Session == nil || done.Session.Display != "小明" || done.Session.Device.Credential == "" {
		t.Fatalf("%s", done.raw)
	}
	first := e.verified(done.in())
	e.nextLetter(e.address("made"), "密码已设好")
	e.refused(http.StatusBadRequest, "invalid_code", v, "/auth/setup-password", fields(e.tag+"-made", code, newPassword))

	// 重置：交回的码、寄到邮箱的码各一次，寄的用收件人的语言；设好之后别的设备退出
	reset := e.setupCode(id, localaccount.SetupReset, localaccount.SetupReturn, "ja")
	e.nextLetter(e.address("made"), "管理者がパスワードの再設定を始めました")
	second := e.verified(e.mustPost(http.StatusOK, v, "/auth/setup-password", fields(e.address("made"), reset, newPassword)).in())
	if e.works(first.access) {
		t.Error("重置之后，之前的登录还能用")
	}
	e.nextLetter(e.address("made"), "密码已更改")
	for lang, subject := range map[string]string{"zh-CN": "给你的账号设密码", "ja": "パスワードを設定してください"} {
		e.setupCode(id, localaccount.SetupReset, localaccount.SetupSend, lang)
		letter := e.nextLetter(e.address("made"), subject)
		if !strings.Contains(letter.Text, e.tag+"-made") || !strings.Contains(letter.Text, "https://web.example.test/auth/setup") {
			t.Errorf("设定信里要有登录名与设定页面的地址：%s", letter.Text)
		}
		e.later(24 * time.Hour)
	}
	e.verified(second) // 只是发了码，密码还没换，登录照旧
}

// ============ 改密码 ============

// askPasswordChange 登录着的人要一个改密码的验证码。
func (e *loginEnv) askPasswordChange(v visitor, email string) string {
	e.t.Helper()
	e.mustPost(http.StatusNoContent, v, "/auth/password/code", body{"email": "someone-else@example.test"}) // 请求里带别的地址也不看
	letter := e.nextLetter(email, map[string]string{"zh": "改密码的验证码", "ja": "パスワード変更の確認コード"}[v.lang])
	if linkInMail.MatchString(letter.Text) || linkInMail.MatchString(letter.HTML) {
		e.t.Error("改密码的信里不该有找回的链接")
	}
	return codeIn(e.t, letter)
}

// 改密码：不要旧密码，凭寄到本人邮箱的码；改完全部设备退出，包括这一台。之后重新登录，旧令牌再来不会踢掉它。
func TestPasswordChangeIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota(), breached: newPassword})
	for lang, notice := range map[string]string{"zh": "密码已更改", "ja": "パスワードが変更されました"} {
		a := e.localAccount("owner-"+lang, 2)
		me := a.devices[0]
		me.lang = lang
		code := e.askPasswordChange(me, a.email)
		e.refused(http.StatusBadRequest, "invalid_code", me, "/auth/password/change", body{"code": wrongCode(code), "newPassword": newPassword})
		if got := e.refused(http.StatusBadRequest, "password_rejected", me, "/auth/password/change", body{"code": code, "newPassword": "x"}); got.Problems[0].Limit != 8 {
			t.Errorf("要说得出至少几位：%s", got.raw)
		}
		if !e.works(me.access) {
			t.Fatal("输错之后被登出了")
		}
		done := e.mustPost(http.StatusOK, me, "/auth/password/change", body{"code": code, "newPassword": newPassword})
		if done.Session != nil || !done.PasswordBreached || done.Device.Credential == "" || done.Device.Credential == me.device {
			t.Errorf("改完不给新的登录，给新的设备凭据，泄露过的要提醒：%s", done.raw)
		}
		e.nextLetter(a.email, notice)
		for n, device := range a.devices {
			if e.works(device.access) {
				t.Errorf("第 %d 台还能用（改完全部退出，含这一台）", n+1)
			}
		}
		// 回答丢了再交一次：登录已经失效，401（契约里写着）
		if got := e.post(me, "/auth/password/change", body{"code": code, "newPassword": newPassword}); got.status != http.StatusUnauthorized {
			t.Errorf("再交一次：%d %s", got.status, got.raw)
		}
		if got := e.passwordLogin(me.source, a.username, goodPassword, ""); got.status != http.StatusUnauthorized {
			t.Errorf("旧密码还能用：%d", got.status)
		}
		again := e.verified(e.mustLogIn(me.source, a.username, newPassword, done.Device.Credential).in())
		for _, stale := range a.refresh {
			e.mustNotRenew("另一个标签页拿旧令牌来", stale)
		}
		if !e.works(again.access) {
			t.Error("旧令牌一来，刚登录的被踢掉了")
		}
		e.mustRenew("刚登录的这台", again.refresh)
	}
	e.mail.NoMore(100 * time.Millisecond)
}

// 改不了的：第三方账号、没有验证过的邮箱、没有密码的。
func TestPasswordChangeNotAllowedIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	social := e.device("social")
	unverified, noPassword := e.localAccount("unverified", 1), e.localAccount("nopass", 1)
	e.exec("UPDATE users SET email_verified = 0 WHERE id = ?", userid.UserID(unverified.id))
	e.exec("UPDATE users SET password_hash = NULL WHERE id = ?", userid.UserID(noPassword.id))
	for _, access := range []string{social.access, unverified.devices[0].access, noPassword.devices[0].access} {
		v := visitor{source: e.source(0), access: access}
		e.refused(http.StatusForbidden, "method_not_allowed", v, "/auth/password/code", nil)
		e.refused(http.StatusForbidden, "method_not_allowed", v, "/auth/password/change", body{"code": "000000", "newPassword": newPassword})
	}
	e.mail.NoMore(200 * time.Millisecond)
}

// ============ 撞在一起 ============

// 别的设备正在不停续期、旧密码正在登录时改密码与找回，反复几轮：做完之后，之前与途中签出的令牌都不能用，只剩该剩的会话。
func TestPasswordSetWhileOthersRenewIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	a := e.localAccount("owner", 0)
	current := goodPassword
	for round := range 12 {
		mine := e.mustLogIn(e.source(0), a.username, current, "")
		me := visitor{source: e.source(0), lang: "zh", access: mine.AccessToken}
		recovering := round%2 == 0
		var code string
		if recovering {
			code, _ = e.askRecovery(e.visitor(0), a.email)
		} else {
			code = e.askPasswordChange(me, a.email)
		}
		stop := make(chan struct{})
		var wg sync.WaitGroup
		var mu sync.Mutex
		issued := []string{mine.AccessToken}
		keep := func(access string) {
			mu.Lock()
			defer mu.Unlock()
			issued = append(issued, access)
		}
		for i := range 3 {
			device := e.mustLogIn(e.source(i+1), a.username, current, "").in()
			keep(device.access)
			wg.Go(func() {
				for {
					select {
					case <-stop:
						return
					default:
					}
					status, raw := e.call(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": device.refresh})
					if status != http.StatusOK {
						return
					}
					var next struct{ AccessToken, RefreshToken string }
					_ = json.Unmarshal(raw, &next)
					device.refresh = next.RefreshToken
					keep(next.AccessToken)
				}
			})
		}
		old := current
		wg.Go(func() {
			time.Sleep(time.Duration(round*8) * time.Millisecond)
			if late := e.passwordLogin(e.source(5), a.username, old, ""); late.status == http.StatusOK {
				keep(late.AccessToken)
			}
		})
		current = newPassword + strings.Repeat("x", round+1)
		left := 0
		var kept string
		if recovering {
			done := e.mustPost(http.StatusOK, e.visitor(0), "/auth/recovery/complete", body{"email": a.email, "code": code, "newPassword": current})
			left, kept = 1, done.Session.AccessToken
		} else {
			e.mustPost(http.StatusOK, me, "/auth/password/change", body{"code": code, "newPassword": current})
		}
		time.Sleep(10 * time.Millisecond)
		close(stop)
		wg.Wait()
		e.mail.Next() // 通知
		if n := e.liveSessions(a.id); n != left {
			t.Fatalf("第 %d 轮：剩下 %d 条会话，期望 %d", round, n, left)
		}
		for i, access := range issued {
			if e.works(access) {
				t.Fatalf("第 %d 轮：%d 张里的第 %d 张还能用", round, len(issued), i+1)
			}
		}
		if kept != "" && !e.works(kept) {
			t.Fatalf("第 %d 轮：找回之后刚登录的不能用", round)
		}
		e.exec("DELETE FROM idp_local_counters WHERE counter_key LIKE ? OR counter_key LIKE ?", "%"+e.tag+"%", "%"+e.network()+"%")
	}
}

// changedBeforeSignIn 内核刚把新密码写好、这台设备的会话还没建，密码就又换掉了：把那几毫秒的空档固定住。
type changedBeforeSignIn struct {
	credentials.SignIns
	change func()
}

func (c changedBeforeSignIn) SignInAfter(ctx context.Context, step *localaccount.Step, checked *account.CheckedPassword, deviceInfo, clientIP string) (*auth.Pair, error) {
	c.change()
	return c.SignIns.SignInAfter(ctx, step, checked, deviceInfo, clientIP)
}

// 找回设好的密码，在登录这台设备之前又被换掉：密码那一步算做成了，但不登录，不留会话。
func TestPasswordReplacedBeforeRecoverySignsInIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	a := e.localAccount("owner", 0)
	local, accounts := e.app.local, account.NewMySQLRepository(e.db)
	signIns, err := auth.NewService(auth.Config{
		Accounts: accounts, Sessions: session.NewStore(e.db), Passwords: local.SignIn, Evictor: local.Admin, Epochs: local.Epochs,
		Revocations: local.Revocations, Events: identitykernel.EventLogger(e.log), JWTSecret: strings.Repeat("x", 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	recoverOnce := func(change func()) credentials.PasswordSet {
		t.Helper()
		svc, err := credentials.NewService(credentials.Config{
			Kernel: local.Accounts, Local: account.NewLocalStore(e.db), Accounts: accounts, SignIns: changedBeforeSignIn{signIns, change}, MailAvailable: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		_, link := e.askRecovery(e.visitor(0), a.email)
		done, err := svc.Recover(context.Background(), credentials.Recovery{Link: localaccount.RecoveryLinkToken(link), NewPassword: newPassword})
		if err != nil {
			t.Fatal(err)
		}
		e.mail.Next() // 通知
		e.later(2 * time.Minute)
		return done
	}
	if done := recoverOnce(func() {}); done.Session == nil {
		t.Fatal("对照：没换时登录得了")
	}
	e.exec("UPDATE user_sessions SET revoked_at = UTC_TIMESTAMP() WHERE user_id = ?", userid.UserID(a.id))
	done := recoverOnce(func() {
		if _, err := local.Password.Change(context.Background(), localaccount.PasswordChange{UserID: kernel.UserID(a.id), Current: newPassword, New: newPassword + "-3"}); err != nil {
			t.Fatal(err)
		}
	})
	if done.Session != nil || e.liveSessions(a.id) != 0 {
		t.Errorf("密码已经不是刚设的那个了，却登录了（%d 条会话）", e.liveSessions(a.id))
	}
}
