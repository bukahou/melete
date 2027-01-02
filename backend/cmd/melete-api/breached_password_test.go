package main

import (
	"crypto/sha1" //nolint:gosec // 泄露库的协议规定用它
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/identitykernel"
)

// passwordRoute 一条设新密码的路。send 用同一份凭据（验证码、链接、设定码）交一个密码。
type passwordRoute struct {
	name, email string
	visitor     visitor
	path        string
	fields      func(password string) body
}

// passwordRoutes 五条路各走到「只差交新密码」那一步。
func (e *loginEnv) passwordRoutes() []passwordRoute {
	e.t.Helper()
	joining := e.visitor(0)
	name, email := e.tag+"-joining", e.address("joining")
	e.mustPost(http.StatusNoContent, joining, "/auth/register/code", body{"displayName": name, "email": email})
	registerCode := codeIn(e.t, e.nextLetter(email, "注册验证码"))

	byCode, byLink := e.localAccount("by-code", 0), e.localAccount("by-link", 0)
	recoveryCode, _ := e.askRecovery(e.visitor(1), byCode.email)
	_, recoveryLink := e.askRecovery(e.visitor(2), byLink.email)

	_, boss := e.passwordAdmin()
	invited := e.localAccount("invited", 0)
	setup := e.mustManage(http.StatusOK, boss, http.MethodPost, "/admin/users/"+invited.id+"/setup-code", body{"suspectedCompromise": true})
	e.nextLetter(invited.email, "管理员发起了密码重置")

	changing := e.localAccount("changing", 1)
	changing.devices[0].lang = "zh"
	changeCode := e.askPasswordChange(changing.devices[0], changing.email)

	return []passwordRoute{
		{"注册", email, joining, "/auth/register", func(p string) body {
			return body{"displayName": name, "email": email, "code": registerCode, "password": p}
		}},
		{"找回，凭验证码", byCode.email, e.visitor(1), "/auth/recovery/complete", func(p string) body {
			return body{"email": byCode.email, "code": recoveryCode, "newPassword": p}
		}},
		{"找回，凭链接", byLink.email, e.visitor(2), "/auth/recovery/complete", func(p string) body { return body{"link": recoveryLink, "newPassword": p} }},
		{"凭设定码", invited.email, e.visitor(3), "/auth/setup-password", func(p string) body {
			return body{"identifier": invited.email, "code": setup.SetupCode.Code, "newPassword": p}
		}},
		{"改密码", changing.email, changing.devices[0], "/auth/password/change", func(p string) body { return body{"code": changeCode, "newPassword": p} }},
	}
}

// 在别处泄露过的密码，每一条设新密码的路都不收；凭据没有用掉，换一个就成。
func TestBreachedPasswordIsRefusedIntegration(t *testing.T) {
	const leaked = "leaked-elsewhere-1"
	e := newLoginEnv(t, loginOptions{password: freeQuota(), breached: leaked})
	for _, route := range e.passwordRoutes() {
		got := e.refused(http.StatusBadRequest, "password_rejected", route.visitor, route.path, route.fields(leaked))
		if len(got.Problems) != 1 || got.Problems[0].Problem != "breached" || !strings.Contains(got.Message, "泄露") {
			t.Errorf("%s：要说是泄露过：%s", route.name, got.raw)
		}
		e.refused(http.StatusUnauthorized, "invalid_credentials", e.visitor(9), "/auth/password", body{"email": route.email, "password": leaked})
		if done := e.mustPost(http.StatusOK, route.visitor, route.path, route.fields(newPassword)); done.PasswordBreached {
			t.Errorf("%s：%s", route.name, done.raw)
		}
		e.mustLogIn(e.source(9), route.email, newPassword, "")
	}
}

// 泄露库查不成时照样放行，每次都留痕；日志里没有密码、密码哈希的任何一段、邮箱。
func TestBreachLookupDownLetsPasswordsThroughIntegration(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, _, _ := w.(http.Hijacker).Hijack() // 接了就断
		_ = conn.Close()
	}))
	t.Cleanup(down.Close)
	e := newLoginEnv(t, loginOptions{password: freeQuota(), breachLookup: identitykernel.PwnedPasswordsAt(down.URL, time.Second)})
	const event = `"event":"password.breach_check_unavailable"`
	for n, route := range e.passwordRoutes() {
		if done := e.mustPost(http.StatusOK, route.visitor, route.path, route.fields(newPassword)); done.PasswordBreached {
			t.Errorf("%s：没查成不能说成泄露过：%s", route.name, done.raw)
		}
		if got := strings.Count(e.logs.String(), event); got != n+1 {
			t.Errorf("%s：第 %d 次放行之后，日志里有 %d 条", route.name, n+1, got)
		}
		if strings.Contains(e.logs.String(), route.email) {
			t.Errorf("%s：日志里有邮箱", route.name)
		}
	}
	sum := sha1.Sum([]byte(newPassword)) //nolint:gosec // 见上
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	logs := strings.ToUpper(e.logs.String())
	for label, secret := range map[string]string{"密码": newPassword, "密码哈希的前 5 位": "RANGE/" + hash[:5], "查询的地址": down.URL} {
		if strings.Contains(logs, strings.ToUpper(secret)) {
			t.Errorf("日志里有%s", label)
		}
	}
}
