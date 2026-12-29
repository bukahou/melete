package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/userid"
)

// people 建几个只属于本用例的账号；会话与账号在用例结束时删掉，⛔ 不碰别的行（各个包的测试同时跑在同一个库上）。
func people(t *testing.T, n int) (*Store, []string) {
	t.Helper()
	dsn := os.Getenv("MELETE_TEST_DSN")
	if dsn == "" {
		t.Skip("未设 MELETE_TEST_DSN，跳过")
	}
	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		t.Fatalf("连接: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tag, now := fmt.Sprintf("sess%d", time.Now().UnixNano()), time.Now().UTC()
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM users WHERE username LIKE ?)", tag+"%")
		_, _ = db.Exec("DELETE FROM users WHERE username LIKE ?", tag+"%")
	})
	ids := make([]string, n)
	for i := range ids {
		if ids[i], err = userid.New(); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO users (id, username, kind, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
			userid.UserID(ids[i]), fmt.Sprintf("%s_%d", tag, i), account.KindLocal, account.StatusActive, now, now); err != nil {
			t.Fatal(err)
		}
	}
	return testStore(t, db, "x"), ids
}

// testStore 根密钥是同一个字符重复 32 次。
func testStore(t *testing.T, db *sqlx.DB, root string) *Store {
	t.Helper()
	s, err := NewStore(db, strings.Repeat(root, 32))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func mustCreate(t *testing.T, s *Store, userID string) (string, Session) {
	t.Helper()
	token, created, err := s.Create(context.Background(), Opening{UserID: userID})
	if err != nil {
		t.Fatal(err)
	}
	return token, created
}

func liveIDs(t *testing.T, s *Store, userID string) []string {
	t.Helper()
	live, err := s.List(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(live))
	for i, one := range live {
		ids[i] = one.ID
	}
	return ids
}

// 建会话时给的都存得进、取得回；怎么认证来的（时刻、上游）续期之后也不变。IPv6 地址放得下。
func TestSessionKeepsWhereItCameFromIntegration(t *testing.T) {
	s, ids := people(t, 1)
	ctx := context.Background()
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	const address = "ffff:ffff:ffff:ffff:ffff:ffff:255.255.255.255"
	token, created, err := s.Create(ctx, Opening{
		UserID: ids[0], Origin: Origin{AuthenticatedAt: at.Add(700 * time.Millisecond), Upstream: "google"}, DeviceInfo: "浏览器", ClientIP: address,
	})
	if err != nil {
		t.Fatal(err)
	}
	next, renewed, outcome, err := s.Renew(ctx, token)
	if err != nil || outcome != Renewed || next == token {
		t.Fatalf("续期：%v %v", outcome, err)
	}
	live, err := s.List(ctx, ids[0])
	if err != nil || len(live) != 1 {
		t.Fatalf("列会话：%v %v", live, err)
	}
	for label, got := range map[string]Session{"续期交回的": renewed, "列出来的": live[0]} {
		if got.ID != created.ID || got.UserID != ids[0] || !got.AuthenticatedAt.Equal(at) || got.Upstream != "google" ||
			got.DeviceInfo != "浏览器" || got.ClientIP != address || !got.CreatedAt.Equal(created.CreatedAt) {
			t.Errorf("%s对不上：%+v", label, got)
		}
	}
	// 不知道怎么认证来的（旧会话）：零值，不是 1970 年
	_, unknown := mustCreate(t, s, ids[0])
	var isNull bool
	if err := s.db.Get(&isNull, "SELECT authenticated_at IS NULL AND upstream IS NULL FROM user_sessions WHERE id = ?", userid.UserID(unknown.ID)); err != nil || !isNull {
		t.Errorf("没给的要存 NULL：%v %v", isNull, err)
	}
}

// 每一种没换成要分得开：早就换下的 = 重放；会话结束了的（不管拿的是现在那张还是换下的那张）= 正常结束；不认识的。
func TestRenewOutcomesIntegration(t *testing.T) {
	s, ids := people(t, 1)
	ctx := context.Background()
	clock := time.Now()
	s.now = func() time.Time { return clock }
	outcomeOf := func(token string) (RenewOutcome, Session) {
		t.Helper()
		next, whose, outcome, err := s.Renew(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		if (next != "") != (outcome == Renewed || outcome == RenewedAgain) {
			t.Errorf("%v 带着的下一张：%d 个字符", outcome, len(next))
		}
		return outcome, whose
	}
	first, created := mustCreate(t, s, ids[0])
	second, _, _, err := s.Renew(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(ReuseGrace + time.Second)
	if got, whose := outcomeOf(first); got != RenewReplayed || whose.UserID != ids[0] {
		t.Errorf("会话还有效时换下的那张又来：%v，属于 %q，期望重放并说得出是谁的", got, whose.UserID)
	}
	if err := s.End(ctx, ids[0], created.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := outcomeOf(second); got != RenewEnded {
		t.Errorf("登出之后拿现在那张：%v", got)
	}
	if got, _ := outcomeOf(first); got != RenewEnded {
		t.Errorf("登出之后拿换下的那张：%v；当成重放会把他重新登录的会话也踢掉", got)
	}
	if got, whose := outcomeOf("never-issued"); got != RenewUnknown || whose.UserID != "" {
		t.Errorf("不认识的：%v %+v", got, whose)
	}

	expired, old := mustCreate(t, s, ids[0])
	if _, err := s.db.Exec("UPDATE user_sessions SET expires_at = ? WHERE id = ?", time.Now().UTC().Add(-time.Minute), userid.UserID(old.ID)); err != nil {
		t.Fatal(err)
	}
	if got, _ := outcomeOf(expired); got != RenewEnded {
		t.Errorf("过期的：%v", got)
	}
}

// 刚换下的那张又来了：什么时候交回同一张、什么时候算重放、什么时候只拒绝。
func TestReuseGraceIntegration(t *testing.T) {
	s, ids := people(t, 1)
	ctx := context.Background()
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).Add(900 * time.Millisecond)
	clock := start
	s.now = func() time.Time { return clock }
	renew := func(s *Store, token string) (string, Session, RenewOutcome) {
		t.Helper()
		next, whose, outcome, err := s.Renew(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		return next, whose, outcome
	}

	token, created := mustCreate(t, s, ids[0])
	next, _, outcome := renew(s, token)
	if outcome != Renewed || len(next) != 43 || next == token {
		t.Fatalf("%v，%d 个字符", outcome, len(next))
	}
	for _, passed := range []time.Duration{0, 30 * time.Second, 59 * time.Second} { // 换下的时刻往下取整到秒：最多短一秒，不会更长
		clock = start.Add(passed)
		if again, whose, outcome := renew(s, token); outcome != RenewedAgain || again != next || whose.ID != created.ID || whose.LastActiveAt.After(start) {
			t.Errorf("过了 %v：%v，同一张 %v，换下的时刻 %v", passed, outcome, again == next, whose.LastActiveAt)
		}
	}
	clock = start.Add(ReuseGrace)
	if _, _, outcome := renew(s, token); outcome != RenewReplayed {
		t.Errorf("过了宽限（中途来过也不顺延）：%v", outcome)
	}

	// 下一张用过了，这一张又来：不看时间
	clock = start
	token, _ = mustCreate(t, s, ids[0])
	next, _, _ = renew(s, token)
	third, _, _ := renew(s, next)
	if _, whose, outcome := renew(s, token); outcome != RenewReplayed || whose.UserID != ids[0] {
		t.Errorf("下一张用过了：%v", outcome)
	}
	if err := s.EndByToken(ctx, third); err != nil {
		t.Fatal(err)
	}
	if _, _, outcome := renew(s, token); outcome != RenewEnded {
		t.Errorf("会话结束之后，再往前的那张：%v", outcome)
	}

	// 密钥不同的（或没有宽限的版本换的）交不回：只拒绝；过了宽限照旧是重放
	token, _ = mustCreate(t, s, ids[0])
	other := testStore(t, s.db, "y")
	other.now = s.now
	theirs, _, _ := renew(other, token)
	if got, whose, outcome := renew(s, token); outcome != RenewSuperseded || got != "" || whose.UserID != ids[0] {
		t.Errorf("别的密钥换的：%v", outcome)
	}
	clock = start.Add(ReuseGrace + time.Second)
	if _, _, outcome := renew(s, token); outcome != RenewReplayed {
		t.Errorf("别的密钥换的，过了宽限：%v", outcome)
	}
	if _, _, outcome := renew(s, theirs); outcome != Renewed {
		t.Errorf("别的密钥换出来的，照常能续：%v", outcome)
	}

	// 一次性的票据没有宽限；它换来的那张有。去掉记号就不认识了
	clock = start
	ticket, _, err := s.Create(ctx, Opening{UserID: ids[0], AsTicket: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, outcome := renew(s, strings.TrimPrefix(ticket, ticketPrefix)); outcome != RenewUnknown || ticket == strings.TrimPrefix(ticket, ticketPrefix) {
		t.Errorf("去掉记号的票据：%v", outcome)
	}
	fromTicket, _, outcome := renew(s, ticket)
	if outcome != Renewed || len(fromTicket) != 43 || isTicket(fromTicket) {
		t.Fatalf("%v，换来的有 %d 个字符", outcome, len(fromTicket))
	}
	if _, _, outcome := renew(s, ticket); outcome != RenewReplayed {
		t.Errorf("票据第二次来：%v", outcome)
	}
	renew(s, fromTicket)
	if _, _, outcome := renew(s, fromTicket); outcome != RenewedAgain {
		t.Errorf("票据换来的那张：%v", outcome)
	}
}

func TestStoreNeedsLongRootSecret(t *testing.T) {
	if _, err := NewStore(nil, strings.Repeat("x", 31)); err == nil {
		t.Error("根密钥太短要拒绝")
	}
}

// 同一张同时来几次，反复几十轮：只换一次，换到的都是同一张。
func TestConcurrentRenewIntegration(t *testing.T) {
	s, ids := people(t, 1)
	token, _ := mustCreate(t, s, ids[0])
	for round := range 40 {
		type answer struct {
			next    string
			outcome RenewOutcome
		}
		answers := make([]answer, 8)
		var wg sync.WaitGroup
		for i := range answers {
			wg.Go(func() {
				next, _, outcome, err := s.Renew(context.Background(), token)
				if err != nil {
					t.Error(err)
				}
				answers[i] = answer{next, outcome}
			})
		}
		wg.Wait()
		count := map[RenewOutcome]int{}
		for _, a := range answers {
			count[a.outcome]++
			if a.next != answers[0].next {
				t.Fatalf("第 %d 轮：换到了不同的令牌", round)
			}
		}
		if count[Renewed] != 1 || count[RenewedAgain] != 7 {
			t.Fatalf("第 %d 轮：%v，期望换成 1 次、其余交回同一张", round, count)
		}
		token = answers[0].next
	}
	if got := liveIDs(t, s, ids[0]); len(got) != 1 {
		t.Errorf("还有 %d 条会话", len(got))
	}
}

func TestEndingSessionsIntegration(t *testing.T) {
	s, ids := people(t, 2)
	ctx := context.Background()
	mine, stranger := ids[0], ids[1]
	_, a := mustCreate(t, s, mine)
	_, b := mustCreate(t, s, mine)
	c, _ := mustCreate(t, s, mine)
	_, theirs := mustCreate(t, s, stranger)

	if err := s.End(ctx, stranger, a.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(liveIDs(t, s, mine), a.ID) {
		t.Error("拿着别人的会话编号就把别人登出了")
	}
	if err := s.EndByToken(ctx, c); err != nil || len(liveIDs(t, s, mine)) != 2 {
		t.Errorf("登出一台：%v，剩 %v", err, liveIDs(t, s, mine))
	}
	lost, _ := mustCreate(t, s, mine)
	if next, _, _, err := s.Renew(ctx, lost); err != nil {
		t.Fatal(err)
	} else if err := s.EndByToken(ctx, lost); err != nil || len(liveIDs(t, s, mine)) != 2 {
		t.Errorf("回答丢了、拿换下的那张登出：%v，剩 %v", err, liveIDs(t, s, mine))
	} else if err := s.EndByToken(ctx, next); err != nil {
		t.Error(err)
	}
	if err := s.EndByToken(ctx, "never-issued"); err != nil {
		t.Errorf("没有这条会话也算成功：%v", err)
	}
	if n, err := s.RevokeOtherSessions(ctx, kernel.UserID(mine), b.ID); err != nil || n != 1 || !slices.Equal(liveIDs(t, s, mine), []string{b.ID}) {
		t.Errorf("登出其它：%d %v，剩 %v", n, err, liveIDs(t, s, mine))
	}
	if n, err := s.RevokeUserSessions(ctx, kernel.UserID(mine)); err != nil || n != 1 || len(liveIDs(t, s, mine)) != 0 {
		t.Errorf("全部踢掉：%d %v", n, err)
	}
	if !slices.Equal(liveIDs(t, s, stranger), []string{theirs.ID}) {
		t.Error("踢到别人了")
	}
	if _, err := s.RevokeUserSessions(ctx, ""); err == nil {
		t.Error("空编号要报错")
	}
}

// 登出所有人：只踢建立得早于那一刻的，超过一批也踢得完。用很早的时刻，碰不到别的用例的会话。
func TestRevokeSessionsCreatedBeforeIntegration(t *testing.T) {
	s, ids := people(t, 1)
	ctx := context.Background()
	long := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	insert := func(created time.Time) {
		id, _ := userid.New()
		if _, err := s.db.Exec(`INSERT INTO user_sessions (id, user_id, refresh_hash, created_at, last_active_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
			userid.UserID(id), userid.UserID(ids[0]), hashRefreshToken(id), created, created, time.Now().UTC().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	insert(long.Add(-time.Second))
	insert(long)
	// 条数可能更多：同一个库上另有一份这个测试在跑
	if n, err := s.RevokeSessionsCreatedBefore(ctx, long); err != nil || n < 1 || len(liveIDs(t, s, ids[0])) != 1 {
		t.Errorf("踢了 %d 条（%v），自己的剩 %d 条；期望剩 1 条", n, err, len(liveIDs(t, s, ids[0])))
	}
	// 建立时刻往下取整：这一秒里建的会话，登出所有人（推到下一秒）时一定踢得掉
	_, now := mustCreate(t, s, ids[0])
	if now.CreatedAt.Nanosecond() != 0 || now.CreatedAt.After(time.Now()) {
		t.Errorf("建立时刻 %v 应往下取整到秒", now.CreatedAt)
	}
}

// 每个请求问的「还算不算数」：会话结束、过期，账号停用、软删都不算；别人的编号对不上也不算。
func TestIsUsableIntegration(t *testing.T) {
	s, ids := people(t, 2)
	ctx := context.Background()
	usable := func(userID, sessionID string) bool {
		t.Helper()
		ok, err := s.IsUsable(ctx, userID, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	_, one := mustCreate(t, s, ids[0])
	if !usable(ids[0], one.ID) {
		t.Fatal("对照：刚建好的应当算数")
	}
	if usable(ids[1], one.ID) {
		t.Error("会话不是这个人的")
	}
	for label, change := range map[string][2]string{
		"停用": {"UPDATE users SET status = 3 WHERE id = ?", "UPDATE users SET status = 1 WHERE id = ?"},
		"软删": {"UPDATE users SET deleted_at = NOW() WHERE id = ?", "UPDATE users SET deleted_at = NULL WHERE id = ?"},
	} {
		if _, err := s.db.Exec(change[0], userid.UserID(ids[0])); err != nil {
			t.Fatal(err)
		}
		if usable(ids[0], one.ID) {
			t.Errorf("%s之后还算数", label)
		}
		if _, err := s.db.Exec(change[1], userid.UserID(ids[0])); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.End(ctx, ids[0], one.ID); err != nil {
		t.Fatal(err)
	}
	if usable(ids[0], one.ID) {
		t.Error("登出之后还算数")
	}
	broken, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.IsUsable(broken, ids[0], one.ID); err == nil {
		t.Error("查失败要报错，不能说成不算数")
	}
}

// 与别的事务撞上要重来，别的错误不重来，次数有限。
func TestRetryOnConflict(t *testing.T) {
	deadlock := fmt.Errorf("包了一层: %w", &mysql.MySQLError{Number: 1213})
	for label, tc := range map[string]struct {
		errs  []error
		calls int
		fails bool
	}{
		"死锁一次就好":    {[]error{deadlock, nil}, 2, false},
		"写冲突两次就好":   {[]error{&mysql.MySQLError{Number: 9007}, &mysql.MySQLError{Number: 8002}, nil}, 3, false},
		"一直死锁":      {[]error{deadlock, deadlock, deadlock, nil}, 3, true},
		"别的错误不重来":   {[]error{errors.New("断了"), nil}, 1, true},
		"别的数据库错误也是": {[]error{&mysql.MySQLError{Number: 1062}, nil}, 1, true},
	} {
		calls := 0
		_, err := retryOnConflict(func() (int, error) { calls++; return 0, tc.errs[calls-1] })
		if calls != tc.calls || (err != nil) != tc.fails {
			t.Errorf("%s：做了 %d 次、错误 %v", label, calls, err)
		}
	}
}

// 换一张续期令牌（不是续期）：新的能续，旧的只是不认识 —— ⛔ 不当成重放，否则另一个标签页拿它来一下，刚换好的也被踢掉。
// 给了认证时刻的记下，没给的不动；别的会话不受影响。
func TestRekeyIntegration(t *testing.T) {
	s, ids := people(t, 2)
	ctx := context.Background()
	signedIn := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	old, created, err := s.Create(ctx, Opening{UserID: ids[0], Origin: Origin{AuthenticatedAt: signedIn}})
	if err != nil {
		t.Fatal(err)
	}
	before, _, _, err := s.Renew(ctx, old) // 换过一张：更早的那张留着底
	if err != nil {
		t.Fatal(err)
	}
	_, bystander := mustCreate(t, s, ids[0])

	confirmed := time.Now().UTC()
	fresh, found, err := s.Rekey(ctx, ids[0], created.ID, confirmed)
	if err != nil || !found {
		t.Fatal(found, err)
	}
	for label, stale := range map[string]string{"刚换下的": before, "更早换下的": old} {
		if _, _, outcome, err := s.Renew(ctx, stale); outcome != RenewUnknown || err != nil {
			t.Errorf("%s那张又来了：%v %v，期望只是不认识", label, outcome, err)
		}
	}
	if got, live, err := s.Find(ctx, ids[0], created.ID); err != nil || !live || !got.AuthenticatedAt.Equal(confirmed.Truncate(time.Second)) || !got.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("%+v %v %v", got, live, err)
	}
	again, found, err := s.Rekey(ctx, ids[0], created.ID, time.Time{})
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if got, _, _ := s.Find(ctx, ids[0], created.ID); !got.AuthenticatedAt.Equal(confirmed.Truncate(time.Second)) {
		t.Errorf("没给认证时刻的动了它：%v", got.AuthenticatedAt)
	}
	if _, _, outcome, _ := s.Renew(ctx, fresh); outcome != RenewUnknown {
		t.Error("又换了一次之后，前一张还能用")
	}
	if _, renewed, outcome, err := s.Renew(ctx, again); outcome != Renewed || renewed.ID != created.ID || err != nil {
		t.Errorf("现在这张续不上：%v %v", outcome, err)
	}
	if got := liveIDs(t, s, ids[0]); len(got) != 2 || !slices.Contains(got, bystander.ID) {
		t.Errorf("还有效的会话 %v", got)
	}

	// 不是自己的、已经结束的、编的：换不了，也读不到
	if _, found, err := s.Rekey(ctx, ids[1], bystander.ID, confirmed); found || err != nil {
		t.Errorf("换了别人的：%v %v", found, err)
	}
	if err := s.End(ctx, ids[0], bystander.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{bystander.ID, ids[1], ""} {
		if _, found, err := s.Rekey(ctx, ids[0], id, confirmed); found || err != nil {
			t.Errorf("%q：%v %v", id, found, err)
		}
		if _, live, err := s.Find(ctx, ids[0], id); live || err != nil {
			t.Errorf("读 %q：%v %v", id, live, err)
		}
	}
	if _, live, _ := s.Find(ctx, ids[1], created.ID); live {
		t.Error("读到了别人的会话")
	}
}

// 过期很久的会话删掉；还有效的、刚结束的留着。登出的行跟着它原来的有效期走。
func TestPurgeExpiredIntegration(t *testing.T) {
	s, ids := people(t, 1)
	now := time.Now().UTC()
	kept := map[string]bool{}
	for label, c := range map[string]struct {
		expires time.Time
		revoked any
		keep    bool
	}{
		"还有效":         {now.Add(time.Hour), nil, true},
		"昨天过期":        {now.Add(-24 * time.Hour), nil, true},
		"过期 29 天":     {now.Add(-29 * 24 * time.Hour), nil, true},
		"过期 31 天":     {now.Add(-31 * 24 * time.Hour), nil, false},
		"刚登出":         {now.Add(29 * 24 * time.Hour), now, true},
		"登出很久，也过期很久了": {now.Add(-31 * 24 * time.Hour), now.Add(-50 * 24 * time.Hour), false},
	} {
		_, made, err := s.Create(context.Background(), Opening{UserID: ids[0], DeviceInfo: label})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec("UPDATE user_sessions SET expires_at = ?, revoked_at = ? WHERE id = ?", c.expires, c.revoked, userid.UserID(made.ID)); err != nil {
			t.Fatal(err)
		}
		kept[label] = c.keep
	}
	// 不看删了几条：别的包的测试也在同一个库上清，可能先一步删掉了
	if _, err := s.PurgeExpired(context.Background()); err != nil {
		t.Error(err)
	}
	var left []string
	if err := s.db.Select(&left, "SELECT device_info FROM user_sessions WHERE user_id = ?", userid.UserID(ids[0])); err != nil {
		t.Fatal(err)
	}
	for label, keep := range kept {
		if slices.Contains(left, label) != keep {
			t.Errorf("%s：该留下 = %v，实际相反", label, keep)
		}
	}
}
