package config

import (
	"strings"
	"testing"
)

// setRequired 必填项给占位值；第三方登录的几项清空，不受运行环境里已有的值影响。
func setRequired(t *testing.T) {
	t.Helper()
	for name, value := range map[string]string{
		"MELETE_DB_DSN": "user:password@tcp(127.0.0.1:3306)/db", "MELETE_JWT_SECRET": "placeholder", "MELETE_VERIFICATION_PEPPER": "placeholder",
		"MELETE_OIDC_ISSUER": "https://idp.example.test", "MELETE_OIDC_CLIENT_ID": "id", "MELETE_OIDC_CLIENT_SECRET": "placeholder",
		"MELETE_OIDC_REDIRECT_URL": "https://api.example.test/api/v1/auth/oidc/callback", "MELETE_WEB_ORIGIN": "https://web.example.test",
		"MELETE_SOCIAL_LOGIN": "", "MELETE_GOOGLE_CLIENT_ID": "", "MELETE_GOOGLE_CLIENT_SECRET": "", "MELETE_API_PUBLIC_BASE": "",
		"MELETE_SMTP_HOST": "", "MELETE_SMTP_PORT": "", "MELETE_SMTP_USERNAME": "", "MELETE_SMTP_PASSWORD": "", "MELETE_SMTP_FROM": "",
		"MELETE_MAIL_HOURLY_LIMIT": "", "MELETE_REGISTRATION": "", "MELETE_LIMIT_REGISTRATION": "", "MELETE_LIMIT_RECOVERY": "",
	} {
		t.Setenv(name, value)
	}
}

// 什么都不配 = 走原来那条路，照常起得来 —— 新的几项一个都不是必填。
func TestLoadSocialLoginDefaultsToAkasha(t *testing.T) {
	setRequired(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SocialLogin != SocialLoginAkasha || cfg.GoogleConfigured() {
		t.Errorf("缺省走 %q，Google 配好了 = %v；期望 akasha、没配", cfg.SocialLogin, cfg.GoogleConfigured())
	}
}

func TestLoadSocialLogin(t *testing.T) {
	const base = "https://api.example.test/api/v1"
	for name, tc := range map[string]struct {
		route, id, secret, base string
		wantErr                 string // 空 = 起得来；否则报错里要点名哪个键
	}{
		"切到 google，配齐":         {"google", "id", "s3cret-value", base, ""},
		"先配好 Google，还没切":       {"akasha", "id", "s3cret-value", base, ""},
		"还没切，公网地址没有也起得来":       {"akasha", "id", "s3cret-value", "", ""},
		"没配 Google，公网地址没有也起得来": {"", "", "", "", ""},
		"开关写错":                 {"Google", "id", "s3cret-value", base, "MELETE_SOCIAL_LOGIN"},
		"开关写成别的上游":             {"github", "", "", base, "MELETE_SOCIAL_LOGIN"},
		"只配了编号":                {"", "id", "", base, "MELETE_GOOGLE_CLIENT_SECRET"},
		"只配了密钥":                {"", "", "s3cret-value", base, "MELETE_GOOGLE_CLIENT_ID"},
		"切到 google 却没配客户端":     {"google", "", "", base, "MELETE_GOOGLE_CLIENT_ID"},
		"切到 google 却没有公网地址":    {"google", "id", "s3cret-value", "", "MELETE_API_PUBLIC_BASE"},
	} {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("MELETE_SOCIAL_LOGIN", tc.route)
			t.Setenv("MELETE_GOOGLE_CLIENT_ID", tc.id)
			t.Setenv("MELETE_GOOGLE_CLIENT_SECRET", tc.secret)
			t.Setenv("MELETE_API_PUBLIC_BASE", tc.base)
			_, err := Load()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("应当起得来：%v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("得到 %v，期望点名 %s 的错误", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), "s3cret-value") {
				t.Error("报错里带着密钥")
			}
		})
	}
}

// 频率的额度：不配用缺省；写错的起不来，⛔ 不静默当成不限。
func TestLoadLoginLimits(t *testing.T) {
	setRequired(t)
	t.Setenv("MELETE_LIMIT_PASSWORD_LOGIN", "")
	t.Setenv("MELETE_LIMIT_SOCIAL_START", "120/90")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LimitPasswordLogin.String() != "30/30" || cfg.LimitSocialStart.String() != "120/90" {
		t.Errorf("密码登录 %v，第三方出发 %v", cfg.LimitPasswordLogin, cfg.LimitSocialStart)
	}
	for _, bad := range []string{"off", "0/0", "30", "-1/5"} {
		t.Setenv("MELETE_LIMIT_PASSWORD_LOGIN", bad)
		if _, err := Load(); err == nil {
			t.Errorf("%q 也起来了", bad)
		}
	}
}

// 发信五项：都不配起得来；配齐起得来；只配一半、端口或地址不对的起不来，说得出是哪个键，⛔ 不带值。
func TestLoadMail(t *testing.T) {
	full := map[string]string{
		"MELETE_SMTP_HOST": "smtp.example.test", "MELETE_SMTP_PORT": "587", "MELETE_SMTP_USERNAME": "u", "MELETE_SMTP_PASSWORD": "s3cret-value", "MELETE_SMTP_FROM": "noreply@example.test",
	}
	load := func(t *testing.T, change map[string]string) (*Config, error) {
		setRequired(t)
		for key, value := range full {
			t.Setenv(key, value)
		}
		for key, value := range change {
			t.Setenv(key, value)
		}
		return Load()
	}
	t.Run("都不配", func(t *testing.T) {
		setRequired(t)
		if cfg, err := Load(); err != nil || cfg.MailConfigured() || cfg.MailHourlyLimit != 60 {
			t.Errorf("%+v %v", cfg, err)
		}
	})
	t.Run("配齐", func(t *testing.T) {
		if cfg, err := load(t, map[string]string{"MELETE_MAIL_HOURLY_LIMIT": "5", "MELETE_WEB_ORIGIN": "https://web.example.test/"}); err != nil || !cfg.MailConfigured() || cfg.MailHourlyLimit != 5 || cfg.WebOrigin != "https://web.example.test" {
			t.Errorf("%+v %v", cfg, err)
		}
	})
	rejected := func(name, key string, change map[string]string) {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, change)
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("得到 %v，期望点名 %s", err, key)
			}
			if strings.Contains(err.Error(), "s3cret-value") {
				t.Error("报错里带着口令")
			}
		})
	}
	for key := range full {
		rejected("缺 "+key, key, map[string]string{key: ""})
	}
	rejected("端口太大", "MELETE_SMTP_PORT", map[string]string{"MELETE_SMTP_PORT": "70000"})
	rejected("端口是负的", "MELETE_SMTP_PORT", map[string]string{"MELETE_SMTP_PORT": "-1"})
	rejected("地址带名字", "MELETE_SMTP_FROM", map[string]string{"MELETE_SMTP_FROM": "Melete <noreply@example.test>"})
	rejected("上限是 0", "MELETE_MAIL_HOURLY_LIMIT", map[string]string{"MELETE_MAIL_HOURLY_LIMIT": "0"})
	rejected("上限是负的", "MELETE_MAIL_HOURLY_LIMIT", map[string]string{"MELETE_MAIL_HOURLY_LIMIT": "-1"})
}

// 谁能注册：缺省只有管理员能建号；写错的起不来。
func TestLoadRegistration(t *testing.T) {
	setRequired(t)
	for value, want := range map[string]RegistrationMode{"": RegistrationAdminOnly, "open": RegistrationOpen, "admin_only": RegistrationAdminOnly, "closed": RegistrationClosed} {
		t.Setenv("MELETE_REGISTRATION", value)
		if cfg, err := Load(); err != nil || cfg.Registration != want {
			t.Errorf("%q → %+v %v", value, cfg, err)
		}
	}
	for _, bad := range []string{"Open", "on", "all", "opne"} {
		t.Setenv("MELETE_REGISTRATION", bad)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "MELETE_REGISTRATION") {
			t.Errorf("%q：%v", bad, err)
		}
	}
}
