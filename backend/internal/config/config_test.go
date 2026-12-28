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
