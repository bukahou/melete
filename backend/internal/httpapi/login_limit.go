package httpapi

import (
	"net/http"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/clientsource"
	"github.com/bukahou/melete/backend/internal/loginreturn"
	"github.com/bukahou/melete/backend/internal/sourcelimit"
)

// 登录、注册、找回这些接口的按来源限频率（IPv6 按 /64）。
//
// 为什么要有：核对或设一次口令很贵（每次占满一个核几十毫秒、近二十 MiB 内存），同时能算的个数有限；一个来源狂发，
// 所有人的登录都要排队。身份内核数的是「错了几次、寄了几封」，管不到「发得多快」；「用户名有人用了」它也不计次数。
//
// ⛔ 续期、登出、第三方登录的回调不限：限了会让已登录的人掉线，或让登录停在半路。

// LoginQuotas 各组的额度。每组各记各的：注册被限的，照样登得进、找得回。
type LoginQuotas struct {
	// Password 密码登录；登录着的人确认本人、改密码与它额度相同，另记一份
	Password sourcelimit.Quota
	// Registration 注册的两步合计
	Registration sourcelimit.Quota
	// Recovery 找回的两步与凭设定码设密码合计
	Recovery sourcelimit.Quota
	// SocialStart 第三方登录的几个出发地址合计（点一次登录经过一到两个）
	SocialStart sourcelimit.Quota
}

// LimitLogins 按来源限频率的中间件，要排在 clientsource.Middleware 与 httplocale.NegotiateLocale 之后（被限时的说明按语言给）。base 是 API 的根路径。
// socialStartPaths 相对于它；第三方登录是整页跳转，被限时送回发起方说明「稍后再试」，不让人看到一段 JSON。
func LimitLogins(quotas LoginQuotas, base string, socialStartPaths []string, webOrigin string) func(http.Handler) http.Handler {
	guards := http.NewServeMux()
	guard := func(group string, quota sourcelimit.Quota, paths ...string) {
		limiter := newLoginLimiter(group, quota)
		for _, path := range paths {
			guards.Handle("POST "+base+path, loginGuard{limiter, refuseWithReason})
		}
	}
	guard("password", quotas.Password, PasswordLoginPath)
	guard("reverify", quotas.Password, reauthPath, passwordChangeCodePath, passwordChangePath)
	guard("registration", quotas.Registration, registrationCodePath, registerPath)
	guard("recovery", quotas.Recovery, recoveryCodePath, recoveryCompletePath, setupPasswordPath)

	social := newLoginLimiter("social_start", quotas.SocialStart)
	for _, path := range socialStartPaths {
		guards.Handle("GET "+base+path, loginGuard{social, func(w http.ResponseWriter, r *http.Request, _ int) {
			next := r.URL.Query().Get("next")
			if !loginreturn.SafeNext(next) {
				next = ""
			}
			http.Redirect(w, r, loginreturn.FailureURL(webOrigin, loginreturn.ReasonUpstream, next), http.StatusFound)
		}})
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 用 ServeMux 只为认地址，不会真的调它的处理器；没登记的地址与方法直接放行
			handler, _ := guards.Handler(r)
			if guard, ok := handler.(loginGuard); ok {
				wait := guard.limiter.Admit(r.Context(), clientsource.KeyOf(clientsource.AddressFrom(r.Context())))
				if wait > 0 {
					guard.refuse(w, r, sourcelimit.WholeSeconds(wait))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// refuseWithReason 与被锁定是同一种回答，客户端一套处理。
func refuseWithReason(w http.ResponseWriter, r *http.Request, seconds int) {
	_ = failureResponse{status: http.StatusTooManyRequests, body: api.AuthFailure{
		Message: messageFor(r.Context(), localaccount.CodeThrottled, flowSignIn), Reason: string(localaccount.CodeThrottled), RetryAfter: &seconds,
	}}.write(w)
}

func newLoginLimiter(group string, quota sourcelimit.Quota) *sourcelimit.Limiter {
	return sourcelimit.NewLimiter(quota, sourcelimit.Notes{
		Denied: "这个来源太频繁，已拒绝", DeniedEvent: "auth.rate_limited",
		Unresolved: "认不出请求来源，这段时间不限频率", UnresolvedEvent: "auth.rate_limit_source_unresolved",
		Attrs: []any{"group", group},
	})
}

// loginGuard 一组地址用哪个限流器、被限时怎么回。
type loginGuard struct {
	limiter *sourcelimit.Limiter
	refuse  func(w http.ResponseWriter, r *http.Request, retryAfterSeconds int)
}

func (loginGuard) ServeHTTP(http.ResponseWriter, *http.Request) {}
