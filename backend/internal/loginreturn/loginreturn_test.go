package loginreturn

import "testing"

const web = "https://web.example.test"

func TestSafeNext(t *testing.T) {
	for next, want := range map[string]bool{
		"/":                                   true,
		"/banks/x?tab=1":                      true,
		"melete://auth/callback":              true,
		"melete://auth/callback?then=/me":     true,
		"":                                    false,
		"https://evil.example.test/":          false,
		"//evil.example.test":                 false,
		`/\evil.example.test`:                 false,
		"/\t/evil.example.test":               false,
		"melete://auth/callback.evil":         false,
		"melete://auth/callback/../elsewhere": false,
		"melete://other":                      false,
		"MELETE://auth/callback":              false,
		"javascript:alert(1)":                 false,
	} {
		if got := SafeNext(next); got != want {
			t.Errorf("SafeNext(%q) = %v，期望 %v", next, got, want)
		}
	}
}

// 网页只拿到一张票据；App 拿到整对令牌，放在 fragment 里。
func TestSuccessURL(t *testing.T) {
	tokens := Tokens{Access: "acc", Refresh: "ref/+", ExpiresIn: 900}
	for next, want := range map[string]string{
		"":               web + "/auth/callback?ticket=ref%2F%2B",
		"/banks/x?tab=1": web + "/auth/callback?next=%2Fbanks%2Fx%3Ftab%3D1&ticket=ref%2F%2B",
		// 网页收票据的那一页自己：自带的查询串留着，⛔ 自带的 ticket 与 oidc_error 不算数
		"/auth/callback?attempt=k%2B1":                        web + "/auth/callback?attempt=k%2B1&ticket=ref%2F%2B",
		"/auth/callback":                                      web + "/auth/callback?ticket=ref%2F%2B",
		"/auth/callback?attempt=k&ticket=other&oidc_error=no": web + "/auth/callback?attempt=k&ticket=ref%2F%2B",
		"/auth/callback?bad=%zz":                              web + "/auth/callback?ticket=ref%2F%2B",
		"/auth/callback-other":                                web + "/auth/callback?next=%2Fauth%2Fcallback-other&ticket=ref%2F%2B",
		"melete://auth/callback":                              "melete://auth/callback#access_token=acc&expires_in=900&refresh_token=ref%2F%2B",
		"melete://auth/callback?then=/a":                      "melete://auth/callback?then=/a#access_token=acc&expires_in=900&refresh_token=ref%2F%2B",
	} {
		for _, origin := range []string{web, web + "/"} {
			if got := SuccessURL(origin, tokens, next); got != want {
				t.Errorf("next=%q：%s，期望 %s", next, got, want)
			}
		}
	}
}

func TestFailureURL(t *testing.T) {
	for next, want := range map[string]string{
		"":                                      web + "/auth/login?oidc_error=banned",
		"/banks/x":                              web + "/auth/login?oidc_error=banned",
		"/auth/callback?attempt=k&ticket=other": web + "/auth/callback?attempt=k&oidc_error=banned",
		"melete://auth/callback":                "melete://auth/callback?oidc_error=banned",
		"melete://auth/callback?then=/a":        "melete://auth/callback?oidc_error=banned",
	} {
		if got := FailureURL(web, ReasonBanned, next); got != want {
			t.Errorf("next=%q：%s，期望 %s", next, got, want)
		}
	}
}
