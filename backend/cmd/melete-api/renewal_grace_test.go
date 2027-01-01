package main

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/conformance/fakeupstream"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/config"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 续期做成了、回答没收到：客户端手里还是刚换下的那一张，拿它再来，要给它同一对里的那张续期令牌。全部经对外的接口看。

// age 这个人的会话都当作在 by 之前换的令牌（库里存到秒）。
func (e *loginEnv) age(accountID string, by time.Duration) {
	e.t.Helper()
	e.exec("UPDATE user_sessions SET last_active_at = last_active_at - INTERVAL ? SECOND WHERE user_id = ?", int(by/time.Second), userid.UserID(accountID))
}

func TestLostRenewalIsGivenAgainIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	phone, laptop := e.device("a"), e.device("a")
	next := e.mustRenew("第一次续期（回答丢了）", phone.refresh)
	state := func() (row struct {
		Active  time.Time `db:"last_active_at"`
		Expires time.Time `db:"expires_at"`
	}) {
		if err := e.db.Get(&row, "SELECT last_active_at, expires_at FROM user_sessions WHERE user_id = ? ORDER BY last_active_at DESC, id LIMIT 1", userid.UserID(phone.accountID)); err != nil {
			t.Fatal(err)
		}
		return row
	}
	e.age(phone.accountID, 30*time.Second)
	before := state()
	for range 3 {
		if again := e.mustRenew("拿换下的那张再来", phone.refresh); again.refresh != next.refresh || again.accountID != phone.accountID {
			t.Fatal("要交回同一张续期令牌，不然一条会话就分成了两条")
		}
	}
	if after := state(); after != before {
		t.Errorf("再来不该动库：%v → %v", before, after)
	}
	if n := e.liveSessions(phone.accountID); n != 2 {
		t.Errorf("还有 %d 条会话，期望 2 条", n)
	}
	e.mustRenew("同一个人的另一台不受影响", laptop.refresh)
	e.mustRenew("补给的那张接着用", next.refresh)
}

// 宽限从换下的那一刻算，中途再来不顺延；过了就照旧是重放，全部踢掉。
func TestRenewalGraceIsNotExtendedIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	phone, laptop, stranger := e.device("a"), e.device("a"), e.device("b")
	next := e.mustRenew("手机续期", phone.refresh)
	e.age(phone.accountID, 50*time.Second)
	e.mustRenew("50 秒时再来", phone.refresh)
	e.age(phone.accountID, 11*time.Second)
	e.mustNotRenew("61 秒时再来", phone.refresh)
	e.mustNotRenew("手机现在的那张", next.refresh)
	e.mustNotRenew("同一个人的另一台", laptop.refresh)
	e.mustRenew("别人不受影响", stranger.refresh)
}

// 下一张已经用过了，这一张又来：有两方拿着同一条会话。
func TestRenewalGraceEndsOnceSuccessorIsUsedIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	phone, laptop := e.device("a"), e.device("a")
	second := e.mustRenew("第一次", phone.refresh)
	third := e.mustRenew("第二次", second.refresh)
	e.mustNotRenew("更早的那张又来", phone.refresh)
	e.mustNotRenew("手机现在的那张", third.refresh)
	e.mustNotRenew("同一个人的另一台", laptop.refresh)
}

// 登录回来的一次性票据在网址里出现过：用过一次就不能再用，没有宽限。App 的那一对不经网址查询串，照平常的续期。
func TestTicketHasNoGraceIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	for route, upstream := range map[config.SocialLoginRoute]*fakeupstream.Server{config.SocialLoginGoogle: e.google, config.SocialLoginAkasha: e.akasha} {
		e.deploy(loginOptions{route: route})
		for _, next := range []string{"", "/banks/x", "/auth/callback?attempt=abc"} {
			who := e.person("t-" + string(route))
			laptop := e.redeem(e.browser().signIn(upstream, who, next))
			landing := e.browser().signIn(upstream, who, next)
			in := e.redeem(landing)
			e.mustNotRenew("票据第二次来", landing.Query().Get("ticket"))
			e.mustNotRenew("票据换来的那张", in.refresh)
			e.mustNotRenew("同一个人的另一台", laptop.refresh)

			again := e.redeem(e.browser().signIn(upstream, who, next))
			second := e.mustRenew("票据换来的第一张，之后就是平常的续期", again.refresh)
			if e.mustRenew("它有宽限", again.refresh).refresh != second.refresh {
				t.Error("要交回同一张")
			}
		}
		app := e.opened(e.browser().signIn(upstream, e.person("app-"+string(route)), nativeReturn))
		second := e.mustRenew("App 第一次续期", app.refresh)
		if e.mustRenew("App 没收到回答，再来", app.refresh).refresh != second.refresh {
			t.Error("要交回同一张")
		}
	}
}

// 拿用过的票据去登出，⛔ 不能把现在的登录结束掉：回访带票据的网址就会走到这里。
func TestUsedTicketCannotSignOutIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	landing := e.browser().signIn(e.google, e.person("a"), "")
	in := e.redeem(landing)
	e.mustPost(http.StatusNoContent, visitor{}, "/auth/logout", body{"refreshToken": landing.Query().Get("ticket")})
	e.mustRenew("用过的票据来登出之后", in.refresh)
}

// 回答丢了就去登出：手里只有刚换下的那张，会话照样结束。
func TestSignOutAfterLostRenewalIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	phone, laptop := e.device("a"), e.device("a")
	next := e.mustRenew("续期（回答丢了）", phone.refresh)
	e.mustPost(http.StatusNoContent, visitor{}, "/auth/logout", body{"refreshToken": phone.refresh})
	e.mustNotRenew("登出之后，丢在路上的那张", next.refresh)
	e.mustNotRenew("登出之后，手里的那张", phone.refresh)
	e.mustRenew("另一台不受影响", laptop.refresh)
}

// 宽限只管「回答丢了」：会话结束了、停用了、改过密码了，照旧拒绝，也不连累别的设备。
func TestRenewalGraceStillRechecksIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	for label, tc := range map[string]struct {
		change, restore string
		args            []any
	}{
		"停用":   {"UPDATE users SET status = ? WHERE id = ?", "UPDATE users SET status = 1 WHERE id = ?", []any{account.StatusBanned}},
		"改过口令": {"UPDATE users SET password_changed_at = ? WHERE id = ?", "UPDATE users SET password_changed_at = NULL WHERE id = ?", []any{time.Now().UTC().Add(time.Minute)}},
	} {
		in := e.device("a")
		next := e.mustRenew("续期（回答丢了）", in.refresh)
		id := userid.UserID(in.accountID)
		e.exec(tc.change, append(tc.args, id)...)
		e.mustNotRenew(label, in.refresh)
		e.exec(tc.restore, id)
		e.mustNotRenew(label+"恢复之后，原来那条会话", next.refresh)
	}
	ended, other := e.device("a"), e.device("a")
	next := e.mustRenew("续期（回答丢了）", ended.refresh)
	e.mustPost(http.StatusNoContent, visitor{}, "/auth/logout", body{"refreshToken": next.refresh})
	e.mustNotRenew("会话结束了", ended.refresh)
	e.mustRenew("别的设备不受影响", other.refresh)
}

// 几个请求同时拿同一张来，反复几十轮：都换得到、换到的是同一张，会话还是那一条，之后接着能续。
func TestConcurrentRenewalsAgreeIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	in := e.device("a")
	current := in.refresh
	for round := range 40 {
		var wg sync.WaitGroup
		got := make([]string, 6)
		for i := range got {
			wg.Go(func() {
				if status, raw := e.call(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": current}); status == http.StatusOK {
					got[i] = refreshIn(raw)
				}
			})
		}
		wg.Wait()
		for _, token := range got {
			if token == "" || token != got[0] {
				t.Fatalf("第 %d 轮：同一张同时来，换到的不一样，或有没换到的（换到 %d 张）", round, len(got)-strings.Count(strings.Join(got, ","), ",,"))
			}
		}
		current = got[0]
	}
	if n := e.liveSessions(in.accountID); n != 1 {
		t.Errorf("还有 %d 条会话", n)
	}
	e.mustRenew("最后一张", current)
}

func refreshIn(raw []byte) string {
	_, rest, _ := strings.Cut(string(raw), `"refreshToken":"`)
	token, _, _ := strings.Cut(rest, `"`)
	return token
}

// 上一版换的令牌，这一版算不出下一张是哪张：宽限内只拒绝这一次，⛔ 不踢人；过了照旧是重放。
func TestRenewedByPreviousVersionIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	phone, laptop := e.device("a"), e.device("a")
	byPrevious := func(token, next string) {
		e.exec("UPDATE user_sessions SET prev_refresh_hash = UNHEX(SHA2(?, 256)), refresh_hash = UNHEX(SHA2(?, 256)), last_active_at = UTC_TIMESTAMP() WHERE refresh_hash = UNHEX(SHA2(?, 256))", token, next, token)
	}
	random := strings.Repeat("c", 28) + e.tag[len(e.tag)-15:]
	byPrevious(phone.refresh, random)
	e.mustNotRenew("上一版换下的那张又来", phone.refresh)
	laptop = e.mustRenew("另一台没被踢", laptop.refresh)
	third := e.mustRenew("上一版换出来的那张照常能续", random)
	byPrevious(third.refresh, random+"x")
	e.mustRenew("来回换几次也一样", random+"x")
	e.mustNotRenew("宽限内", third.refresh)
	e.mustRenew("还是没踢人", laptop.refresh)
}

func TestTicketLooksUnlikeRefreshTokenIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	web, _ := url.Parse(e.browser().signIn(e.google, e.person("a"), "").String())
	app := e.opened(e.browser().signIn(e.google, e.person("a"), nativeReturn))
	if ticket := web.Query().Get("ticket"); len(ticket) == len(app.refresh) {
		t.Error("票据与续期令牌要分得开")
	}
	if len(app.refresh) != 43 {
		t.Errorf("App 拿到的续期令牌格式变了：%d 个字符", len(app.refresh))
	}
}
