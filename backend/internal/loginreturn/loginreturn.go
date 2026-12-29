// Package loginreturn 第三方登录结束之后把浏览器送回哪里：能回到哪些地址、成功与失败的跳转地址长什么样。
//
// 两条登录路（经 akasha、直连上游）共用这一份 —— 网页的回调页、登录页与 iOS 都按同一个形状解析，
// 走哪条路对它们没有区别。本包不认识账号、不签令牌。
package loginreturn

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/bukahou/akasha/pkg/idp/rp"
)

// nativeCallback 原生 App 的回调地址 —— 精确常量，不是前缀白名单。
//
// 放行任意 "melete://" 开头的地址等于把开放重定向搬到自定义 scheme 上。
// 自定义 scheme 在 iOS 上任何 App 都能注册（RFC 8252 §8.1），真正挡住抢注的是
// 客户端必须用 ASWebAuthenticationSession —— 系统把回调直接交回发起会话的 App。
const nativeCallback = "melete://auth/callback"

const (
	// webCallbackPath 网页收票据的地址（web 的 route handler）
	webCallbackPath = "/auth/callback"
	// webLoginPath 网页的登录页：没登录成功的都落到这里，由它按原因码说明
	webLoginPath = "/auth/login"
)

// Reason 登录没成功的原因码，放在 oidc_error 里交给客户端。
//
// 只给原因码、不给文案：直接回显文案的话，谁都能构造一个带任意提示的链接，借可信域名行骗。
type Reason string

const (
	// ReasonCancelled 用户在上游取消
	ReasonCancelled Reason = "cancelled"
	// ReasonState 往返状态对不上（过期、换了浏览器、伪造的回调）。这时拿不到要回到哪里
	ReasonState Reason = "state"
	// ReasonUpstream 上游暂时不可用
	ReasonUpstream Reason = "upstream"
	// ReasonBanned 账号已停用
	ReasonBanned Reason = "banned"
	// ReasonApplication 本站出错（建号、签发……）
	ReasonApplication Reason = "application"
)

// IsNative 这个回跳目标是不是原生 App。
//
// 允许带查询串（?then=/questions/1）：应用内目标由 App 自己挂在上面 —— 对原生 App 来说 next 本身就是终点。
func IsNative(next string) bool {
	return next == nativeCallback || strings.HasPrefix(next, nativeCallback+"?")
}

// IsWebCallback 这个回跳目标是不是网页收票据的那一页自己。
//
// 允许带查询串：网页在出发时把一个随机值挂在上面、在浏览器里也记一份，回来时核对是不是同一个浏览器 ——
// 与原生 App 一样，next 本身就是终点。
func IsWebCallback(next string) bool {
	return next == webCallbackPath || strings.HasPrefix(next, webCallbackPath+"?")
}

// SafeNext 登录之后能不能回到 next：本站路径（判据用身份内核的那一份，不重写），或原生 App 的回调。
func SafeNext(next string) bool {
	return IsNative(next) || rp.DefaultSafeNext(next)
}

// DeviceOf 会话的设备标识（「我的登录设备」里显示）：从哪种客户端发起的，由回跳目标看得出来。
func DeviceOf(next string) string {
	if IsNative(next) {
		return "oidc/ios"
	}
	return "oidc/web"
}

// UsesTicket 登录成功后，续期令牌是不是当一次性票据放在网址的查询串里（SuccessURL 的网页那一种）。
//
// 查询串会进日志与浏览记录，所以那一张要建成只能换一次的；原生 App 的放在 fragment 里，不经过任何服务器。
func UsesTicket(next string) bool { return !IsNative(next) }

// Tokens 登录成功后交给客户端的令牌。
type Tokens struct {
	Access string
	// Refresh UsesTicket 的，要是一张一次性的票据
	Refresh string
	// ExpiresIn access 还有多少秒过期
	ExpiresIn int
}

// SuccessURL 登录成功后的跳转地址。next 要先过 SafeNext；空串 = 回默认页。
//
//   - 原生 App：整对令牌放在 fragment（#）里 —— fragment 不发给任何服务器，不进日志与 Referer；
//     系统认证会话看到这个 scheme 就结束，并把整个地址交回 App。
//   - 网页：只把 refresh token 当一次性票据放进查询串（web 的令牌存 httpOnly cookie，浏览器脚本不参与），
//     web 服务端立刻拿它去 /auth/refresh 换一对新的 —— 换过之后地址里那张就作废了。next 是收票据的那一页自己时，
//     它自带的查询串原样留着；是别的路径时放在 next 里带过去。
func SuccessURL(webOrigin string, tokens Tokens, next string) string {
	if IsNative(next) {
		fragment := url.Values{}
		fragment.Set("access_token", tokens.Access)
		fragment.Set("refresh_token", tokens.Refresh)
		fragment.Set("expires_in", strconv.Itoa(tokens.ExpiresIn))
		return next + "#" + fragment.Encode()
	}
	if IsWebCallback(next) {
		return toWebCallback(webOrigin, next, "ticket", tokens.Refresh)
	}
	query := url.Values{"ticket": {tokens.Refresh}}
	if next != "" {
		query.Set("next", next)
	}
	return onWeb(webOrigin, webCallbackPath, query)
}

// FailureURL 登录没成功时的跳转地址。发起方是原生 App 的送回 App（它收不到网页；next 自带的查询串不带回）；
// next 是网页收票据的那一页自己时回到它，由它决定再去哪；其余落到网页的登录页。
func FailureURL(webOrigin string, reason Reason, next string) string {
	query := url.Values{"oidc_error": {string(reason)}}
	if IsNative(next) {
		return nativeCallback + "?" + query.Encode()
	}
	if IsWebCallback(next) {
		return toWebCallback(webOrigin, next, "oidc_error", string(reason))
	}
	return onWeb(webOrigin, webLoginPath, query)
}

// toWebCallback 回到收票据的那一页，留着它自带的查询串。name 已经有了的盖掉：⛔ 不能由发起的地址冒充结果。
func toWebCallback(webOrigin, next, name, value string) string {
	_, raw, _ := strings.Cut(next, "?")
	query, err := url.ParseQuery(raw)
	if err != nil { // 不成样子的不带回
		query = url.Values{}
	}
	query.Del("ticket")
	query.Del("oidc_error")
	query.Set(name, value)
	return onWeb(webOrigin, webCallbackPath, query)
}

func onWeb(webOrigin, path string, query url.Values) string {
	return strings.TrimRight(webOrigin, "/") + path + "?" + query.Encode()
}
