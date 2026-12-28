// oidc.go：后端替所有客户端当 Akasha 的 OIDC client —— 「经 akasha 登录」这条路的两个【浏览器导航】端点。
//
// 另一条路是直连上游（internal/identitykernel）。固定的登录入口走哪条由部署配置决定；
// 本文件的回调地址一直挂着：切换那一刻正在途中的登录也能走完。
//
// 为什么是后端而不是 App / web 自己走 OIDC：
//
//	· Akasha 里 melete 是 confidential client，/token 强制校验 client_secret，
//	  不因带 PKCE 而放行 —— 原生 App 拿不到 secret，兑换必失败
//	· Akasha 是 pairwise sub（HMAC(client_id, user)）—— 另注册一个 public client
//	  会让同一个人在 iOS 上变成另一个 melete 账号
//	· 所以 Akasha 只该见过【一个】client：本服务。web 与 iOS 都经这里进出，
//	  同一 client_id → 同一 sub → 同一账号。
//
// 流程：客户端打开固定入口 → 302 Akasha → 回 /auth/oidc/callback
// → 验 state / 换 code / 验 id_token+nonce（akasha/pkg/idp/rp）→ 确立账号 → 签本站双 token
// → 302 回客户端（形状见 loginreturn）。id_token 到此为止，客户端手里只有本站签的 token。
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bukahou/akasha/pkg/idp/rp"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/loginreturn"
)

// OIDCConfig 后端作为 OIDC client 所需的全部配置。
type OIDCConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURL 本服务的回调地址，须与 Akasha 白名单逐字一致。
	RedirectURL string
	// CookieSecret 状态 cookie 的签名密钥（rp 会 HKDF 派生，可与 JWT 密钥同源）。
	CookieSecret string
	// WebOrigin web 前端的源，登录完成后把浏览器送回这里。
	WebOrigin string
	// MountPath 两个端点挂在哪个前缀下（含 /auth/oidc），用作状态 cookie 的 Path。
	MountPath string
}

// initRetryInterval Akasha 不可达时的最小重试间隔，免得每个请求都去拉 discovery。
const initRetryInterval = 15 * time.Second

// OIDCHandler 「经 akasha 登录」的出发与回调。
//
// flow 懒初始化：构造时试拉一次 Akasha 的 discovery，拉不到不算失败 ——
// Akasha 是登录页上的一个额外按钮，不是本服务的依赖，密码登录不受影响。
type OIDCHandler struct {
	mu          sync.Mutex
	flow        *rp.Flow
	lastAttempt time.Time

	cfg  OIDCConfig
	auth *auth.Service
	log  *slog.Logger
}

func NewOIDCHandler(ctx context.Context, cfg OIDCConfig, authSvc *auth.Service, log *slog.Logger) *OIDCHandler {
	if log == nil {
		log = slog.Default()
	}
	h := &OIDCHandler{cfg: cfg, auth: authSvc, log: log}
	if err := h.ensureFlow(ctx); err != nil {
		log.Warn("Akasha 第三方登录暂不可用，将在请求时重试", "issuer", cfg.Issuer, "err", err)
	} else {
		log.Info("Akasha 第三方登录已就绪", "issuer", cfg.Issuer, "redirect", cfg.RedirectURL)
	}
	return h
}

func (h *OIDCHandler) ensureFlow(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.flow != nil {
		return nil
	}
	if time.Since(h.lastAttempt) < initRetryInterval {
		return errors.New("Akasha 暂不可用，稍后重试")
	}
	h.lastAttempt = time.Now()

	flow, err := rp.New(ctx, rp.Config{
		IssuerURL:    h.cfg.Issuer,
		ClientID:     h.cfg.ClientID,
		ClientSecret: h.cfg.ClientSecret,
		RedirectURL:  h.cfg.RedirectURL,
		Scopes:       []string{"openid", "email", "profile"},
		CookieSecret: h.cfg.CookieSecret,
		CookiePrefix: "melete_oidc_",
		CookiePath:   strings.TrimRight(h.cfg.MountPath, "/") + "/",
		CookieSecure: strings.HasPrefix(h.cfg.RedirectURL, "https://"),
		Logger:       h.log,

		OnAuthenticated: h.onAuthenticated,
		OnError:         h.onError,
		SafeNext:        loginreturn.SafeNext,
	})
	if err != nil {
		return fmt.Errorf("初始化 Akasha 登录流程: %w", err)
	}
	h.flow = flow
	return nil
}

// Start 出发：生成往返状态、去 Akasha 的授权页。
//
// 两个端点走裸路由而非 OpenAPI 生成层：响应是 302 + Set-Cookie，生成层是为 JSON 设计的。
// 规格里仍登记了它们（codegen 排除其 operationId）。
func (h *OIDCHandler) Start(w http.ResponseWriter, r *http.Request) {
	h.withFlow(func(f *rp.Flow) http.HandlerFunc { return f.Start })(w, r)
}

// Callback Akasha 把人送回来的地址。
func (h *OIDCHandler) Callback(w http.ResponseWriter, r *http.Request) {
	h.withFlow(func(f *rp.Flow) http.HandlerFunc { return f.Callback })(w, r)
}

func (h *OIDCHandler) withFlow(pick func(*rp.Flow) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h.ensureFlow(r.Context()); err != nil {
			h.log.WarnContext(r.Context(), "Akasha 第三方登录不可用", "err", err)
			// flow 还没建起来，next 只能从 query 现取 —— 攻击者可控的原始输入，先过白名单
			next := r.URL.Query().Get("next")
			if !loginreturn.SafeNext(next) {
				next = ""
			}
			h.onError(w, r, rp.ReasonUpstream, next)
			return
		}
		h.mu.Lock()
		f := h.flow
		h.mu.Unlock()
		pick(f)(w, r)
	}
}

// onAuthenticated Akasha 那边验完了：确立账号、签本站 token、送回客户端。
func (h *OIDCHandler) onAuthenticated(w http.ResponseWriter, r *http.Request, res rp.Result) (string, error) {
	id := res.Identity
	// 邮箱是上游的说法，只用于展示，见 account.FederatedProfile
	profile := account.FederatedProfile{
		Subject: id.Subject, Display: displayNameOf(id),
		Email: id.Email, AvatarURL: id.Picture,
	}
	// ⚠️ 「按 (provider, subject) 找或建账号」这一段属 akasha 范围（案卷 §35），
	// 本次【不改其编排】—— 改的只是它底下的存储表（account → users+identities）
	// 与它之后的发会话（melete 自己签 → 模块的 SessionGuard）。
	//
	// ⚠️ clientIP 传空串：这个回调是浏览器从 Akasha 302 回来的，
	// 走的链路与普通 API 请求不同。⛔ 与其填一个可能不可信的值，
	// 不如明确交空 —— 模块收到空串会降级，而不是记录一个错的 IP。
	pair, err := h.auth.EstablishFederated(r.Context(), profile, loginreturn.DeviceOf(res.Next), "")
	if errors.Is(err, auth.ErrAccountUnavailable) {
		return loginreturn.FailureURL(h.cfg.WebOrigin, loginreturn.ReasonBanned, res.Next), nil
	}
	if err != nil {
		return "", fmt.Errorf("确立账号并发会话: %w", err)
	}
	return loginreturn.SuccessURL(h.cfg.WebOrigin, loginreturn.Tokens{
		Access: pair.AccessToken, Refresh: pair.RefreshToken, ExpiresIn: pair.ExpiresIn,
	}, res.Next), nil
}

// displayNameOf 展示名的取法：name → preferred_username；都没有返回空串。
// ⚠️ 不在这里兜底成「学习者」：登录时要拿它同步老账号，兜底值会把原来的名字覆盖掉。兜底只在建号时做。
func displayNameOf(id rp.Identity) string {
	if id.Name != "" {
		return id.Name
	}
	return id.PreferredUsername
}

// onError 登录失败：只带原因码回客户端。
func (h *OIDCHandler) onError(w http.ResponseWriter, r *http.Request, reason, next string) {
	http.Redirect(w, r, loginreturn.FailureURL(h.cfg.WebOrigin, loginReasonOf(reason), next), http.StatusFound)
}

// loginReasonOf rp 的原因码 → 给客户端的原因码。没见过的按「本站出错」。
func loginReasonOf(rpReason string) loginreturn.Reason {
	switch rpReason {
	case rp.ReasonCancelled:
		return loginreturn.ReasonCancelled
	case rp.ReasonState:
		return loginreturn.ReasonState
	case rp.ReasonUpstream:
		return loginreturn.ReasonUpstream
	default:
		return loginreturn.ReasonApplication
	}
}
