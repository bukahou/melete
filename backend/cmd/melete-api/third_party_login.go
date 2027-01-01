package main

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/bukahou/akasha/pkg/idp/federation"
	"github.com/go-chi/chi/v5"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/config"
	"github.com/bukahou/melete/backend/internal/httpapi"
	"github.com/bukahou/melete/backend/internal/identitykernel"
)

// 第三方登录的四个地址，相对接口前缀 apiBase。
// ⚠️ 两个回调在上游那边逐字登记过，改了要同时去上游改。
const (
	authPath         = "/auth"
	oidcPath         = authPath + "/oidc"
	loginStartPath   = oidcPath + "/start" // 固定的登录入口：网页与 iOS 只认这一个地址
	akashaCallback   = oidcPath + "/callback"
	upstreamStart    = authPath + identitykernel.StartPath
	upstreamCallback = authPath + identitykernel.CallbackPath
)

// upstreamFactory 由客户端编号与密钥给出上游（线上是 identitykernel.GoogleUpstream，测试换成假的）。
type upstreamFactory func(clientID, clientSecret string) federation.OIDCUpstream

// thirdPartyLogin 第三方登录的两条路：经 akasha，与直连上游。
//
// 固定入口按 MELETE_SOCIAL_LOGIN 走其中一条；两条路各自的地址一直都挂着 ——
// 切换那一刻正在途中的登录能走完，直连那条也能在切换之前先试。
type thirdPartyLogin struct {
	route  config.SocialLoginRoute
	akasha *httpapi.OIDCHandler
	// direct 直连上游；没配上游时为 nil
	direct    *identitykernel.SocialLogin
	webOrigin string
}

func newThirdPartyLogin(ctx context.Context, cfg *config.Config, db *sqlx.DB, authSvc *auth.Service,
	upstream upstreamFactory, log *slog.Logger) (*thirdPartyLogin, error) {
	direct, err := newDirectLogin(cfg, db, authSvc, upstream, log)
	if err != nil {
		return nil, err
	}
	log.Info("第三方登录", "route", string(cfg.SocialLogin), "direct_configured", direct != nil)
	return &thirdPartyLogin{
		route: cfg.SocialLogin,
		akasha: httpapi.NewOIDCHandler(ctx, httpapi.OIDCConfig{
			Issuer:       cfg.OIDCIssuer,
			ClientID:     cfg.OIDCClientID,
			ClientSecret: cfg.OIDCClientSecret,
			RedirectURL:  cfg.OIDCRedirectURL,
			CookieSecret: cfg.JWTSecret, // rp 会 HKDF 派生，不直接使用
			WebOrigin:    cfg.WebOrigin,
			MountPath:    apiBase + oidcPath,
		}, authSvc, log),
		direct:    direct,
		webOrigin: cfg.WebOrigin,
	}, nil
}

// newDirectLogin 装配直连上游的那条路；没配上游返回 nil。
//
// 公网地址写了就要写对，不管现在走哪条路；没写时，走 akasha 的照常启动，只是直连那条用不了。
func newDirectLogin(cfg *config.Config, db *sqlx.DB, authSvc *auth.Service,
	upstream upstreamFactory, log *slog.Logger) (*identitykernel.SocialLogin, error) {
	var publicURL string
	if cfg.APIPublicBase != "" {
		var err error
		if publicURL, err = identitykernel.PublicURLOf(cfg.APIPublicBase, apiBase); err != nil {
			return nil, err
		}
	}
	if !cfg.GoogleConfigured() {
		return nil, nil
	}
	if publicURL == "" {
		log.Warn("配了 Google 客户端却没有 MELETE_API_PUBLIC_BASE：直连上游的登录用不了")
		return nil, nil
	}
	return identitykernel.NewSocialLogin(identitykernel.SocialConfig{
		PublicURL: publicURL, Mount: apiBase + authPath, WebOrigin: cfg.WebOrigin, RootSecret: cfg.JWTSecret,
		Upstream: upstream(cfg.GoogleClientID, cfg.GoogleClientSecret),
	}, account.NewSocialStore(db), authSvc, log)
}

// register 挂上四个地址。走裸路由而非契约生成层：回应是 302 + Set-Cookie，生成层是为 JSON 设计的。
func (l *thirdPartyLogin) register(r chi.Router) {
	unavailable := identitykernel.UnavailableHandler(l.webOrigin)
	directStart, directEndpoints := unavailable, unavailable
	if l.direct != nil {
		directStart, directEndpoints = http.HandlerFunc(l.direct.Start), l.direct.Handler()
	}
	start := http.Handler(http.HandlerFunc(l.akasha.Start))
	if l.route == config.SocialLoginGoogle {
		start = directStart
	}
	r.Method(http.MethodGet, loginStartPath, start)
	r.Get(akashaCallback, l.akasha.Callback)
	r.Method(http.MethodGet, upstreamStart, directEndpoints)
	r.Method(http.MethodGet, upstreamCallback, directEndpoints)
}

// run 后台取上游的发现文档；没配上游时什么都不做。
func (l *thirdPartyLogin) run(ctx context.Context) {
	if l.direct != nil {
		l.direct.Run(ctx)
	}
}
