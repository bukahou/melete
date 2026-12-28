package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/bukahou/akasha/pkg/idp/conformance/fakeupstream"
	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/config"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 会话的规则，全部经对外的接口看：续期、重放、登出、登出其它、停用、改口令之后。

// device 同一个人在又一台设备上登录。
func (e *loginEnv) device(label string) signedIn {
	e.t.Helper()
	return e.redeem(e.browser().signIn(e.google, e.person(label), ""))
}

// renew 拿一张续期令牌去换；没换成时第二个返回值是 false（只接受 401，别的状态直接报错）。
func (e *loginEnv) renew(refreshToken string) (signedIn, bool) {
	e.t.Helper()
	status, body := e.call(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": refreshToken})
	if status == http.StatusUnauthorized {
		return signedIn{}, false
	}
	if status != http.StatusOK {
		e.t.Fatalf("续期：%d %s", status, body)
	}
	return e.pair(body), true
}

func (e *loginEnv) pair(body []byte) signedIn {
	e.t.Helper()
	var pair struct{ AccessToken, RefreshToken, AccountId string }
	if err := json.Unmarshal(body, &pair); err != nil {
		e.t.Fatal(err)
	}
	return e.verified(signedIn{pair.AccountId, pair.AccessToken, pair.RefreshToken})
}

func (e *loginEnv) mustRenew(why, refreshToken string) signedIn {
	e.t.Helper()
	next, ok := e.renew(refreshToken)
	if !ok {
		e.t.Fatalf("%s：应当续得上", why)
	}
	return next
}

func (e *loginEnv) mustNotRenew(why, refreshToken string) {
	e.t.Helper()
	if _, ok := e.renew(refreshToken); ok {
		e.t.Fatalf("%s：不该续得上", why)
	}
}

func (e *loginEnv) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.db.Exec(query, args...); err != nil {
		e.t.Fatal(err)
	}
}

func TestRenewRotatesTokenIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	first := e.device("a")
	second := e.mustRenew("第一次续期", first.refresh)
	third := e.mustRenew("拿新的再续", second.refresh)
	tokens := []string{first.refresh, second.refresh, third.refresh}
	slices.Sort(tokens)
	if len(slices.Compact(tokens)) != 3 {
		t.Error("每次续期都要换一张")
	}
	if len(third.refresh) != 43 || strings.ContainsAny(third.refresh, "+/=") {
		t.Errorf("续期令牌的格式变了：%d 个字符", len(third.refresh))
	}
	hash := sha256.Sum256([]byte(third.refresh))
	if n := e.count("SELECT COUNT(*) FROM user_sessions WHERE refresh_hash = ? AND expires_at BETWEEN ? AND ?", hash[:],
		time.Now().UTC().Add(30*24*time.Hour-time.Minute), time.Now().UTC().Add(30*24*time.Hour+time.Minute)); n != 1 {
		t.Errorf("库里按 SHA-256 存、有效 30 天的会话应有 1 条，得到 %d", n)
	}
	e.mustNotRenew("编出来的令牌", strings.Repeat("A", 43))
	e.mustRenew("编出来的令牌不连累别人", third.refresh)
}

// 已经换下的令牌又来了 = 有两方拿着同一条会话：全部设备都要重新登录。
func TestReplayedTokenEndsEverySessionIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	phone, laptop, stranger := e.device("a"), e.device("a"), e.device("b")
	next := e.mustRenew("手机续期", phone.refresh)
	e.mustNotRenew("手机换下的那张又来", phone.refresh)
	e.mustNotRenew("手机现在的那张", next.refresh)
	e.mustNotRenew("同一个人的另一台", laptop.refresh)
	e.mustRenew("别人不受影响", stranger.refresh)
}

func TestConcurrentRenewHasOneWinnerIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	in := e.device("a")
	var wg sync.WaitGroup
	results := make(chan int, 8)
	for range cap(results) {
		wg.Go(func() {
			status, _ := e.call(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": in.refresh})
			results <- status
		})
	}
	wg.Wait()
	close(results)
	won := 0
	for status := range results {
		switch status {
		case http.StatusOK:
			won++
		case http.StatusUnauthorized:
		default:
			t.Errorf("状态码 %d", status)
		}
	}
	if won != 1 {
		t.Errorf("同一张令牌同时来 8 次，换成了 %d 次", won)
	}
}

// 登出、登出其它设备都是正常结束：被结束的那一台再来续期只是被拒，⛔ 不能连累还在用的。
func TestEndedSessionsDoNotHarmOthersIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	mine, other, third := e.device("a"), e.device("a"), e.device("a")

	if status, _ := e.call(http.MethodPost, "/auth/logout", "", map[string]string{"refreshToken": third.refresh}); status != http.StatusNoContent {
		t.Fatalf("登出：%d", status)
	}
	e.mustNotRenew("登出之后", third.refresh)
	if status, _ := e.call(http.MethodPost, "/auth/logout", "", map[string]string{"refreshToken": third.refresh}); status != http.StatusNoContent {
		t.Errorf("再登出一次也应成功：%d", status)
	}
	other = e.mustRenew("登出一台不影响另一台", other.refresh)

	status, body := e.call(http.MethodPost, "/auth/sessions/revoke-others", mine.access, nil)
	if status != http.StatusOK || !strings.Contains(string(body), `"revoked":1`) {
		t.Fatalf("登出其它设备：%d %s", status, body)
	}
	e.mustNotRenew("被登出的那台", other.refresh)
	e.mustRenew("被登出的那台来过之后，自己这台照常", mine.refresh)
}

func TestListSessionsIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	mine, _, stranger := e.device("a"), e.device("a"), e.device("b")
	list := func(access string) (raw string, currents int, ids []string) {
		status, body := e.call(http.MethodGet, "/auth/sessions", access, nil)
		var rows []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		}
		if err := json.Unmarshal(body, &rows); status != http.StatusOK || err != nil {
			t.Fatalf("%d %s %v", status, body, err)
		}
		for _, row := range rows {
			ids = append(ids, row.ID)
			if row.Current {
				currents++
			}
		}
		return string(body), currents, ids
	}
	raw, currents, ids := list(mine.access)
	if len(ids) != 2 || currents != 1 {
		t.Errorf("应有两台、标出当前这一台：%s", raw)
	}
	if strings.Contains(strings.ToLower(raw), "token") || strings.Contains(strings.ToLower(raw), "hash") || strings.Contains(raw, mine.refresh) {
		t.Errorf("列表里带了令牌：%s", raw)
	}
	if _, _, others := list(stranger.access); len(others) != 1 || slices.Contains(ids, others[0]) {
		t.Errorf("看到了别人的会话：%v", others)
	}
}

// 续期时现查账号：停用、改过口令之前建的会话都续不上，而且这条会话从此作废。
func TestRenewRechecksAccountIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	for label, tc := range map[string]struct {
		change, restore string
		args            []any
	}{
		"停用":     {"UPDATE users SET status = ? WHERE id = ?", "UPDATE users SET status = 1 WHERE id = ?", []any{account.StatusBanned}},
		"软删":     {"UPDATE users SET deleted_at = ? WHERE id = ?", "UPDATE users SET deleted_at = NULL WHERE id = ?", []any{time.Now().UTC()}},
		"之后改过口令": {"UPDATE users SET password_changed_at = ? WHERE id = ?", "UPDATE users SET password_changed_at = NULL WHERE id = ?", []any{time.Now().UTC().Add(time.Minute)}},
	} {
		t.Run(label, func(t *testing.T) {
			in := e.device("a")
			id := userid.UserID(in.accountID)
			e.exec(tc.change, append(tc.args, id)...)
			e.mustNotRenew(label, in.refresh)
			e.exec(tc.restore, id)
			e.mustNotRenew("恢复之后，原来那条会话", in.refresh)
			e.device("a") // 重新登录可以
		})
	}
	t.Run("之前改过口令的不影响", func(t *testing.T) {
		in := e.device("c")
		e.exec("UPDATE users SET password_changed_at = ? WHERE id = ?", time.Now().UTC().Add(-time.Minute), userid.UserID(in.accountID))
		e.mustRenew("改口令之后建的会话", in.refresh)
	})
}

// 旧版建的会话（没有认证时刻那两列的值）照常能用：换版不让任何人重新登录。
func TestSessionFromPreviousVersionIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	in := e.device("a")
	old := strings.Repeat("b", 28) + e.tag[len(e.tag)-15:]
	hash := sha256.Sum256([]byte(old))
	sessionID, err := userid.New()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	e.exec(`INSERT INTO user_sessions (id, user_id, refresh_hash, device_info, created_at, last_active_at, expires_at) VALUES (?, ?, ?, 'old', ?, ?, ?)`,
		userid.UserID(sessionID), userid.UserID(in.accountID), hash[:], now.Add(-48*time.Hour), now.Add(-time.Hour), now.Add(28*24*time.Hour))
	next := e.mustRenew("旧版建的会话", old)
	if next.accountID != in.accountID {
		t.Error("续成了别人")
	}
	e.mustRenew("接着续", next.refresh)
}

// seedPasswordAccount 直接写一个用户名 + 密码的账号，口令存成旧的 bcrypt。返回用户名。
func (e *loginEnv) seedPasswordAccount(label, password string) (username, accountID string) {
	e.t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		e.t.Fatal(err)
	}
	id, err := userid.New()
	if err != nil {
		e.t.Fatal(err)
	}
	username, now := e.tag+"-"+label, time.Now().UTC()
	e.exec(`INSERT INTO users (id, username, kind, status, created_at, updated_at, password_hash, display_name) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		userid.UserID(id), username, account.KindLocal, account.StatusActive, now, now, string(hash), "显示名-"+label)
	return username, id
}

// 密码登录成功时的回答：已经装在手机上的 App 认这几个键与类型，只能加，不能少、不能改。
func TestPasswordLoginResponseShapeIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	username, accountID := e.seedPasswordAccount("shape", "correct-horse-battery")
	status, body := e.call(http.MethodPost, "/auth/password", "", map[string]string{"username": username, "password": "correct-horse-battery", "deviceInfo": "phone"})
	if status != http.StatusOK {
		t.Fatalf("%d %s", status, body)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got["accountId"] != accountID || got["display"] != "显示名-shape" || got["expiresIn"] != float64(900) {
		t.Errorf("回答变了：accountId %v，display %v，expiresIn %v", got["accountId"], got["display"], got["expiresIn"])
	}
	in := e.pair(body)
	e.mustRenew("密码登录的会话", in.refresh)
}

// browserLogin 这个人经某个上游登录一次，返回账号编号。
func (e *loginEnv) browserLogin(upstream *fakeupstream.Server, label string) string {
	e.t.Helper()
	route := config.SocialLoginGoogle
	if upstream == e.akasha {
		route = config.SocialLoginAkasha
	}
	e.deploy(loginOptions{route: route})
	return e.redeem(e.browser().signIn(upstream, e.person(label), "/")).accountID
}
