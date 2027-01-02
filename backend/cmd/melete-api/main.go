// melete-api 是 Melete 的后端服务。
//
// 依赖组装全部发生在这里（构造函数注入），各层之间只通过接口耦合。
package main

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/access"
	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/accountadmin"
	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/clientsource"
	"github.com/bukahou/melete/backend/internal/config"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/currency"
	"github.com/bukahou/melete/backend/internal/glossary"
	"github.com/bukahou/melete/backend/internal/health"
	"github.com/bukahou/melete/backend/internal/httpapi"
	"github.com/bukahou/melete/backend/internal/httpauth"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/identitykernel"
	"github.com/bukahou/melete/backend/internal/lesson"
	"github.com/bukahou/melete/backend/internal/mailer"
	"github.com/bukahou/melete/backend/internal/maillog"
	"github.com/bukahou/melete/backend/internal/platform/database"
	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/session"
	"github.com/bukahou/melete/backend/internal/study"
)

func main() {
	if err := run(); err != nil {
		slog.Error("启动失败", "err", err)
		os.Exit(1)
	}
}

func parseLevel(s string) slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(s)); err != nil {
		return slog.LevelInfo
	}
	return l
}

// apiBase 与 OpenAPI 契约的 servers.url 一致，两处若不同步则路由与文档对不上。
const apiBase = "/api/v1"

// healthzDBTimeout /healthz ping 数据库最多等多久。部署配置里 readiness 探针的 timeoutSeconds 要比它长。
const healthzDBTimeout = 2 * time.Second

const (
	// maxBodyBytes 请求体最大多少字节：契约里没有一个接口要交这么多
	maxBodyBytes = 64 << 10
	// schemaCheckTimeout 启动时核对内核的表最多等多久
	schemaCheckTimeout = 10 * time.Second
	// deliverySettleTimeout 停止接请求之后，等在途的信发完最多多久。与 serve 等在途请求的时间加起来，
	// 要短于部署配置里的 terminationGracePeriodSeconds
	deliverySettleTimeout = 10 * time.Second
)

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLevel(cfg.LogLevel)}))
	slog.SetDefault(log)

	db, err := database.OpenMySQL(cfg.DatabaseDSN, cfg.MaxOpenConns)
	if err != nil {
		return err
	}
	defer db.Close()

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	app, err := newApp(ctx, cfg, db, externals{google: identitykernel.GoogleUpstream, breach: identitykernel.PwnedPasswords()}, log)
	if err != nil {
		return err
	}
	app.runBackground(ctx, log)
	err = serve(cfg.Addr, app.handler, log)
	app.settle(log)
	return err
}

// externals 要访问的外部服务。线上是真的，测试换成假的。
type externals struct {
	google upstreamFactory
	// breach 泄露口令检查
	breach localaccount.BreachChecker
	// mailRoots 连发信服务器时认哪些证书；nil = 系统自带的
	mailRoots *x509.CertPool
}

// app 装配好的服务：全部路由，与要在后台跑的两样。
type app struct {
	handler http.Handler
	login   *thirdPartyLogin
	local   *identitykernel.LocalAccounts
	cleanup []cleanupTask
}

// runBackground 取上游的发现文档；每小时清一轮过期的数据。都到 ctx 取消为止。
func (a *app) runBackground(ctx context.Context, log *slog.Logger) {
	a.login.run(ctx)
	go cleanRegularly(ctx, a.cleanup, log)
}

// settle 停止接请求之后等在途的信发完：不等的话就丢了，内核不重发。
func (a *app) settle(log *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), deliverySettleTimeout)
	defer cancel()
	if err := a.local.WaitDeliveries(ctx); err != nil {
		log.Warn("还有信没发完就退出了", "err", err)
	}
}

// newApp 依赖组装与路由。不监听端口、不起后台任务 —— 测试用同一份装配走完整的请求。
func newApp(ctx context.Context, cfg *config.Config, db *sqlx.DB, ext externals, log *slog.Logger) (*app, error) {
	// 依赖组装：repository → service → handler，方向单向
	questionRepo := question.NewMySQLRepository(db)
	bankSvc := bank.NewService(bank.NewMySQLRepository(db))
	questionSvc := question.NewService(questionRepo)
	studySvc := study.NewService(db, questionRepo)

	// 邮箱 + 密码由身份内核核对；会话是自己的，两种登录同一套。内核踢会话时经 sessions
	schemaCtx, cancel := context.WithTimeout(ctx, schemaCheckTimeout)
	defer cancel()
	if err := identitykernel.CheckLocalSchema(schemaCtx, db.DB); err != nil {
		return nil, err
	}
	sessions, err := session.NewStore(db, cfg.JWTSecret)
	if err != nil {
		return nil, err
	}
	localStore, accountRepo, mails := account.NewLocalStore(db), account.NewMySQLRepository(db), maillog.NewStore(db)
	local, err := identitykernel.NewLocalAccounts(identitykernel.LocalConfig{
		Store: localStore, DB: db.DB, Revoker: sessions,
		CodeKey: []byte(cfg.VerificationPepper), RootSecret: cfg.JWTSecret, Breach: ext.breach,
		Registration: registrationModes[cfg.Registration], Mail: newMailSender(cfg, ext.mailRoots, mails, log),
		MailHourlyLimit: cfg.MailHourlyLimit, SiteURL: cfg.WebOrigin, Log: log,
	})
	if err != nil {
		return nil, err
	}
	authSvc, err := auth.NewService(auth.Config{
		Accounts: accountRepo, Sessions: sessions,
		Passwords: local.SignIn, Evictor: local.Admin, Epochs: local.Epochs, Revocations: local.Revocations,
		Events: identitykernel.EventLogger(log), JWTSecret: cfg.JWTSecret,
	})
	if err != nil {
		return nil, err
	}

	credentialsSvc, err := credentials.NewService(credentials.Config{
		Kernel: local.Accounts, Local: localStore, Accounts: accountRepo, SignIns: authSvc, MailAvailable: cfg.MailConfigured(),
	})
	if err != nil {
		return nil, err
	}

	accessSvc := access.NewService(db)
	adminSvc, err := accountadmin.NewService(accountadmin.Config{
		Kernel: local.Admin, Users: accessSvc, Self: credentialsSvc, Sessions: sessions,
		Counters: accountadmin.NewCounterStore(db), LoginCounters: local.LoginCounters, Rules: local.ThrottleRules(),
		Mail: mails, MailConfigured: cfg.MailConfigured(), SiteURL: cfg.WebOrigin, Log: log,
	})
	if err != nil {
		return nil, err
	}

	server := httpapi.NewServer(bankSvc, questionSvc, studySvc, glossary.NewService(db), currency.NewService(db), lesson.NewService(db), accessSvc, authSvc, credentialsSvc, adminSvc, log)

	r := chi.NewRouter()
	// ⚠️ 刻意【不用】middleware.RealIP：它信任谁都能写的 X-Forwarded-For。来源地址只认 clientsource 那一个头。
	r.Use(middleware.RequestID, middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	// 没有 CORS：浏览器不用 XHR 直连本服务 —— web 经服务端 BFF 调用，iOS 是原生请求，
	// OIDC 两个端点是整页导航（302），都不受同源策略约束。

	// K8s 的两个探针（#46）：/livez 管要不要重启（⛔ 不碰数据库），/healthz 管接不接流量（ping 数据库）。
	// ⚠️ 部署配置里 readiness 的 timeoutSeconds 要大于 healthzDBTimeout，理由见 health 包。
	r.Method(http.MethodGet, "/livez", health.LivenessHandler())
	r.Method(http.MethodGet, "/healthz", health.ReadinessHandler(db, healthzDBTimeout))

	// 契约生成的路由挂在 /api/v1 下，与 OpenAPI 的 servers 一致。业务端点要访问令牌（internal/httpauth）。
	//
	// ⛔ 免认证端点【逐条列出完整路径】，⛔ 不能用前缀：前缀意味着以后每个加在 /auth/ 下的端点都默认公开。
	// 忘记登记的新端点会【要求认证】，而不是【放弃认证】。
	publicPaths := []string{
		apiBase + "/auth/refresh", // 刷新：拿 refresh 换，不看 access
		apiBase + "/auth/logout",  // 登出：同上
		// ── 第三方登录：浏览器导航，手写挂载（third_party_login.go）──
		apiBase + loginStartPath,
		apiBase + akashaCallback,
		apiBase + upstreamStart,
		apiBase + upstreamCallback,
	}
	for _, p := range httpapi.PublicPasswordRoutes() { // 密码登录、注册、找回：这时还没有 token
		publicPaths = append(publicPaths, apiBase+p)
	}

	// 邮箱 + 密码账号：开关没打开时，这一族端点一律 404（清单见 httpapi.PasswordRoutes 与 AccountAdminRoutes）。
	// 启动时打一行，开没开看日志就知道。
	var passwordPaths []string
	for _, p := range httpapi.PasswordRoutes() {
		passwordPaths = append(passwordPaths, apiBase+p)
	}
	log.Info("邮箱 + 密码账号", "enabled", cfg.PasswordLoginEnabled(), "registration", string(cfg.Registration), "mail", cfg.MailConfigured())

	login, err := newThirdPartyLogin(ctx, cfg, db, authSvc, ext.google, log)
	if err != nil {
		return nil, err
	}

	r.Route(apiBase, func(v1 chi.Router) {
		// 次序：先限量（请求体、按来源限频率）→ 再认证 → 再做事
		v1.Use(httpauth.LimitBody(maxBodyBytes))
		v1.Use(httpauth.NoStore(apiBase+"/auth/", apiBase+"/admin/"))
		v1.Use(clientsource.Middleware)
		// 语言协商：客户端用 Accept-Language 表达，服务端在白名单里挑。排在限频率之前：被限时的说明也按语言给。
		// ⚠️ 白名单是【有译文的语言】，不是「界面支持的语言」—— 界面文案在前端，
		// 与题库译文是两件事，⛔ 别把两个清单混成一个。
		v1.Use(httplocale.NegotiateLocale("zh", "ja", "en"))
		// 没打开的功能 ⇒ 404。⚠️ 必须排在限频率与认证之前（理由见 HidePaths）
		if !cfg.PasswordLoginEnabled() {
			v1.Use(httpauth.HidePaths(passwordPaths...), httpauth.HideRoutes(apiBase, httpapi.AccountAdminRoutes()...))
		}
		v1.Use(httpapi.LimitLogins(httpapi.LoginQuotas{
			Password: cfg.LimitPasswordLogin, Registration: cfg.LimitRegistration, Recovery: cfg.LimitRecovery, SocialStart: cfg.LimitSocialStart,
		}, apiBase, []string{loginStartPath, upstreamStart}, cfg.WebOrigin))
		// 业务端点要求 access token；认证端点豁免（那时还没有 token）
		v1.Use(httpauth.RequireUserExcept(authSvc, publicPaths...))
		login.register(v1)
		api.HandlerFromMux(httpapi.NewHandler(server), v1)
	})
	return &app{handler: r, login: login, local: local, cleanup: []cleanupTask{
		{"身份内核的计数、验证码与流程", func(ctx context.Context) error { _, err := local.PurgeExpired(ctx); return err }},
		{"过期很久的会话", func(ctx context.Context) error { _, err := sessions.PurgeExpired(ctx); return err }},
		{"寄信的记录", func(ctx context.Context) error { _, err := mails.PurgeExpired(ctx); return err }},
	}}, nil
}

// registrationModes 配置里的写法 → 身份内核的。
var registrationModes = map[config.RegistrationMode]localaccount.RegistrationMode{
	config.RegistrationOpen: localaccount.RegistrationOpen, config.RegistrationAdminOnly: localaccount.RegistrationAdminOnly,
	config.RegistrationClosed: localaccount.RegistrationClosed,
}

// newMailSender 发信；没配时是 nil，注册、找回、改密码、验证邮箱回「现在发不出邮件」。
func newMailSender(cfg *config.Config, roots *x509.CertPool, deliveries mailer.DeliveryLog, log *slog.Logger) localaccount.MessageSender {
	if !cfg.MailConfigured() {
		return nil // ⛔ 不能返回一个空的 *LetterSender：装进接口就不是 nil 了，内核会以为配了
	}
	return mailer.NewLetterSender(mailer.SMTPConfig{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.SMTPFrom, Roots: roots,
	}, cfg.WebOrigin, deliveries, log)
}

// serve 监听端口，直到收到退出信号、在途请求收尾为止。
func serve(addr string, handler http.Handler, log *slog.Logger) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// 优雅关闭：收到信号后停止接受新连接，给在途请求 15 秒收尾
	idle := make(chan struct{})
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		log.Info("收到关闭信号，正在优雅退出")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Error("优雅关闭超时", "err", err)
		}
		close(idle)
	}()

	log.Info("melete-api 启动", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-idle
	return nil
}
