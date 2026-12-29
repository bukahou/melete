package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/bukahou/melete/backend/internal/sourcelimit"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 没做成时给人看的说明跟着 Accept-Language 走：真的路由、真的中间件次序。每个原因码 × 流程见 httpapi 的测试。
func TestFailuresFollowTheRequestLanguageIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	a := e.localAccount("owner", 1)
	in := a.devices[0]
	wrong := body{"username": a.username, "password": "wrong-password"}
	for lang, want := range map[string]string{
		"ja": "ユーザー名またはパスワードが違います", "ja-JP,ja;q=0.9,zh;q=0.8": "ユーザー名またはパスワードが違います",
		"zh": "用户名或密码错误", "": "用户名或密码错误", "ko": "用户名或密码错误", "en-US": "用户名或密码错误", "zh-TW, ja;q=0.5": "用户名或密码错误",
	} {
		if got := e.refused(http.StatusUnauthorized, "invalid_credentials", visitor{source: e.source(1), lang: lang}, "/auth/password", wrong); got.Message != want {
			t.Errorf("%q：%s", lang, got.Message)
		}
	}

	ja := visitor{source: e.source(2), lang: "ja"}
	member := visitor{source: e.source(2), lang: "ja", access: in.access}
	for _, c := range []struct {
		status       int
		reason, want string
		who          visitor
		path         string
		payload      body
	}{
		{http.StatusBadRequest, "invalid_code", "確認コードが違うか、期限が切れています", ja, "/auth/recovery/complete", body{"email": a.email, "code": "000000", "newPassword": goodPassword + "-2"}},
		{http.StatusBadRequest, "invalid_code", "このリンクは使えません。もう一度メールを送ってください", ja, "/auth/recovery/complete", body{"link": "nope", "newPassword": goodPassword + "-2"}},
		{http.StatusBadRequest, "invalid_code", "ログイン名か設定コードが違うか、コードの期限が切れています", ja, "/auth/setup-password", body{"identifier": a.username, "code": "nope", "newPassword": goodPassword + "-2"}},
		{http.StatusConflict, "username_taken", "このユーザー名はすでに使われています", ja, "/auth/register/code", body{"username": a.username, "email": e.address("new")}},
		{http.StatusForbidden, "invalid_credentials", "パスワードが違います", member, "/auth/reauth", body{"password": "wrong-password"}},
		{http.StatusBadRequest, "invalid_request", "今のメールアドレスと同じです", member, "/auth/email/code", body{"newEmail": a.email}},
	} {
		if got := e.refused(c.status, c.reason, c.who, c.path, c.payload); got.Message != c.want {
			t.Errorf("%s：%s", c.path, got.Message)
		}
	}
	short := e.refused(http.StatusBadRequest, "password_rejected", ja, "/auth/setup-password", body{"identifier": a.username, "code": "nope", "newPassword": "x"})
	if !strings.HasPrefix(short.Message, "このパスワードは使えません。短すぎます。") || len(short.Problems) == 0 {
		t.Errorf("%s", short.raw)
	}

	// 做到一半会话在别处结束了；管理接口对不是管理员的人
	if got := e.post(visitor{lang: "ja", access: in.access}, "/admin/lockouts/addresses/unlock", body{"address": "203.0.113.1"}); got.status != http.StatusNotFound || got.Message != "見つかりません" {
		t.Errorf("%d %s", got.status, got.raw)
	}
	e.works(in.access)
	e.exec("UPDATE user_sessions SET revoked_at = UTC_TIMESTAMP() WHERE user_id = ?", userid.UserID(a.id))
	if got := e.post(member, "/auth/reauth", body{"password": goodPassword}); got.status != http.StatusUnauthorized || got.Message != "ログインが無効になりました。もう一度ログインしてください" {
		t.Errorf("%d %s", got.status, got.raw)
	}
}

// 限频率的那一种由中间件直接回，也要跟着语言。
func TestRateLimitAnswerFollowsTheRequestLanguageIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: sourcelimit.Quota{PerMinute: 1, Burst: 1}})
	for i, c := range [][2]string{{"ja", "試行回数が多すぎます。しばらくしてからもう一度お試しください"}, {"zh", "试得太多了，过几分钟再试"}, {"", "试得太多了，过几分钟再试"}} {
		who := visitor{source: e.source(i), lang: c[0]}
		e.post(who, "/auth/password", body{"username": "nobody-" + e.tag, "password": "x"})
		got := e.refused(http.StatusTooManyRequests, "throttled", who, "/auth/password", body{"username": "nobody-" + e.tag, "password": "x"})
		if got.Message != c[1] || got.RetryAfter < 1 {
			t.Errorf("%q：%s", c[0], got.raw)
		}
	}
}
