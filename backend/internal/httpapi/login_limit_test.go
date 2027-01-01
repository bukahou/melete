package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"github.com/bukahou/melete/backend/internal/clientsource"
	"github.com/bukahou/melete/backend/internal/sourcelimit"
)

func limited(password, social int) http.Handler {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	quota := func(burst int) sourcelimit.Quota { return sourcelimit.Quota{PerMinute: 60, Burst: burst} }
	return clientsource.Middleware(LimitLogins(
		LoginQuotas{Password: quota(password), Registration: quota(password), Recovery: quota(password), SocialStart: quota(social)},
		"/api/v1", []string{"/auth/oidc/start", "/auth/federation/google/start"}, "https://web.example.test")(ok))
}

func visit(h http.Handler, method, target, address string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	if address != "" {
		r.Header.Set(clientsource.Header, address)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// 密码登录太频繁：429，说得出还要等多久，回答与身份内核锁定时同一种，客户端一套处理。
func TestPasswordLoginIsLimitedBySource(t *testing.T) {
	h := limited(3, 3)
	login := func(address string) *httptest.ResponseRecorder {
		return visit(h, "POST", "/api/v1/auth/password", address)
	}
	for i := range 3 {
		if w := login("203.0.113.1"); w.Code != http.StatusNoContent {
			t.Fatalf("第 %d 次不该被拦：%d", i+1, w.Code)
		}
	}
	w := login("203.0.113.1")
	var body struct {
		Reason     string
		Message    string
		RetryAfter int
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusTooManyRequests || body.Reason != "throttled" || body.Message == "" || body.RetryAfter < 1 || w.Header().Get("Retry-After") != strconv.Itoa(body.RetryAfter) {
		t.Errorf("%d %+v，头 %q", w.Code, body, w.Header().Get("Retry-After"))
	}
	if login("203.0.113.2").Code != http.StatusNoContent {
		t.Error("别的来源不受影响")
	}

	// IPv6 一个 /64 是一个来源
	for i := range 3 {
		if login("2001:db8:1:2::"+strconv.Itoa(i+1)).Code != http.StatusNoContent {
			t.Fatal("还没到额度")
		}
	}
	if login("2001:db8:1:2:ffff::9").Code != http.StatusTooManyRequests || login("2001:db8:1:3::1").Code != http.StatusNoContent {
		t.Error("IPv6 应按 /64 计")
	}

	// 认不出来源的不限：⛔ 不能让大家挤在一份额度里
	for range 50 {
		if login("").Code != http.StatusNoContent || login("unknown").Code != http.StatusNoContent {
			t.Fatal("认不出来源的被限了")
		}
	}
}

// 第三方登录的几个出发地址合计；被限时送回登录页或 App 说明稍后再试，外站的 next 不带。
func TestSocialStartIsLimited(t *testing.T) {
	const visitor = "203.0.113.1"
	h := limited(1, 2)
	if visit(h, "GET", "/api/v1/auth/oidc/start", visitor).Code != http.StatusNoContent || visit(h, "GET", "/api/v1/auth/federation/google/start", visitor).Code != http.StatusNoContent {
		t.Fatal("还没到额度")
	}
	for next, want := range map[string]string{
		"/banks":                 "https://web.example.test/auth/login?oidc_error=upstream",
		"melete://auth/callback": "melete://auth/callback?oidc_error=upstream",
		"https://evil.example":   "https://web.example.test/auth/login?oidc_error=upstream",
	} {
		w := visit(h, "GET", "/api/v1/auth/oidc/start?next="+url.QueryEscape(next), visitor)
		if w.Code != http.StatusFound || w.Header().Get("Location") != want {
			t.Errorf("next=%s：%d %s", next, w.Code, w.Header().Get("Location"))
		}
	}
	if visit(h, "POST", "/api/v1/auth/password", visitor).Code != http.StatusNoContent {
		t.Error("两组各算各的")
	}
}

// 注册、找回、登录着的人确认本人与改密码也限：各组各算各的，同一组里合计。
func TestAccountFlowsAreLimited(t *testing.T) {
	const visitor = "203.0.113.1"
	h := limited(4, 1)
	groups := [][]string{
		{"/auth/password"},
		{"/auth/register/code", "/auth/register"},
		{"/auth/recovery/code", "/auth/recovery/complete", "/auth/setup-password"},
		{"/auth/reauth", "/auth/password/code", "/auth/password/change"},
	}
	for _, paths := range groups {
		for i := range 4 {
			if path := paths[i%len(paths)]; visit(h, "POST", "/api/v1"+path, visitor).Code != http.StatusNoContent {
				t.Fatalf("%s：还没到额度，或被别的组用掉了", path)
			}
		}
		for _, path := range paths {
			if w := visit(h, "POST", "/api/v1"+path, visitor); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
				t.Errorf("%s：%d", path, w.Code)
			}
		}
	}
}

// 续期、登出、回调、读题目都不限：限了会让已登录的人掉线。
func TestOtherPathsAreNotLimited(t *testing.T) {
	h := limited(1, 1)
	for _, entry := range [][2]string{
		{"POST", "/api/v1/auth/refresh"}, {"POST", "/api/v1/auth/logout"}, {"GET", "/api/v1/auth/oidc/callback"},
		{"GET", "/api/v1/auth/federation/google/callback"}, {"GET", "/api/v1/auth/sessions"}, {"GET", "/api/v1/banks"}, {"GET", "/api/v1/auth/password"},
		{"GET", "/api/v1/auth/options"}, {"GET", "/api/v1/auth/account"},
	} {
		for range 20 {
			if w := visit(h, entry[0], entry[1], "203.0.113.1"); w.Code != http.StatusNoContent {
				t.Fatalf("%v 被限了：%d", entry, w.Code)
			}
		}
	}
}
