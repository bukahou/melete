package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/httpapi"
	"github.com/bukahou/melete/backend/internal/mailer/smtptest"
	"github.com/bukahou/melete/backend/internal/sourcelimit"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 没配发信：照常启动，密码登录不受影响；要寄信的都说现在发不出邮件，页面从规则与账号里就看得出来。
func TestWithoutMailIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{mailOff: true})
	a := e.localAccount("owner", 1)
	v, me := e.visitor(0), a.devices[0]
	e.refused(http.StatusServiceUnavailable, "delivery_unavailable", v, "/auth/register/code", body{"displayName": e.tag + "-x", "email": e.address("x")})
	e.refused(http.StatusServiceUnavailable, "delivery_unavailable", v, "/auth/recovery/code", body{"email": a.email})
	e.refused(http.StatusServiceUnavailable, "delivery_unavailable", me, "/auth/password/code", nil)
	unsettled := e.unverifiedAccount("unsettled").devices[0]
	e.refused(http.StatusServiceUnavailable, "delivery_unavailable", unsettled, "/auth/email/code", body{"newEmail": e.address("x")})
	if got := e.overview(unsettled); got.CanChangeEmail {
		t.Errorf("寄不了信，验证不了：%s", got.raw)
	}
	if _, raw := e.call(http.MethodGet, "/auth/options", "", nil); !strings.Contains(string(raw), `"mailAvailable":false`) {
		t.Errorf("%s", raw)
	}
	if got := e.overview(me); got.CanChangePassword || got.CanChangeEmail || !got.CanRename {
		t.Errorf("%s", got.raw)
	}
	e.mustPost(http.StatusOK, me, "/auth/reauth", body{"password": goodPassword})
	e.mustLogIn(v.source, a.email, goodPassword, "")
}

// 规则都取自生效的策略，不用登录就拿得到。
func TestAccountOptionsIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	status, raw := e.call(http.MethodGet, "/auth/options", "", nil)
	var got struct {
		RegistrationOpen, MailAvailable bool
		Username                        struct {
			MinLength, MaxLength int
			Pattern              string
		}
		Password struct {
			MinLength, MaxLength int
			Rejects              []string
		}
		Code                         struct{ Length, ExpiresIn, ResendAfter int }
		NameMinLength, NameMaxLength int
		ReauthWindow                 int
		SignInIdentifiers            []string
		RecoveryLinkExpiresIn        int
		SetupCodeExpiresIn           int
	}
	if err := json.Unmarshal(raw, &got); err != nil || status != http.StatusOK {
		t.Fatalf("%d %s", status, raw)
	}
	if !got.RegistrationOpen || !got.MailAvailable || got.Username.MinLength != 3 || got.Username.MaxLength != 32 || got.Username.Pattern == "" ||
		got.Password.MinLength != 8 || got.Password.MaxLength != 128 || got.Code.Length != 6 || got.Code.ExpiresIn != 600 || got.Code.ResendAfter != 60 ||
		got.RecoveryLinkExpiresIn != 86400 || got.SetupCodeExpiresIn != 86400 || got.NameMinLength != 1 || got.NameMaxLength != 32 || got.ReauthWindow != 600 || !slices.Equal(got.SignInIdentifiers, []string{"email"}) ||
		!slices.Equal(got.Password.Rejects, []string{"common", "same_as_identifier", "breached"}) {
		t.Errorf("%s", raw)
	}
}

// 开关关着：这一族每一个都是 404，匿名的与登录着的一样，看不出这里有东西；第三方登录照常。
func TestAccountFlowsSwitchedOffIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{passwordOff: true})
	in := e.device("google")
	for _, path := range httpapi.PasswordRoutes() {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPatch} {
			for _, access := range []string{"", in.access} {
				if status, raw := e.callFrom(e.source(0), method, path, access, body{}); status != http.StatusNotFound {
					t.Errorf("%s %s：%d %s", method, path, status, raw)
				}
			}
		}
	}
	e.mustRenew("第三方登录照常", in.refresh)
}

// 要登录的几个，没带令牌是 401；带着的过了登录这一关。
func TestSignedInFlowsNeedLoginIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	public := httpapi.PublicPasswordRoutes()
	checked := 0
	for _, path := range httpapi.PasswordRoutes() {
		status, _ := e.call(http.MethodPost, path, "", body{})
		if needsLogin := !slices.Contains(public, path); needsLogin != (status == http.StatusUnauthorized) && path != httpapi.PasswordLoginPath {
			t.Errorf("%s 没带令牌：%d", path, status)
		}
		checked++
	}
	if checked != 13 {
		t.Errorf("查了 %d 个", checked)
	}
}

// 注册的信被刷满时，找回照样寄得出，验证邮箱（同一份名额）寄不出。
func TestRegistrationFloodLeavesRecoveryAloneIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{mailHourlyLimit: 5})
	// 全站那一份是所有用例共用的，只有本包的用例寄信，且一个一个跑：从 0 开始数
	reset := func() {
		e.exec("DELETE FROM idp_local_counters WHERE dimension = 'send_global'")
	}
	reset()
	t.Cleanup(reset)
	a := e.localAccount("owner", 1)
	for i := range 5 {
		e.mustPost(http.StatusNoContent, e.visitor(i), "/auth/register/code", body{"displayName": e.tag + "-flood", "email": e.address("flood" + strings.Repeat("x", i))})
		e.mail.Next()
	}
	if got := e.refused(http.StatusTooManyRequests, "throttled", e.visitor(20), "/auth/register/code", body{"displayName": e.tag + "-flood", "email": e.address("one-more")}); got.RetryAfter < 60 || got.RetryAfter > 3600 {
		t.Errorf("要说得出还要等多久：%s", got.raw)
	}
	unsettled := e.unverifiedAccount("unsettled")
	e.refused(http.StatusTooManyRequests, "throttled", unsettled.devices[0], "/auth/email/code", body{"newEmail": unsettled.email})
	for i := range 7 { // 比注册那一份的上限多
		email := e.localAccount("forgot"+strings.Repeat("x", i), 0).email
		e.mustPost(http.StatusNoContent, e.visitor(30+i), "/auth/recovery/code", body{"email": email})
		e.nextLetter(email, "重设密码")
	}
	e.askPasswordChange(a.devices[0], a.email)
	if n := e.count("SELECT COUNT(*) FROM idp_local_counters WHERE dimension = 'send_global'"); n != 2 {
		t.Errorf("全站的计数有 %d 份，期望 2 份", n)
	}
}

// 各组按来源限频率，各算各的。
func TestAccountFlowsRateLimitIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	cfg := e.config(loginOptions{})
	cfg.LimitRegistration, cfg.LimitRecovery = sourcelimit.Quota{PerMinute: 1, Burst: 2}, sourcelimit.Quota{PerMinute: 1, Burst: 2}
	e.deployConfig(cfg, loginOptions{})
	for _, path := range []string{"/auth/register", "/auth/recovery/complete"} {
		statuses := []int{}
		for range 3 {
			statuses = append(statuses, e.post(e.visitor(0), path, body{"displayName": e.tag, "newPassword": "x", "password": "x"}).status)
		}
		if statuses[0] == http.StatusTooManyRequests || statuses[2] != http.StatusTooManyRequests {
			t.Errorf("%s：%v", path, statuses)
		}
	}
	e.refused(http.StatusTooManyRequests, "throttled", e.visitor(0), "/auth/setup-password", body{"identifier": "x", "code": "x", "newPassword": "x"})
	e.passwordLogin(e.source(0), e.tag+"-nobody", "x", "")
}

// 信寄不出去：对外的回答不变（不泄露有没有账号），日志里说得出是哪种信、为什么，不带地址。修好之后再申请就收得到。
func TestMailTroubleIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	a := e.localAccount("owner", 0)
	e.mail.Break(smtptest.RefuseRcpt)
	e.mustPost(http.StatusNoContent, e.visitor(0), "/auth/recovery/code", body{"email": a.email})
	e.app.settle(e.log)
	logs := e.logs.String()
	for _, want := range []string{`"event":"mail.failed"`, `"letter":"code:recover_password"`, `"cause":"refused"`, `"smtp_code":550`, "verification.send_failed"} {
		if !strings.Contains(logs, want) {
			t.Errorf("日志里没有 %s", want)
		}
	}
	if strings.Contains(logs, a.email) {
		t.Error("日志里有收件地址")
	}
	e.mail.Break(smtptest.NoTrouble)
	e.later(2 * time.Minute)
	e.askRecovery(e.visitor(0), a.email)
}

// 关停时等在途的信发完：刚申请完就停，信照样收得到。
func TestShutdownWaitsForMailIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	a := e.localAccount("owner", 0)
	e.mustPost(http.StatusNoContent, e.visitor(0), "/auth/recovery/code", body{"email": a.email})
	e.app.settle(e.log)
	if n := len(e.mail.Letters()); n != 1 {
		t.Errorf("停下来时寄出了 %d 封", n)
	}
}

// 走完注册、找回、改密码、验证邮箱、确认本人，日志里搜不到口令、验证码、链接、令牌、设备凭据、邮箱。
func TestAccountFlowLogsHoldNoSecretsIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	v := e.visitor(0)
	secrets := map[string]string{"注册的密码": goodPassword, "找回的密码": newPassword, "改的密码": newPassword + "-2", "输错的密码": "wrong-password-typed"}
	keep := func(label string, r reply) {
		secrets[label+"的访问令牌"], secrets[label+"的续期令牌"] = r.Session.AccessToken, r.Session.RefreshToken
		if r.Session.Device.Credential != "" {
			secrets[label+"的设备凭据"] = r.Session.Device.Credential
		}
	}
	name, email, next := e.tag+"-logs", e.address("logs"), e.address("logs-next")
	secrets["邮箱"], secrets["新邮箱"] = email, next

	e.mustPost(http.StatusNoContent, v, "/auth/register/code", body{"displayName": name, "email": email})
	secrets["注册的验证码"] = codeIn(t, e.nextLetter(email, "注册验证码"))
	registered := e.mustPost(http.StatusOK, v, "/auth/register", body{"displayName": name, "email": email, "code": secrets["注册的验证码"], "password": goodPassword})
	keep("注册", registered)
	secrets["找回的验证码"], secrets["找回的链接"] = e.askRecovery(v, email)
	recovered := e.mustPost(http.StatusOK, v, "/auth/recovery/complete", body{"link": secrets["找回的链接"], "newPassword": newPassword})
	e.nextLetter(email, "密码已重设")
	keep("找回", recovered)
	me := visitor{source: e.source(0), lang: "zh", access: recovered.Session.AccessToken, device: recovered.Session.Device.Credential}
	e.refused(http.StatusForbidden, "invalid_credentials", me, "/auth/reauth", body{"password": "wrong-password-typed"})
	confirmed := e.mustPost(http.StatusOK, me, "/auth/reauth", body{"password": newPassword})
	keep("确认本人", confirmed)
	me.access = confirmed.Session.AccessToken
	e.exec("UPDATE users SET email_verified = 0 WHERE id = ?", userid.UserID(registered.Session.AccountID)) // 当作还没验证过
	e.mustPost(http.StatusNoContent, me, "/auth/email/code", body{"newEmail": next})
	secrets["验证邮箱的验证码"] = codeIn(t, e.nextLetter(next, "验证邮箱"))
	moved := e.mustPost(http.StatusOK, me, "/auth/email/confirm", body{"code": secrets["验证邮箱的验证码"]})
	keep("验证邮箱", moved)
	me.access = moved.Session.AccessToken
	secrets["改密码的验证码"] = e.askPasswordChange(me, next)
	changed := e.mustPost(http.StatusOK, me, "/auth/password/change", body{"code": secrets["改密码的验证码"], "newPassword": newPassword + "-2"})
	secrets["改密码的设备凭据"] = changed.Device.Credential
	e.nextLetter(next, "密码已更改")
	e.app.settle(e.log)

	logs := e.logs.String()
	for label, secret := range secrets {
		if len(secret) < 6 {
			t.Fatalf("%s 是 %q，搜不出东西", label, secret)
		}
		if strings.Contains(logs, secret) {
			t.Errorf("日志里有%s", label)
		}
	}
	// 对照：该有的都在，说明搜的地方没错
	id := registered.Session.AccountID
	for _, want := range []string{"account.registered", "password.reset", "email.changed", "stepup.completed", "mail.sent", "code:change_password", "code:change_email", "notice:password_changed", id} {
		if !strings.Contains(logs, want) {
			t.Errorf("日志里没有 %s", want)
		}
	}
	if e.count("SELECT COUNT(*) FROM users WHERE id = ?", userid.UserID(id)) != 1 {
		t.Error("对照：账号不在")
	}
}
