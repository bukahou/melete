package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/userid"
)

// 验证邮箱走完，两种语言（以前建的、邮箱还没验证过的账号）：登录久了要先确认是本人；验证好之后其他设备退出，这台换新的令牌，
// 从此用它登录、不能再换。
func TestEmailVerificationIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	for lang, subject := range map[string]string{"zh": "验证邮箱", "ja": "メールアドレスの確認"} {
		a := e.unverifiedAccount("owner-" + lang)
		me, next := a.devices[0], e.address("next-"+lang)
		me.lang = lang

		e.signedInAt(a.id, 11*time.Minute)
		if got := e.refused(http.StatusForbidden, "reauth_required", me, "/auth/email/code", body{"newEmail": next}); got.ReauthMethod != "password" {
			t.Errorf("要说得出怎么确认：%s", got.raw)
		}
		if got := e.overview(me); got.RecentAuthFor != 0 || got.EmailVerified || got.CanChangePassword || !got.CanChangeEmail {
			t.Errorf("登录久了、邮箱没验证过：%s", got.raw)
		}
		confirmed := e.mustPost(http.StatusOK, me, "/auth/reauth", body{"password": goodPassword})
		if confirmed.RecentAuthFor < 595 || confirmed.RecentAuthFor > 600 {
			t.Errorf("多久之内不用再确认：%d", confirmed.RecentAuthFor)
		}
		e.mustNotRenew("确认本人之后，换下的那张", a.refresh[0])
		me.access = e.verified(confirmed.in()).access

		e.refused(http.StatusBadRequest, "invalid_email", me, "/auth/email/code", body{"newEmail": "nope"})
		e.mustPost(http.StatusNoContent, me, "/auth/email/code", body{"newEmail": next})
		code := codeIn(t, e.nextLetter(next, subject))
		e.refused(http.StatusBadRequest, "invalid_code", me, "/auth/email/confirm", body{"code": wrongCode(code)})
		var before time.Time
		if err := e.db.Get(&before, "SELECT MAX(authenticated_at) FROM user_sessions WHERE user_id = ?", userid.UserID(a.id)); err != nil {
			t.Fatal(err)
		}
		done := e.mustPost(http.StatusOK, me, "/auth/email/confirm", body{"code": code})
		if done.Email != next || done.Session == nil {
			t.Fatalf("%s", done.raw)
		}
		in := e.verified(done.in())
		if e.works(me.access) || e.works(a.devices[1].access) || e.liveSessions(a.id) != 1 {
			t.Errorf("其他设备要退出、这台的旧令牌不能再用（还有 %d 条会话）", e.liveSessions(a.id))
		}
		for _, stale := range []string{confirmed.Session.RefreshToken, a.refresh[1]} {
			e.mustNotRenew("别的标签页、别的设备拿旧令牌来", stale)
		}
		if !e.works(in.access) {
			t.Error("旧令牌一来，这台也被踢掉了")
		}
		e.mustRenew("这台", in.refresh)
		if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND revoked_at IS NULL AND authenticated_at = ?", userid.UserID(a.id), before); n != 1 {
			t.Error("这一步没有再核对密码，认证时刻不该动")
		}
		if got := e.passwordLogin(me.source, a.email, goodPassword, ""); got.status != http.StatusUnauthorized {
			t.Errorf("没验证过的那个地址能登录：%d", got.status)
		}
		e.mustLogIn(me.source, next, goodPassword, "")
		e.refused(http.StatusConflict, "email_unchangeable", visitor{source: me.source, access: in.access}, "/auth/email/confirm", body{"code": code})
	}
	e.mail.NoMore(100 * time.Millisecond)
}

// 验证好了、但回答没收到：手里的令牌都作废了，再交、续期、读账号都是 401，重新登录之后看得到已经验证好。这台不会连累谁。
func TestEmailVerificationAnswerLostIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	a := e.unverifiedAccount("owner")
	me := a.devices[0]
	e.mustPost(http.StatusNoContent, me, "/auth/email/code", body{"newEmail": a.email})
	code := codeIn(t, e.nextLetter(a.email, "验证邮箱"))
	e.mustPost(http.StatusOK, me, "/auth/email/confirm", body{"code": code}) // 当作没收到
	if got := e.post(me, "/auth/email/confirm", body{"code": code}); got.status != http.StatusUnauthorized {
		t.Errorf("再交一次：%d %s", got.status, got.raw)
	}
	e.mustNotRenew("手里的续期令牌", a.refresh[0])
	if status, _ := e.call(http.MethodGet, "/auth/account", me.access, nil); status != http.StatusUnauthorized {
		t.Errorf("读账号：%d", status)
	}
	in := e.mustLogIn(me.source, a.email, goodPassword, "")
	if got := e.overview(visitor{access: in.AccessToken}); got.Email != a.email || !got.EmailVerified || got.CanChangeEmail {
		t.Errorf("重新登录之后：%s", got.raw)
	}
}

// 填的地址是别人的：第一步照样寄，交了码才说被占。没验证过的邮箱不占位子。
func TestEmailVerificationOfOccupiedAddressIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	mine, other, squatter := e.unverifiedAccount("mine"), e.localAccount("other", 0), e.unverifiedAccount("squatter")
	me := mine.devices[0]
	e.mustPost(http.StatusNoContent, me, "/auth/email/code", body{"newEmail": other.email})
	e.refused(http.StatusConflict, "email_taken", me, "/auth/email/confirm", body{"code": codeIn(t, e.nextLetter(other.email, "验证邮箱"))})
	if got := e.overview(me); got.Email != mine.email || got.EmailVerified {
		t.Errorf("没做成的动了邮箱：%s", got.raw)
	}
	e.mustPost(http.StatusNoContent, me, "/auth/email/code", body{"newEmail": squatter.email})
	if done := e.mustPost(http.StatusOK, me, "/auth/email/confirm", body{"code": codeIn(t, e.nextLetter(squatter.email, "验证邮箱"))}); done.Email != squatter.email {
		t.Errorf("%s", done.raw)
	}
	// 占着位子的那个人自己去验证：已经是别人的了
	theirs := squatter.devices[0]
	e.later(2 * time.Minute) // 同一个地址隔一分钟才再寄
	e.mustPost(http.StatusNoContent, theirs, "/auth/email/code", body{"newEmail": squatter.email})
	e.refused(http.StatusConflict, "email_taken", theirs, "/auth/email/confirm", body{"code": codeIn(t, e.nextLetter(squatter.email, "验证邮箱"))})
}

// 验证邮箱时别的设备都在续期，反复几轮：只剩这一台，别的都不能用。
func TestEmailVerificationWhileRenewingIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	a := e.localAccount("owner", 0)
	email := a.email
	for round := range 8 {
		in := e.mustLogIn(e.source(0), email, goodPassword, "")
		me := visitor{source: e.source(0), lang: "zh", access: in.AccessToken}
		var wg sync.WaitGroup
		var mu sync.Mutex
		var others, refreshes []string
		for i := range 3 {
			refreshes = append(refreshes, e.mustLogIn(e.source(i+1), email, goodPassword, "").RefreshToken)
		}
		e.exec("UPDATE users SET email_verified = 0 WHERE id = ?", userid.UserID(a.id))
		email = e.address("next" + strings.Repeat("x", round)) // 每轮换一个地址：同一个的，寄信有上限
		e.mustPost(http.StatusNoContent, me, "/auth/email/code", body{"newEmail": email})
		code := codeIn(t, e.nextLetter(email, "验证邮箱"))
		for _, refresh := range refreshes {
			wg.Go(func() {
				for range 20 {
					status, raw := e.call(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": refresh})
					if status != http.StatusOK {
						return
					}
					var pair struct{ AccessToken, RefreshToken string }
					_ = json.Unmarshal(raw, &pair)
					refresh = pair.RefreshToken
					mu.Lock()
					others = append(others, pair.AccessToken)
					mu.Unlock()
				}
			})
		}
		time.Sleep(time.Duration(round*3) * time.Millisecond)
		done := e.mustPost(http.StatusOK, me, "/auth/email/confirm", body{"code": code})
		wg.Wait()
		if n := e.liveSessions(a.id); n != 1 || !e.works(done.Session.AccessToken) {
			t.Fatalf("第 %d 轮：剩下 %d 条会话", round, n)
		}
		for i, access := range others {
			if e.works(access) {
				t.Fatalf("第 %d 轮：别的设备第 %d 张还能用", round, i)
			}
		}
		e.mustPost(http.StatusNoContent, visitor{}, "/auth/logout", body{"refreshToken": done.Session.RefreshToken})
	}
}

// ============ 确认是本人 ============

// 每次都真的核对：刚登录就填错也失败，而且不是 401、不掉线。对了之后换新的令牌，旧的只是不认、不踢人。
func TestReauthenticationIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	a := e.localAccount("owner", 2)
	me := a.devices[0]
	if got := e.refused(http.StatusForbidden, "invalid_credentials", me, "/auth/reauth", body{"password": "wrong-password"}); got.Message != "密码不对" {
		t.Errorf("%s", got.raw)
	}
	if !e.works(me.access) {
		t.Fatal("输错一次就掉线了")
	}
	done := e.mustPost(http.StatusOK, me, "/auth/reauth", body{"password": goodPassword})
	in := e.verified(done.in())
	e.mustNotRenew("另一个标签页拿换下的那张来", a.refresh[0])
	if !e.works(in.access) || !e.works(a.devices[1].access) || e.liveSessions(a.id) != 2 {
		t.Errorf("不该踢掉谁（还有 %d 条会话）", e.liveSessions(a.id))
	}
	// 回答丢了：手里还是旧的访问令牌，再来一次就行
	again := e.verified(e.mustPost(http.StatusOK, me, "/auth/reauth", body{"password": goodPassword}).in())
	e.mustRenew("最后拿到的那张", again.refresh)

	// 别人把账号锁住了：登录过的这台照样确认得了，没带凭据的不行
	e.failUntilLocked(e.source(9), a.email)
	e.refused(http.StatusTooManyRequests, "throttled", visitor{source: me.source, access: me.access}, "/auth/reauth", body{"password": goodPassword})
	e.mustPost(http.StatusOK, me, "/auth/reauth", body{"password": goodPassword})

	// 做到一半，这条会话在别处被结束了：与令牌失效是同一个回答（刚核对过的令牌在本进程里还记着几秒，所以走得到这一步）
	e.works(a.devices[1].access)
	e.exec("UPDATE user_sessions SET revoked_at = UTC_TIMESTAMP() WHERE user_id = ?", userid.UserID(a.id))
	if got := e.post(a.devices[1], "/auth/reauth", body{"password": goodPassword}); got.status != http.StatusUnauthorized || got.Session != nil {
		t.Errorf("会话已经结束：%d %s", got.status, got.raw)
	}

	social := e.device("social")
	e.refused(http.StatusForbidden, "method_not_allowed", visitor{source: e.source(0), access: social.access}, "/auth/reauth", body{"password": goodPassword})
	e.refused(http.StatusForbidden, "method_not_allowed", visitor{source: e.source(0), access: social.access}, "/auth/email/code", body{"newEmail": e.address("x")})
	e.refused(http.StatusForbidden, "method_not_allowed", visitor{source: e.source(0), access: social.access}, "/auth/email/confirm", body{"code": "000000"})
}

// ============ 我的账号 ============

type accountOverview struct {
	raw                                          string
	SignInMethod, ReauthMethod                   string
	Provider, ProviderName                       string
	Name, Username, Email                        string
	EmailVerified                                bool
	CanChangePassword, CanChangeEmail, CanRename bool
	RecentAuthFor                                int
}

func (e *loginEnv) overview(v visitor) accountOverview {
	e.t.Helper()
	status, raw := e.call(http.MethodGet, "/auth/account", v.access, nil)
	out := accountOverview{raw: string(raw)}
	if err := json.Unmarshal(raw, &out); err != nil || status != http.StatusOK {
		e.t.Fatalf("%d %s %v", status, raw, err)
	}
	return out
}

func TestAccountOverviewIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	a := e.localAccount("owner", 1)
	got := e.overview(a.devices[0])
	if got.SignInMethod != "password" || got.ReauthMethod != "password" || strings.Contains(got.raw, "provider") || got.Username != e.usernameOf("owner") || got.Email != a.email ||
		!got.EmailVerified || !got.CanChangePassword || got.CanChangeEmail || !got.CanRename || got.RecentAuthFor < 590 || got.RecentAuthFor > 600 {
		t.Errorf("%s", got.raw)
	}
	shown := map[string]string{"google": "Google", "akasha": ""} // 登录中转是内部的名字，不给人看
	for provider, route := range map[string]loginOptions{"google": {}, "akasha": {route: "akasha"}} {
		e.deploy(route)
		server := e.google
		if provider == "akasha" {
			server = e.akasha
		}
		social := e.redeem(e.browser().signIn(server, e.person(provider), ""))
		got := e.overview(visitor{access: social.access})
		if got.SignInMethod != "third_party" || got.ReauthMethod != "third_party" || got.Provider != provider || got.ProviderName != shown[provider] || got.Name != e.tag+"-"+provider ||
			got.Username != "" || got.Email != "" || got.CanChangePassword || got.CanChangeEmail || got.CanRename || got.RecentAuthFor < 590 {
			t.Errorf("%s：%s", provider, got.raw)
		}
	}
	e.exec("UPDATE user_sessions SET authenticated_at = NULL WHERE user_id = ?", userid.UserID(a.id))
	if got := e.overview(a.devices[0]); got.RecentAuthFor != 0 {
		t.Errorf("不知道什么时候认证的，要先确认：%s", got.raw)
	}
}

// 改名字：本地账号能改，前后空白去掉；太长、空的、有换行或改变文字方向的不行；第三方账号改不了。
func TestRenameIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	a := e.localAccount("owner", 1)
	rename := func(access, name string) reply {
		return e.send(visitor{access: access}, http.MethodPatch, "/auth/account", body{"name": name})
	}
	for given, want := range map[string]string{"  みか ": "みか", strings.Repeat("名", 32): strings.Repeat("名", 32), "a&b <i> 👩‍🚀": "a&b <i> 👩‍🚀"} {
		if got := rename(a.devices[0].access, given); got.status != http.StatusOK || got.Name != want || e.overview(a.devices[0]).Name != want {
			t.Errorf("%q：%d %s", given, got.status, got.raw)
		}
	}
	for _, bad := range []string{"", "   ", strings.Repeat("名", 33), "两\n行", "a\u202eb", "a\x00b", "a\u2028b"} {
		if got := rename(a.devices[0].access, bad); got.status != http.StatusBadRequest || got.Reason != "invalid_request" || !strings.Contains(got.Message, "名字") {
			t.Errorf("%q：%d %s", bad, got.status, got.raw)
		}
	}
	social := e.device("social")
	if got := rename(social.access, "x"); got.status != http.StatusForbidden || got.Reason != "method_not_allowed" {
		t.Errorf("第三方账号：%d %s", got.status, got.raw)
	}
	if e.overview(visitor{access: social.access}).Name == "x" {
		t.Error("改到了第三方账号")
	}
}
