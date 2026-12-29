// Package identitykernel 把 akasha 的身份内核（pkg/idp）装配进 melete-api。
//
// 内核管规则：跳去上游、核对回调、第一次登录自动建号、刷新资料。它不给页面、不管会话、不签令牌 —— 这些由本包接到
// melete 自己的那一套上：账号存在哪（account.NewSocialStore）、登录成功之后怎么建会话（auth.Service）、
// 把浏览器送回哪里（loginreturn）、事件怎么落日志（events.go）。
package identitykernel

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/federation"
	"github.com/bukahou/akasha/pkg/idp/sociallogin"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/loginreturn"
	"github.com/bukahou/melete/backend/internal/session"
)

const (
	// upstreamName 上游在地址里、也在 upstream_identities.provider 列里的名字。
	// ⚠️ 改名等于让所有经它登录过的人变成新人，上游那边登记的回调地址也要跟着改。
	upstreamName = "google"

	// cookiePrefix 往返状态 cookie 名的前缀
	cookiePrefix = "melete_fed_"
	// cookieSecretPurpose 从根密钥派生往返 cookie 的密钥时用的用途标签：同一把根密钥、不同用途得到互不相关的密钥。
	// ⚠️ 改它等于换密钥：正在途中的登录全部作废
	cookieSecretPurpose = "melete/social-login"

	// warmUpLimit 启动时等上游发现文档的时限；取不到照常启动，后台接着取
	warmUpLimit = 3 * time.Second
)

// 两个端点的路径，相对认证端点的前缀（SocialConfig.Mount）。它们要能不登录就打开，
// 而免登录的名单按完整路径逐条列，所以在这里各给一个名字。
const (
	StartPath    = "/federation/" + upstreamName + "/start"
	CallbackPath = "/federation/" + upstreamName + "/callback"
)

// GoogleUpstream Google 上游。
func GoogleUpstream(clientID, clientSecret string) federation.OIDCUpstream {
	return federation.Google(clientID, clientSecret)
}

// PublicURLOf 从接口的公网地址（如 https://api.example.com/api/v1）取出协议与主机，当作内核的对外根地址。
//
// 路径必须就是接口的前缀 apiPrefix：给上游登记的回调地址由「对外根地址 + 前缀」拼出来，
// 前缀对不上时回调会落到一个不存在的地址上，而那要到第一个人登录才看得出来。
func PublicURLOf(publicBase, apiPrefix string) (string, error) {
	u, err := url.Parse(publicBase)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("接口的公网地址要写成 https://主机" + apiPrefix)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.TrimSuffix(u.EscapedPath(), "/") != apiPrefix {
		return "", fmt.Errorf("接口的公网地址里，主机后面必须正好是 %s", apiPrefix)
	}
	return u.Scheme + "://" + u.Host, nil
}

// SocialConfig 第三方登录要的配置。
type SocialConfig struct {
	// PublicURL 浏览器看到的接口根地址，不带路径（见 PublicURLOf）
	PublicURL string
	// Mount 认证端点的前缀，如 /api/v1/auth
	Mount string
	// WebOrigin 登录结束后把浏览器送回哪个网站
	WebOrigin string
	// RootSecret 根密钥，至少 32 字节；只用来派生往返 cookie 的那一把，不直接使用
	RootSecret string
	// Upstream 用哪个上游（GoogleUpstream）
	Upstream federation.OIDCUpstream
}

// SessionStarter 上游登录成功之后建会话、签令牌（auth.Service 满足）。
type SessionStarter interface {
	StartSession(ctx context.Context, accountID string, from auth.SignInFrom) (*auth.Pair, error)
}

// SocialLogin 装配好的第三方登录：固定入口用的出发处理器，与内核的两个端点。
type SocialLogin struct {
	kernel    *sociallogin.SocialLogin
	webOrigin string
	sessions  SessionStarter
	log       *slog.Logger
}

// NewSocialLogin 校验配置并装配，不访问网络。
func NewSocialLogin(cfg SocialConfig, accounts kernel.Store, sessions SessionStarter, log *slog.Logger) (*SocialLogin, error) {
	if sessions == nil || cfg.WebOrigin == "" || log == nil {
		return nil, errors.New("第三方登录缺少会话、网页地址或日志")
	}
	secret, err := deriveCookieSecret(cfg.RootSecret)
	if err != nil {
		return nil, fmt.Errorf("派生往返 cookie 的密钥: %w", err)
	}
	upstream := cfg.Upstream
	upstream.Name, upstream.CookiePrefix = upstreamName, cookiePrefix
	s := &SocialLogin{webOrigin: cfg.WebOrigin, sessions: sessions, log: log}
	s.kernel, err = sociallogin.NewSocialLogin(sociallogin.Config{
		PublicURL:   cfg.PublicURL,
		Mount:       cfg.Mount,
		Secret:      string(secret),
		Upstreams:   []federation.OIDCUpstream{upstream},
		Accounts:    accounts,
		Policy:      kernel.Policy{Username: usernameOf}, // 准入不给 = 谁都能建号
		SafeNext:    loginreturn.SafeNext,
		AfterSignIn: s.afterSignIn,
		Failed:      s.failed,
		Pages:       failurePages{s},
		Events:      EventLogger(log),
		Logger:      log,
	})
	if err != nil {
		return nil, fmt.Errorf("装配第三方登录: %w", err)
	}
	return s, nil
}

// deriveCookieSecret 从根密钥派生往返 cookie 的密钥（HKDF-SHA256）。根密钥太短时拒绝：派生不会让它变强。
func deriveCookieSecret(root string) ([]byte, error) {
	if len(root) < sociallogin.MinSecretBytes {
		return nil, fmt.Errorf("根密钥至少 %d 字节", sociallogin.MinSecretBytes)
	}
	return hkdf.Key(sha256.New, []byte(root), nil, cookieSecretPurpose, sociallogin.MinSecretBytes)
}

// Handler 内核的两个端点：<Mount> + StartPath 与 <Mount> + CallbackPath。
func (s *SocialLogin) Handler() http.Handler {
	mux := http.NewServeMux()
	s.kernel.Register(mux)
	return mux
}

// Start 固定的登录入口：转到内核的出发端点。
func (s *SocialLogin) Start(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, s.kernel.StartURL(upstreamName, r.URL.Query().Get("next")), http.StatusFound)
}

// Run 有时限地取一次上游的发现文档，之后在后台定期重取，直到 ctx 取消。取不到照常返回：
// 上游或出站网络出问题不该让服务起不来，这期间点登录会回到登录页并说明暂时不可用。
func (s *SocialLogin) Run(ctx context.Context) {
	warmUp, cancel := context.WithTimeout(ctx, warmUpLimit)
	defer cancel()
	if err := s.kernel.DiscoverUpstream(warmUp, upstreamName); err != nil {
		s.log.WarnContext(ctx, "第三方登录的上游暂时取不到，后台继续取", "provider", upstreamName, "err", err)
	}
	// 就绪情况只写日志，⛔ 不进健康检查：上游出问题不该让服务被重启、被摘掉流量
	for _, check := range s.kernel.Readiness() {
		s.log.InfoContext(ctx, "第三方登录就绪情况", "check", check.Name, "ready", check.Probe(ctx) == nil)
	}
	go s.kernel.Run(ctx)
}

// usernameOf 新账号的用户名：与经 akasha 登录那条路同一个规则（取显示名）。
//
// 名字是空的、又是因为这次没取全资料时先不建号：用户名只在建号时起一次，不能为了一次没取到就一直叫兜底的名字。
func usernameOf(_ context.Context, id kernel.UpstreamIdentity, taken func(string) (bool, error)) (string, error) {
	if id.Name == "" && id.ProfileIncomplete {
		return "", kernel.ErrProfileUnavailable
	}
	return account.GenerateFederatedUsername(id.Provider, id.Name, taken)
}

// afterSignIn 内核核对完、账号可用之后：建会话，把令牌交给客户端。
func (s *SocialLogin) afterSignIn(w http.ResponseWriter, r *http.Request, in federation.UpstreamSignIn) {
	// 不记来源地址：与经 akasha 登录那条路一致
	pair, err := s.sessions.StartSession(r.Context(), string(in.User.ID), auth.SignInFrom{
		Origin: session.Origin{AuthenticatedAt: in.At, Upstream: in.Upstream}, DeviceInfo: loginreturn.DeviceOf(in.Next),
		AsTicket: loginreturn.UsesTicket(in.Next),
	})
	if errors.Is(err, auth.ErrAccountUnavailable) {
		s.redirectFailure(w, r, loginreturn.ReasonBanned, in.Next)
		return
	}
	if err != nil {
		level := slog.LevelError
		if errors.Is(r.Context().Err(), context.Canceled) {
			level = slog.LevelInfo // 用户自己关掉了页面，不是故障
		}
		s.log.Log(r.Context(), level, "第三方登录建会话失败", "provider", in.Upstream, "err", err)
		s.redirectFailure(w, r, loginreturn.ReasonApplication, in.Next)
		return
	}
	http.Redirect(w, r, loginreturn.SuccessURL(s.webOrigin, loginreturn.Tokens{
		Access: pair.AccessToken, Refresh: pair.RefreshToken, ExpiresIn: pair.ExpiresIn,
	}, in.Next), http.StatusFound)
}

// failed 没成功：按原因码送回发起方。
func (s *SocialLogin) failed(w http.ResponseWriter, r *http.Request, f federation.UpstreamFailure) {
	s.redirectFailure(w, r, reasonOf(f.Reason), f.Next)
}

func (s *SocialLogin) redirectFailure(w http.ResponseWriter, r *http.Request, reason loginreturn.Reason, next string) {
	http.Redirect(w, r, loginreturn.FailureURL(s.webOrigin, reason, next), http.StatusFound)
}

// reasonOf 内核的原因码 → 给客户端的原因码。没见过的按「本站出错」。
func reasonOf(kernelReason string) loginreturn.Reason {
	switch kernelReason {
	case federation.ReasonCancelled:
		return loginreturn.ReasonCancelled
	case federation.ReasonState:
		return loginreturn.ReasonState
	case federation.ReasonUpstream, federation.ReasonUnavailable:
		return loginreturn.ReasonUpstream
	case federation.ReasonBanned:
		return loginreturn.ReasonBanned
	default:
		// ReasonInternal，以及 ReasonNotAdmitted —— 没有给准入规则，后者不会出现
		return loginreturn.ReasonApplication
	}
}

// failurePages 内核要自己显示错误页的两种情况，都改成送去登录页。
type failurePages struct{ s *SocialLogin }

// UnknownProvider 地址里的上游名不认识（旧链接、手改的地址）
func (p failurePages) UnknownProvider(w http.ResponseWriter, r *http.Request) {
	p.s.redirectFailure(w, r, loginreturn.ReasonState, "")
}

// ServerError 出发时本站出错
func (p failurePages) ServerError(w http.ResponseWriter, r *http.Request, _ string) {
	p.s.redirectFailure(w, r, loginreturn.ReasonApplication, "")
}

// UnavailableHandler 没配上游时挂在内核那两个地址上的处理器：按「暂时不可用」送回发起方，不让人看到 404。
func UnavailableHandler(webOrigin string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next := r.URL.Query().Get("next")
		if !loginreturn.SafeNext(next) {
			next = ""
		}
		http.Redirect(w, r, loginreturn.FailureURL(webOrigin, loginreturn.ReasonUpstream, next), http.StatusFound)
	})
}
