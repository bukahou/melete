// Package httpauth 是 melete-api 的入站认证。
//
// 只有一层：Authorization: Bearer <access token>，由 internal/auth 验签。
// 另有一道排在它前面的闸：HidePaths —— 本环境没打开的功能，端点一律 404。
//
// **曾经还有一层服务间共享密钥，已随「API 对公网暴露」一并移除**
// —— 原生 App 反编译即得共享密钥，
// 而公网攻击者本就不在集群内 —— 那一层挡不住任何人，只会阻碍 iOS 端。
package httpauth

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/bukahou/melete/backend/internal/auth"
)

type ctxKey int

const (
	accountKey ctxKey = iota
	sessionKey
)

// Authenticator 核对一张访问令牌：签名、有效期、有没有被吊销 —— 接口定义在使用方，便于测试替换。
type Authenticator interface {
	Authenticate(ctx context.Context, raw string) (auth.Claims, error)
}

// AccountID 从请求上下文取出已认证的账号 id（canonical UUID 文本）。
//
// ⚠️ 2026-09-07 起是 string 而不是 int64（案卷 §22.2 的 UUIDv7）。
// 空串一律视为未认证 —— ⛔ 与旧的 `id > 0` 同一条纪律：
// 零值不得被当成一个合法身份。
func AccountID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(accountKey).(string)
	return id, ok && id != ""
}

// SessionID 取出当前这张票所属的会话 id。
//
// ⭐ 「登出其它设备」要靠它决定保留哪一条 —— 而那个信息只能来自
// 【当前这张票】。⛔ 绝不能由客户端在请求体里指定，否则任何人都能构造
// 一个「保留别人的会话、踢掉我的」的请求。
//
// ⚠️ 可能为空（令牌里没写）。调用方必须处理空值，
// ⛔ 且不得在空值时退化成「登出全部」。
func SessionID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(sessionKey).(string)
	return id, ok && id != ""
}

// RequireUserExcept 验签 access token 并把身份注入上下文，
// 放行 exempt 中列出的**完整路径**（拿到 token 之前本就无 token 可验）。
//
// 为什么是「一个中间件 + 路径豁免」而不是「两组路由各挂各的」：
// 生成的路由表只能向同一个 chi 路由器注册一次，注册两遍会 panic。
//
// ⛔⛔ 2026-09-07 从【前缀匹配】改成【完整路径匹配】。
//
// ⚠️ 起因是一个我自己当场造出来的缺陷：新加的 `/auth/sessions`
// （会话列表，必须认证）落进了 `/auth/` 这个豁免前缀 ——
// 端点等于没挂认证。这次是 requireAccount 失败关闭兜住了（返回 500），
// ⛔ 但那是运气，不是设计。
//
// ⭐ 真正的问题不是这一处，是这个【形状】：前缀豁免意味着
// 「以后每一个加在 /auth/ 下的端点都默认是公开的」，
// 而加端点的人不会去读中间件。改成完整路径之后，
// 忘记登记的新端点会【要求认证】而不是【放弃认证】——
// ⇒ 默认值通向安全的那一侧，与模块把 RotateUnknown 放在零值位同源。
func RequireUserExcept(tokens Authenticator, exempt ...string) func(http.Handler) http.Handler {
	allow := make(map[string]bool, len(exempt))
	for _, p := range exempt {
		allow[p] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if allow[strings.TrimSuffix(r.URL.Path, "/")] {
				next.ServeHTTP(w, r)
				return
			}
			raw, ok := bearerToken(r)
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "缺少访问令牌")
				return
			}
			claims, err := tokens.Authenticate(r.Context(), raw)
			if err != nil {
				// 401 是给客户端的信号：拦截器见到它会自动去 refresh
				writeJSONError(w, http.StatusUnauthorized, "访问令牌无效或已过期")
				return
			}
			ctx := context.WithValue(r.Context(), accountKey, claims.UserID)
			ctx = context.WithValue(ctx, sessionKey, claims.SessionID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// HidePaths 让列出的**完整路径**对任何方法、任何调用方都返回 404 ——
// 某个功能在本环境没有打开时用（P9 #39：本地密码账号）。
//
// ⭐ 404 而不是 403：「这里没有这个功能」，与网页上「看不到 = 404」同一条规则。
// ⛔ 与 RequireUserExcept 同一纪律：完整路径，⛔ 不是前缀 —— 隐藏 /auth/password
// 不得顺带藏掉同前缀的其它端点；要藏的每一个都显式列出。
// ⚠️ 必须挂在 RequireUserExcept 之前：那一族里要认证的端点（改密码），
// 对匿名请求也该是 404，⛔ 而不是先回一个 401 暴露「这里有东西」。
func HidePaths(paths ...string) func(http.Handler) http.Handler {
	hidden := make(map[string]bool, len(paths))
	for _, p := range paths {
		hidden[p] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hidden[strings.TrimSuffix(r.URL.Path, "/")] {
				writeJSONError(w, http.StatusNotFound, "未找到")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// HideRoutes 同 HidePaths，给两种写不成一个完整路径的：路径里有编号的（/admin/users/{userId}/unlock），
// 与同一个地址上只藏某个方法的（POST /admin/users）。写法同 http.ServeMux，base 是 API 的根路径。
func HideRoutes(base string, patterns ...string) func(http.Handler) http.Handler {
	hidden := http.NewServeMux()
	for _, p := range patterns {
		method, path, both := strings.Cut(p, " ")
		if !both {
			method, path = "", p
		}
		hidden.Handle(strings.TrimSpace(method+" "+base+path), http.NotFoundHandler())
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			trimmed := r.Clone(r.Context())
			trimmed.URL.Path = strings.TrimSuffix(r.URL.Path, "/")
			if _, pattern := hidden.Handler(trimmed); pattern != "" {
				writeJSONError(w, http.StatusNotFound, "未找到")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// NoStore 这几个前缀下的回答都不许缓存：里面有令牌、设备凭据、设定码，或看得出一个人的账号。
//
// ⭐ 按前缀、不逐条列：漏登记一条的后果在这里是「多禁了一个缓存」，反过来才是令牌留在别人的缓存里。
func NoStore(prefixes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(r.URL.Path, p) }) {
				w.Header().Set("Cache-Control", "no-store")
			}
			next.ServeHTTP(w, r)
		})
	}
}

func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	return h[len(prefix):], true
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(`{"message":"` + msg + `"}`))
}

// LimitBody 请求体最大多少字节；超过的读到一半就断，由解析那一步报请求不合法。
func LimitBody(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}
