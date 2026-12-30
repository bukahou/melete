package main

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/userid"
)

// 登录只认验证过的邮箱；名字只用来显示：可以重复，不能登录。

// registerAs 注册走完两步；fields 是两步都带着的那几格（名字放在哪个字段里由用例定）。
func (e *loginEnv) registerAs(v visitor, email string, fields body) reply {
	e.t.Helper()
	with := func(extra body) body {
		out := body{"email": email}
		for _, part := range []body{fields, extra} {
			for k, value := range part {
				out[k] = value
			}
		}
		return out
	}
	e.mustPost(http.StatusNoContent, v, "/auth/register/code", with(nil))
	return e.mustPost(http.StatusOK, v, "/auth/register", with(body{"code": codeIn(e.t, e.nextLetter(email, "注册验证码")), "password": goodPassword}))
}

// 邮箱登录得了；用户名登录不了，回答与密码不对一字不差，也锁不住那个账号。旧的 username 字段照收，只当邮箱认。
func TestOnlyVerifiedEmailSignsInIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	email, id := e.seedPasswordAccount("reader", goodPassword)
	v := e.visitor(0)
	for label, payload := range map[string]body{
		"新字段": {"email": email}, "旧字段填邮箱": {"username": email}, "前后有空白、大小写不同": {"email": "  " + strings.ToUpper(email) + " "},
		"两个都给，看新的": {"email": email, "username": e.usernameOf("reader")},
	} {
		payload["password"] = goodPassword
		if in := e.mustPost(http.StatusOK, v, "/auth/password", payload); !strings.Contains(in.raw, id) {
			t.Errorf("%s：登进了别的账号", label)
		}
	}
	wrong := e.refused(http.StatusUnauthorized, "invalid_credentials", v, "/auth/password", body{"email": email, "password": "wrong-password"})
	for label, payload := range map[string]body{
		"旧字段填用户名": {"username": e.usernameOf("reader")}, "新字段填用户名": {"email": e.usernameOf("reader")}, "名字": {"username": "显示名-reader"},
		"两个都给，新的不对": {"email": "nobody@example.test", "username": email}, "都没给": {},
	} {
		payload["password"] = goodPassword
		if got := e.post(v, "/auth/password", payload); got.status != http.StatusUnauthorized || got.raw != wrong.raw {
			t.Errorf("%s：%d %s", label, got.status, got.raw)
		}
	}
	t.Cleanup(func() { // 这几个的计数键里没有本用例的标记
		_, _ = e.db.Exec("DELETE FROM idp_local_counters WHERE counter_key IN ('', 'nobody@example.test', ?)", "显示名-reader")
		_, _ = e.db.Exec("DELETE FROM idp_local_counters WHERE counter_key LIKE ? OR counter_key LIKE ?", "%fold:nobody@example.test", "%fold:显示名-reader")
	})
	e.failUntilLocked(e.source(1), e.usernameOf("reader"))
	e.mustLogIn(e.source(2), email, goodPassword, "") // 拿用户名连着试，锁不住本人
	e.exec("UPDATE users SET email_verified = 0 WHERE id = ?", userid.UserID(id))
	e.refused(http.StatusUnauthorized, "invalid_credentials", e.visitor(3), "/auth/password", body{"email": email, "password": goodPassword})
}

// 同名的注册都成功，各是各的账号；与第三方账号同名也行。内部的用户名各不相同，拿它登录不了。
func TestNamesMayRepeatIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	social := e.device("same") // 第三方账号，名字与内部的用户名都是 <标记>-same
	seen := map[string]bool{social.accountID: true}
	for i, name := range []string{e.tag + "-same", e.tag + "-same", "同名的人", "同名的人"} {
		email := e.address("twin" + strings.Repeat("x", i))
		done := e.registerAs(e.visitor(i), email, body{"displayName": name})
		if done.Session == nil || done.Session.Display != name || seen[done.Session.AccountID] {
			t.Fatalf("第 %d 个：%s", i+1, done.raw)
		}
		seen[done.Session.AccountID] = true
		if in := e.mustLogIn(e.source(i), email, goodPassword, ""); in.AccountID != done.Session.AccountID {
			t.Errorf("第 %d 个登进了别的账号", i+1)
		}
		var internal string
		if err := e.db.Get(&internal, "SELECT username FROM users WHERE id = ?", userid.UserID(done.Session.AccountID)); err != nil || internal == "" || internal == name {
			t.Errorf("内部的用户名 %q：%v", internal, err)
		}
		if got := e.passwordLogin(e.source(i), internal, goodPassword, ""); got.status != http.StatusUnauthorized {
			t.Errorf("内部的用户名能用来登录：%d", got.status)
		}
		// 名字是中文的，内部的用户名里没有本用例的标记：计数自己清掉，免得跑多了被锁住
		e.exec("DELETE FROM idp_local_counters WHERE counter_key IN (?, ?)", internal, "\x00fold:"+internal)
	}
	if n := e.count("SELECT COUNT(DISTINCT username) FROM users WHERE "+mineOnly, e.mine()...); n != 5 {
		t.Errorf("内部的用户名有 %d 个不同的，期望 5 个", n)
	}
}

// 旧的客户端照旧能注册：username 当作名字（不再管字符、不查重），另给了 name 的用 name，给了 displayName 的用它。
func TestOldRegistrationFieldsStillWorkIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	owner, _ := e.seedPasswordAccount("owner", goodPassword)
	for i, c := range []struct {
		fields body
		want   string
	}{
		{body{"username": e.usernameOf("owner")}, e.usernameOf("owner")}, // 有人用着的用户名
		{body{"username": "有 空格 的名字"}, "有 空格 的名字"},
		{body{"username": "old", "name": "小明"}, "小明"},
		{body{"username": "old", "name": "旧的", "displayName": "新的"}, "新的"},
	} {
		if done := e.registerAs(e.visitor(i), e.address("old"+strings.Repeat("x", i)), c.fields); done.Session == nil || done.Session.Display != c.want {
			t.Errorf("%v：%s", c.fields, done.raw)
		}
	}
	e.mustLogIn(e.source(9), owner, goodPassword, "")
}

// 名字的规则在注册的两步、改名字时是同一套，第一步就说，没有信寄出。
func TestNameRulesIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	for i, bad := range []any{nil, "", "   ", strings.Repeat("名", 33), "两\n行", "a\u200bb", "\u3164"} {
		fields := body{"email": e.address("bad")}
		if bad != nil {
			fields["displayName"] = bad
		}
		got := e.refused(http.StatusBadRequest, "invalid_request", e.visitor(i), "/auth/register/code", fields)
		if !strings.Contains(got.Message, "名字") {
			t.Errorf("%q 要说得出是名字不行：%s", bad, got.raw)
		}
		fields["code"], fields["password"] = "000000", goodPassword
		e.refused(http.StatusBadRequest, "invalid_request", e.visitor(i), "/auth/register", fields)
	}
	e.mail.NoMore(200 * time.Millisecond)
	// 存下来的是整理过的样子：去掉首尾空白（含全角的），分开写的浊点合成一个字
	if done := e.registerAs(e.visitor(20), e.address("kana"), body{"displayName": "　か\u3099く　"}); done.Session == nil || done.Session.Display != "がく" {
		t.Errorf("%s", done.raw)
	}
}

// 验证过的邮箱不能换：两步都由接口拒绝，不看登录了多久；没验证过的照旧能去验证它。
func TestVerifiedEmailCannotChangeIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	a := e.localAccount("owner", 1)
	me := a.devices[0]
	for _, ago := range []time.Duration{0, time.Hour} {
		e.signedInAt(a.id, ago)
		for path, payload := range map[string]body{"/auth/email/code": {"newEmail": e.address("next")}, "/auth/email/confirm": {"code": "000000"}} {
			if got := e.refused(http.StatusConflict, "email_unchangeable", me, path, payload); !strings.Contains(got.Message, "不能") {
				t.Errorf("%s：%s", path, got.raw)
			}
		}
	}
	if got := e.overview(me); got.CanChangeEmail || !got.CanRename || !got.CanChangePassword || got.Email != a.email || got.Name != "显示名-owner" {
		t.Errorf("%s", got.raw)
	}

	// 没验证过时要了验证码，之后（别的路）验证过了：手里的码也换不了
	e.signedInAt(a.id, 0)
	e.exec("UPDATE users SET email_verified = 0 WHERE id = ?", userid.UserID(a.id))
	if got := e.overview(me); !got.CanChangeEmail || got.EmailVerified {
		t.Errorf("没验证过的：%s", got.raw)
	}
	next := e.address("next")
	e.mustPost(http.StatusNoContent, me, "/auth/email/code", body{"newEmail": next})
	code := codeIn(t, e.nextLetter(next, "验证邮箱"))
	e.exec("UPDATE users SET email_verified = 1 WHERE id = ?", userid.UserID(a.id))
	e.refused(http.StatusConflict, "email_unchangeable", me, "/auth/email/confirm", body{"code": code})
	if n := e.count("SELECT COUNT(*) FROM users WHERE id = ? AND email = ?", userid.UserID(a.id), a.email); n != 1 {
		t.Error("邮箱被换掉了")
	}
	e.mail.NoMore(100 * time.Millisecond)
}

var setupCodeInMail = regexp.MustCompile(`设定码：([0-9A-Z]{5}(?: [0-9A-Z]{4,6})+)`)

// 管理员建号：邮箱没确认过是本人的，码只能寄过去，⛔ 不能交回来（设好密码也登录不了）。凭寄到的码设好之后，邮箱就算验证过。
func TestAdminInvitesByEmailIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{registration: "admin_only", password: freeQuota()})
	_, boss := e.passwordAdmin()
	email := e.address("invited")
	before := e.accounts()
	if got := e.manage(boss, http.MethodPost, "/admin/users", body{"email": email, "name": "小明"}); got.status != http.StatusConflict || got.Reason != "email_unverified" || e.accounts() != before {
		t.Fatalf("没验证 + 交回码：%d %s", got.status, got.raw)
	}
	made := e.mustManage(http.StatusCreated, boss, http.MethodPost, "/admin/users", body{"email": email, "name": "小明", "sendByEmail": true})
	if made.SetupCode != nil || made.SetupCodeSent == nil || made.SetupCodeSent.Email != email || made.SetupCodeSent.ExpiresIn < 86000 || made.User.EmailVerified || made.User.DisplayName != "小明" {
		t.Fatalf("码要寄过去、不交回来：%s", made.raw)
	}
	mailed := func() string {
		t.Helper()
		letter := e.nextLetter(email, "给你的账号设密码")
		found := setupCodeInMail.FindStringSubmatch(letter.Text)
		if found == nil || !strings.Contains(letter.Text, email) {
			t.Fatalf("信里要有设定码与填哪个邮箱：%s", letter.Text)
		}
		return found[1]
	}
	first := mailed()
	path := "/admin/users/" + made.User.ID
	if got := e.mustManage(http.StatusOK, boss, http.MethodGet, path, nil); got.CanReturnSetupCode || !got.CanSendSetupCode || got.SetupCodeBlocked != "" {
		t.Errorf("%s", got.raw)
	}
	if got := e.manage(boss, http.MethodPost, path+"/setup-code", nil); got.status != http.StatusConflict || got.Reason != "email_unverified" {
		t.Errorf("重发时也不能交回来：%d %s", got.status, got.raw)
	}
	again := e.mustManage(http.StatusAccepted, boss, http.MethodPost, path+"/setup-code", body{"sendByEmail": true})
	if again.SetupCode != nil || again.SetupCodeSent == nil || again.SetupCodeSent.Email != email || strings.Contains(e.logs.String(), first) {
		t.Errorf("%s", again.raw)
	}
	second := mailed()
	v := e.visitor(0)
	e.refused(http.StatusBadRequest, "invalid_code", v, "/auth/setup-password", body{"identifier": email, "code": first, "newPassword": goodPassword})
	done := e.mustPost(http.StatusOK, v, "/auth/setup-password", body{"identifier": email, "code": second, "newPassword": goodPassword})
	if done.Session == nil || done.Session.AccountID != made.User.ID {
		t.Fatalf("%s", done.raw)
	}
	e.nextLetter(email, "密码已设好")
	if in := e.mustLogIn(e.source(1), email, goodPassword, ""); in.AccountID != made.User.ID {
		t.Error("登进了别的账号")
	}
	if got := e.mustManage(http.StatusOK, boss, http.MethodGet, path, nil); !got.User.EmailVerified || !got.CanReturnSetupCode || !got.CanSendSetupCode {
		t.Errorf("设好之后：%s", got.raw)
	}
}

// 确认过是本人的邮箱，码交回来、寄过去都行；设好之后用邮箱登录。按用户名报的设定码不认。
func TestAdminVouchesForEmailIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	_, boss := e.passwordAdmin()
	for i, fields := range []body{{"name": "小明"}, {"username": "旧字段当名字"}, {"name": "有名字的", "username": "不用它"}} {
		email := e.address("vouched" + strings.Repeat("x", i))
		fields["email"], fields["emailVerified"] = " "+email+" ", true
		made := e.mustManage(http.StatusCreated, boss, http.MethodPost, "/admin/users", fields)
		code := made.SetupCode
		if code == nil || code.Email != email || code.Username != email || made.SetupCodeSent != nil || !made.User.EmailVerified {
			t.Fatalf("%s", made.raw)
		}
		if want := []string{"小明", "旧字段当名字", "有名字的"}[i]; made.User.DisplayName != want {
			t.Errorf("名字是 %q，期望 %q", made.User.DisplayName, want)
		}
		for _, other := range []string{made.User.Username, made.User.DisplayName, e.address("someone-else")} {
			e.refused(http.StatusBadRequest, "invalid_code", e.visitor(i), "/auth/setup-password", body{"identifier": other, "code": code.Code, "newPassword": goodPassword})
		}
		e.mustPost(http.StatusOK, e.visitor(i), "/auth/setup-password", body{"identifier": email, "code": code.Code, "newPassword": goodPassword})
		e.nextLetter(email, "密码已设好")
		e.mustLogIn(e.source(i), email, goodPassword, "")
	}
	email := e.address("mailed")
	made := e.mustManage(http.StatusCreated, boss, http.MethodPost, "/admin/users", body{"email": email, "name": "x", "emailVerified": true, "sendByEmail": true})
	if made.SetupCode != nil || made.SetupCodeSent == nil {
		t.Errorf("%s", made.raw)
	}
	e.nextLetter(email, "给你的账号设密码")
}

// 发不了设定码的说得出为什么：没有邮箱的；有密码、邮箱却没验证过的（重置只能寄到验证过的地址，设好也登录不了）。
func TestSetupCodeNeedsUsableEmailIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	_, boss := e.passwordAdmin()
	none, unverified, invited := e.localAccount("none", 0), e.localAccount("unverified", 0), e.localAccount("invited", 0)
	e.exec("UPDATE users SET email = NULL, email_verified = 0 WHERE id = ?", userid.UserID(none.id))
	e.exec("UPDATE users SET email_verified = 0 WHERE id = ?", userid.UserID(unverified.id))
	e.exec("UPDATE users SET email_verified = 0, password_hash = NULL WHERE id = ?", userid.UserID(invited.id))
	check := func(id, blocked string, status int, reason string) {
		t.Helper()
		path := "/admin/users/" + id
		if got := e.mustManage(http.StatusOK, boss, http.MethodGet, path, nil); got.SetupCodeBlocked != blocked || got.CanReturnSetupCode || got.CanSendSetupCode {
			t.Errorf("%s：%s", blocked, got.raw)
		}
		for _, send := range []bool{false, true} {
			if got := e.manage(boss, http.MethodPost, path+"/setup-code", body{"sendByEmail": send}); got.status != status || got.Reason != reason {
				t.Errorf("%s（寄 %v）：%d %s", blocked, send, got.status, got.raw)
			}
		}
	}
	check(none.id, "no_email", http.StatusForbidden, "method_not_allowed")
	check(unverified.id, "email_unverified", http.StatusConflict, "email_unverified")

	// 不寄信的环境：没确认过的邮箱一种办法都没有，建号时也先说，不留下一个设不了密码的账号
	e.deploy(loginOptions{mailOff: true})
	check(invited.id, "email_unverified", http.StatusConflict, "email_unverified")
	before := e.accounts()
	if got := e.manage(boss, http.MethodPost, "/admin/users", body{"email": e.address("new"), "name": "x", "sendByEmail": true}); got.status != http.StatusServiceUnavailable || got.Reason != "delivery_unavailable" || e.accounts() != before {
		t.Errorf("%d %s", got.status, got.raw)
	}
	made := e.mustManage(http.StatusCreated, boss, http.MethodPost, "/admin/users", body{"email": e.address("new"), "name": "x", "emailVerified": true})
	if got := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/users/"+made.User.ID, nil); !got.CanReturnSetupCode || got.CanSendSetupCode {
		t.Errorf("%s", got.raw)
	}
}
