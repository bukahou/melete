package httpauth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// HidePaths 与 RequireUserExcept 同一纪律：【完整路径】，⛔ 不是前缀。
//
// ⭐ 两个方向都要有：列出的必须 404（防「从不生效」），没列出的必须放行
// （防「一律 404」或退化成前缀匹配）—— 只测一个方向，错的实现也能全绿。
func TestHidePathsIsExactPathNotPrefix(t *testing.T) {
	mw := HidePaths("/api/v1/auth/password", "/api/v1/auth/password/change")
	var reached bool
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }))

	cases := map[string]struct {
		method, path string
		wantHidden   bool
	}{
		"列出的路径 → 404":      {http.MethodPost, "/api/v1/auth/password", true},
		"不论方法 → GET 也 404": {http.MethodGet, "/api/v1/auth/password", true},
		"尾随斜杠 → 同样 404":    {http.MethodPost, "/api/v1/auth/password/", true},
		"列出的另一条 → 404":     {http.MethodPost, "/api/v1/auth/password/change", true},
		// 🔴 下面两条是本测试的意义：它们以列出的路径为前缀（改成前缀匹配，红的正是这两条）
		"同前缀但没列出 → 放行":          {http.MethodPost, "/api/v1/auth/passwordless", false},
		"更深一层但没列出 → 放行":         {http.MethodPost, "/api/v1/auth/password/reset", false},
		"同一族之外的 /auth/ 端点 → 放行": {http.MethodPost, "/api/v1/auth/refresh", false},
		"完全无关的业务端点 → 放行":        {http.MethodGet, "/api/v1/me/progress", false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			reached = false
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
			if c.wantHidden {
				if rec.Code != http.StatusNotFound || reached {
					t.Fatalf("%s %s → %d（到达 handler: %v），期望 404 且不到达", c.method, c.path, rec.Code, reached)
				}
				return
			}
			if !reached {
				t.Fatalf("%s %s 被拦下（%d），期望放行\n"+
					"⚠️ 若这里是 404，说明隐藏退化成了前缀匹配 —— 关掉一个功能会顺带藏掉别的端点",
					c.method, c.path, rec.Code)
			}
		})
	}
}

// 登录、注册、找回这一族的回答都不许缓存，哪怕出错；别的地址不受影响。
func TestNoStore(t *testing.T) {
	h := NoStore("/api/v1/auth/", "/api/v1/admin/")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	for path, want := range map[string]string{
		"/api/v1/auth/password": "no-store", "/api/v1/auth/register": "no-store", "/api/v1/auth/oidc/callback": "no-store", "/api/v1/banks": "",
		"/api/v1/admin/users": "no-store",
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		if got := w.Header().Get("Cache-Control"); got != want {
			t.Errorf("%s：%q，期望 %q", path, got, want)
		}
	}
}

// 路径里有编号的、只藏某个方法的：列出的 404，没列出的（同一个地址的别的方法、别的动作）放行。
func TestHideRoutes(t *testing.T) {
	var reached bool
	h := HideRoutes("/api/v1", "POST /admin/users", "/admin/users/{userId}", "/admin/users/{userId}/unlock", "/admin/mail")(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	for one, hidden := range map[string]bool{
		"POST /api/v1/admin/users":             true,
		"POST /api/v1/admin/users/":            true,
		"GET /api/v1/admin/users":              false,
		"GET /api/v1/admin/users/1f":           true,
		"GET /api/v1/admin/users/1f/":          true,
		"GET /api/v1/admin/users/%31f":         true,
		"POST /api/v1/admin/users/1f/unlock":   true,
		"PUT /api/v1/admin/users/1f/tier":      false,
		"DELETE /api/v1/admin/mail":            true,
		"GET /api/v1/admin/mailbox":            false,
		"POST /api/v1/admin/users/1f/unlock/x": false,
		"GET /admin/mail":                      false,
	} {
		method, path, _ := strings.Cut(one, " ")
		reached = false
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		if reached == hidden || hidden && rec.Code != http.StatusNotFound {
			t.Errorf("%s：放行 %v，状态 %d；该藏 = %v", one, reached, rec.Code, hidden)
		}
	}
}
