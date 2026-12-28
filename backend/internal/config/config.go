// Package config 集中管理运行时配置。
//
// 纪律：
// **凭证类一律无默认值 + required** —— 生产忘配就启动失败，
// 优于默默连上一个错误的库。非凭证项（端口、超时、连接数）才给默认值。
package config

import (
	"errors"
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// 凭证类：无默认值，required
	DatabaseDSN string `env:"MELETE_DB_DSN,required,notEmpty"`
	// access token 的签发/验签密钥（HS256）。仅本服务持有 ——
	// token 由本服务独家签发，web 与 iOS 都只是持有者，不参与签名。
	JWTSecret string `env:"MELETE_JWT_SECRET,required,notEmpty"`

	// 非凭证类：允许默认值
	// OIDC：验证 Akasha 签发的 id_token（issuer 与 audience 都要对上）
	OIDCIssuer   string `env:"MELETE_OIDC_ISSUER,required,notEmpty"`
	OIDCClientID string `env:"MELETE_OIDC_CLIENT_ID,required,notEmpty"`
	// 后端替所有客户端当 Akasha 的 client（见 httpapi/oidc.go）：secret 只在这里，web 不再持有
	OIDCClientSecret string `env:"MELETE_OIDC_CLIENT_SECRET,required,notEmpty"`
	// 本服务的公网回调地址，须与 Akasha 白名单逐字一致
	OIDCRedirectURL string `env:"MELETE_OIDC_REDIRECT_URL,required,notEmpty"`
	// web 前端的源：OIDC 登录完成后把浏览器送回这里
	WebOrigin string `env:"MELETE_WEB_ORIGIN,required,notEmpty"`

	// SocialLogin 固定的登录入口（/auth/oidc/start）走哪条路：经 akasha，或直连 Google。
	// 只认这两个值，写错就起不来 —— ⛔ 不静默走缺省的那条。
	SocialLogin SocialLoginRoute `env:"MELETE_SOCIAL_LOGIN" envDefault:"akasha"`
	// Google 客户端。两项一起配或一起不配；开关还没切过去时也可以先配好
	GoogleClientID     string `env:"MELETE_GOOGLE_CLIENT_ID"`
	GoogleClientSecret string `env:"MELETE_GOOGLE_CLIENT_SECRET"`
	// APIPublicBase 本接口的公网地址，含路径前缀（网页也读它）。给 Google 登记的回调地址由它推出
	APIPublicBase string `env:"MELETE_API_PUBLIC_BASE"`

	// Mailer 发信通道。⛔ 无默认值：未配置即启动失败（用户裁决 ③）。
	//
	// ⚠️ 「忘了配」与「故意用 log」必须区分得开 —— 静默降级会让生产
	// 在无人察觉下把验证码明文打进日志。
	Mailer string `env:"MELETE_MAILER"`

	// VerificationPepper 验证码摘要的 pepper。⛔ 凭证类，无默认值 + required。
	//
	// ⚠️ 它不在数据库里 —— 库被读走也无法离线爆破 6 位码。
	// ⛔ 换掉它会让所有在途验证码立刻失效（可接受：TTL 以分钟计）。
	// ⚠️ 模块要求【至少 16 字节】，不足会在启动时报 misconfigured 并退出。
	VerificationPepper string `env:"MELETE_VERIFICATION_PEPPER,required,notEmpty"`

	Addr string `env:"MELETE_ADDR" envDefault:":8080"`
	// 登录端点限流：每 IP 每窗口的最大尝试次数
	LoginRateMax    int           `env:"MELETE_LOGIN_RATE_MAX" envDefault:"10"`
	LoginRateWindow time.Duration `env:"MELETE_LOGIN_RATE_WINDOW" envDefault:"1m"`
	MaxOpenConns    int           `env:"MELETE_DB_MAX_CONNS" envDefault:"20"`
	LogLevel        string        `env:"MELETE_LOG_LEVEL" envDefault:"info"`

	// PasswordLogin 本地密码账号（密码登录 / 注册 / 改密码 / 找回）开不开（P9 #39，2026-10-21 用户裁定）。
	//
	// ⭐ 网页上的开关（MELETE_WEB_PASSWORD_LOGIN）只管那一页；API 有自己的公网入口（iOS 直连），
	//   「这个环境能不能用密码登录」只能由 API 自己决定。两个都开，网页上才登得进去。
	// ⛔ 缺省关闭（fail-closed）：只认 "on"，其它任何值都当关 —— 与网页那个开关同一口径。
	//   哪些环境打开记在部署配置里。关着时这一族端点一律 404（见 httpapi.PasswordRoutes）。
	PasswordLogin string `env:"MELETE_API_PASSWORD_LOGIN"`
}

// PasswordLoginEnabled 见 Config.PasswordLogin：只有精确的 "on" 才算开。
func (c *Config) PasswordLoginEnabled() bool { return c.PasswordLogin == "on" }

// SocialLoginRoute 见 Config.SocialLogin。
type SocialLoginRoute string

const (
	SocialLoginAkasha SocialLoginRoute = "akasha"
	SocialLoginGoogle SocialLoginRoute = "google"
)

// GoogleConfigured Google 客户端配了没有（Load 保证两项不会只有一项）。
func (c *Config) GoogleConfigured() bool { return c.GoogleClientID != "" }

func Load() (*Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("读取配置失败（凭证类无默认值是有意为之）: %w", err)
	}
	if err := cfg.checkSocialLogin(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// checkSocialLogin 第三方登录的几项要么不配、要么配齐。报错只点名是哪个键，⛔ 不带值。
func (c *Config) checkSocialLogin() error {
	if c.SocialLogin != SocialLoginAkasha && c.SocialLogin != SocialLoginGoogle {
		return fmt.Errorf("MELETE_SOCIAL_LOGIN 只能是 %s 或 %s", SocialLoginAkasha, SocialLoginGoogle)
	}
	switch {
	case c.GoogleClientID != "" && c.GoogleClientSecret == "":
		return errors.New("配了 MELETE_GOOGLE_CLIENT_ID 却没有 MELETE_GOOGLE_CLIENT_SECRET")
	case c.GoogleClientID == "" && c.GoogleClientSecret != "":
		return errors.New("配了 MELETE_GOOGLE_CLIENT_SECRET 却没有 MELETE_GOOGLE_CLIENT_ID")
	}
	if c.SocialLogin == SocialLoginGoogle {
		if !c.GoogleConfigured() {
			return errors.New("MELETE_SOCIAL_LOGIN 是 google，却没有配 MELETE_GOOGLE_CLIENT_ID 与 MELETE_GOOGLE_CLIENT_SECRET")
		}
		if c.APIPublicBase == "" {
			return errors.New("MELETE_SOCIAL_LOGIN 是 google，却没有配 MELETE_API_PUBLIC_BASE")
		}
	}
	return nil
}
