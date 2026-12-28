package main

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/config"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 注册走完：收信、填码、设密码、直接登录；两种语言。密码不合格不用掉验证码；用过的码不能再用。
func TestRegistrationIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{breached: "leaked-elsewhere-1"})
	for i, tc := range []struct{ lang, subject, password string }{{"zh", "注册验证码", goodPassword}, {"ja", "登録の確認コード", "leaked-elsewhere-1"}} {
		v := visitor{source: e.source(i), lang: tc.lang}
		username, email := e.tag+"-New."+tc.lang, e.address(tc.lang)
		e.mustPost(http.StatusNoContent, v, "/auth/register/code", body{"username": username, "email": email})
		letter := e.nextLetter(email, tc.subject)
		code := codeIn(t, letter)
		fields := func(code, password string) body {
			return body{"username": username, "email": email, "code": code, "password": password, "deviceInfo": "测试机"}
		}

		for password, want := range map[string]string{"short": "too_short", "password123": "common", strings.ToUpper(username): "same_as_identifier", strings.Repeat("长", 129): "too_long"} {
			got := e.refused(http.StatusBadRequest, "password_rejected", v, "/auth/register", fields(code, password))
			if len(got.Problems) != 1 || got.Problems[0].Problem != want {
				t.Errorf("%s：%s", want, got.raw)
			}
		}
		e.refused(http.StatusBadRequest, "invalid_code", v, "/auth/register", fields(wrongCode(code), tc.password))
		done := e.mustPost(http.StatusOK, v, "/auth/register", fields(code, tc.password))
		if done.Session == nil || done.Session.Device.Credential == "" || done.Session.Display != strings.ToLower(username) {
			t.Fatalf("注册好要直接登录，名字缺省用用户名：%s", done.raw)
		}
		if done.PasswordBreached != (tc.lang == "ja") {
			t.Errorf("泄露过的只提醒：%s", done.raw)
		}
		in := e.verified(done.in())
		e.mustRenew("注册之后续期", in.refresh)
		if n := e.count(`SELECT COUNT(*) FROM users WHERE id = ? AND kind = 1 AND username = ? AND email = ? AND email_verified = 1
			AND password_hash LIKE '$argon2id$%'`, userid.UserID(in.accountID), username, email); n != 1 {
			t.Error("存下来的账号不对")
		}
		if n := e.count(`SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND device_info = '测试机' AND client_ip = ? AND upstream IS NULL
			AND authenticated_at > ?`, userid.UserID(in.accountID), v.source, time.Now().UTC().Add(-time.Minute)); n != 1 {
			t.Error("会话没记着设备、来源与认证时刻")
		}
		for _, name := range []string{username, email} {
			e.mustLogIn(v.source, name, tc.password, "")
		}

		// 「做成了、但回答丢了」再交一次：契约里写着是这两个原因
		e.refused(http.StatusConflict, "username_taken", v, "/auth/register", fields(code, tc.password))
		again := fields(code, tc.password)
		again["username"] = username + "2"
		e.refused(http.StatusBadRequest, "invalid_code", v, "/auth/register", again)
	}
	e.mail.NoMore(100 * time.Millisecond)
}

// 起了名字的用起的名字。
func TestRegistrationWithNameIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	v, email := e.visitor(0), e.address("named")
	e.mustPost(http.StatusNoContent, v, "/auth/register/code", body{"username": e.tag + "-named", "email": email})
	fields := body{"username": e.tag + "-named", "email": email, "code": codeIn(t, e.nextLetter(email, "注册验证码")), "password": goodPassword, "name": "两\n行"}
	if got := e.refused(http.StatusBadRequest, "invalid_request", v, "/auth/register", fields); !strings.Contains(got.Message, "名字") {
		t.Errorf("要说得出是名字不行：%s", got.raw)
	}
	fields["name"] = "  小明 "
	if done := e.mustPost(http.StatusOK, v, "/auth/register", fields); done.Session == nil || done.Session.Display != "小明" {
		t.Errorf("%s", done.raw)
	}
}

// 用户名有人用：两种账号、软删的都算，第一步就说，没有信寄出；不合规则的说不合规则。
func TestRegistrationUsernameIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	e.device("google") // 第三方账号，用户名就是它的显示名
	_, gone := e.seedPasswordAccount("gone", goodPassword)
	e.exec("UPDATE users SET deleted_at = UTC_TIMESTAMP() WHERE id = ?", userid.UserID(gone))
	for i, name := range []string{e.tag + "-google", strings.ToUpper(e.tag + "-google"), " " + e.tag + "-google ", e.tag + "-gone"} {
		e.refused(http.StatusConflict, "username_taken", e.visitor(i), "/auth/register/code", body{"username": name, "email": e.address("x")})
		e.refused(http.StatusConflict, "username_taken", e.visitor(i), "/auth/register", body{"username": name, "email": e.address("x"), "code": "000000", "password": goodPassword})
	}
	for i, name := range []string{"", "ab", strings.Repeat("a", 33), "has space", "a@b.c", "用户名", "ｆｕｌｌｗｉｄｔｈ"} {
		e.refused(http.StatusBadRequest, "invalid_username", e.visitor(10+i), "/auth/register/code", body{"username": name, "email": e.address("x")})
	}
	for i, email := range []string{"", "nope", "a@b", "a b@example.test"} {
		e.refused(http.StatusBadRequest, "invalid_email", e.visitor(20+i), "/auth/register/code", body{"username": e.tag + "-free", "email": email})
	}
	e.mail.NoMore(200 * time.Millisecond)
}

// 邮箱已经有账号：回答与没有时一样，信是给主人的提醒、没有验证码。同一个邮箱只有第三方账号用着时，照常能注册，两个账号互不相干。
func TestRegistrationWithKnownEmailIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	owner := e.localAccount("owner", 1)
	taken := e.mustPost(http.StatusNoContent, visitor{source: e.source(0), lang: "ja"}, "/auth/register/code", body{"username": e.tag + "-other", "email": strings.ToUpper(owner.email[:5]) + owner.email[5:]})
	letter := e.nextLetter(owner.email, "このアドレスで登録がありました")
	if sixDigits.MatchString(letter.Text) || !strings.Contains(letter.Text, "https://web.example.test/auth/login") {
		t.Errorf("提醒信里不该有验证码，要能去登录：%s", letter.Text)
	}
	if !e.works(owner.devices[0].access) {
		t.Error("主人的登录不受影响")
	}

	social := e.device("social")
	email := e.person("social").Email
	free := e.mustPost(http.StatusNoContent, e.visitor(1), "/auth/register/code", body{"username": e.tag + "-local", "email": email})
	if free.raw != taken.raw {
		t.Error("看得出邮箱注册过没有")
	}
	done := e.mustPost(http.StatusOK, e.visitor(1), "/auth/register", body{
		"username": e.tag + "-local", "email": email, "code": codeIn(t, e.nextLetter(email, "注册验证码")), "password": goodPassword,
	})
	if done.Session.AccountID == social.accountID {
		t.Error("注册进了第三方账号")
	}
	if again := e.device("social"); again.accountID != social.accountID {
		t.Error("第三方登录换了账号")
	}
}

// 只有管理员能建号、关闭：注册不了；第三方首次登录照旧建号；凭设定码设密码照常（见 TestSetupPassword）。
func TestRegistrationClosedIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	for i, mode := range []config.RegistrationMode{config.RegistrationAdminOnly, config.RegistrationClosed} {
		e.deploy(loginOptions{registration: mode})
		e.refused(http.StatusForbidden, "admission_denied", e.visitor(i), "/auth/register/code", body{"username": e.tag + "-x", "email": e.address("x")})
		e.refused(http.StatusForbidden, "admission_denied", e.visitor(i), "/auth/register", body{"username": e.tag + "-x", "email": e.address("x"), "code": "000000", "password": goodPassword})
		if status, raw := e.call(http.MethodGet, "/auth/options", "", nil); status != http.StatusOK || !strings.Contains(string(raw), `"registrationOpen":false`) {
			t.Errorf("%s：%d %s", mode, status, raw)
		}
		e.device("google-" + string(mode))
	}
	e.mail.NoMore(100 * time.Millisecond)
}

// 几个请求同时拿同一个验证码来：只建出一个账号。
func TestRegistrationCodeIsUsedOnceIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	email := e.address("race")
	e.mustPost(http.StatusNoContent, e.visitor(0), "/auth/register/code", body{"username": e.tag + "-race", "email": email})
	code := codeIn(t, e.nextLetter(email, "注册验证码"))
	statuses := make(chan int, 6)
	var wg sync.WaitGroup
	for i := range cap(statuses) {
		wg.Go(func() {
			name := []string{e.tag + "-race", e.tag + "-race2"}[i%2]
			statuses <- e.post(e.visitor(i+1), "/auth/register", body{"username": name, "email": email, "code": code, "password": goodPassword}).status
		})
	}
	wg.Wait()
	close(statuses)
	made := 0
	for status := range statuses {
		switch status {
		case http.StatusOK:
			made++
		case http.StatusBadRequest, http.StatusConflict, http.StatusTooManyRequests:
		default:
			t.Errorf("状态 %d", status)
		}
	}
	if made != 1 || e.count("SELECT COUNT(*) FROM users WHERE email = ?", email) != 1 {
		t.Errorf("做成了 %d 次", made)
	}
}
