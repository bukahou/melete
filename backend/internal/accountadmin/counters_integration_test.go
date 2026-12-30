package accountadmin

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 键里什么都可能有：不成样子的字节、别的标记。对得上人的对上，对不上的不当成谁，也不报错。
func TestAccountCountersIntegration(t *testing.T) {
	dsn := os.Getenv("MELETE_TEST_DSN")
	if dsn == "" {
		t.Skip("未设 MELETE_TEST_DSN，跳过")
	}
	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tag, now := fmt.Sprintf("cnt%d", time.Now().UnixNano()), time.Now().UTC().Truncate(time.Second)
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM idp_local_counters WHERE counter_key LIKE ?", "%"+tag+"%")
		_, _ = db.Exec("DELETE FROM users WHERE username LIKE ?", tag+"%")
	})
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	add := func(name string, kind int, email string, verified bool) userid.UserID {
		t.Helper()
		id, err := userid.New()
		if err != nil {
			t.Fatal(err)
		}
		exec("INSERT INTO users (id, username, kind, status, created_at, updated_at, email, email_verified) VALUES (?, ?, ?, 1, ?, ?, ?, ?)",
			userid.UserID(id), tag+name, kind, now, now, email, verified)
		return userid.UserID(id)
	}
	local := add("-local", account.KindLocal, tag+"-ok@example.test", true)
	add("-unsure", account.KindLocal, tag+"-unsure@example.test", false)
	add("-google", account.KindThirdParty, "", false)

	const threshold = 10
	want := map[string]userid.UserID{
		tag + "-ok@example.test": local, "\x00fold:" + tag + "-ok@example.test": local, tag + "-OK@example.test": local,
		tag + "-local":               "", // 内部的用户名登录不了，拿它连着试的锁不住谁
		tag + "-unsure@example.test": "", // 没验证过的邮箱登录不了，不算他的
		tag + "-google":              "", // 第三方账号不能用密码登录
		tag + "\xff\xfe\x80":         "", // 不是合法的文字
		tag + "' OR 1=1 --":          "",
	}
	seed := func(key string, failures int, at time.Time) {
		exec("INSERT INTO idp_local_counters (dimension, counter_key, fail_count, first_fail_at, decay_from) VALUES ('account', ?, ?, ?, ?)",
			[]byte(key), failures, at.Unix(), at.Unix())
	}
	for key := range want {
		seed(key, threshold, now)
	}
	seed("\x00device:"+tag, 20, now) // 一台设备，不是人
	seed("\x00user:"+tag, 20, now)   // 没有邮箱的账号，登录不了
	seed("\x00sha256:"+tag, 20, now) // 认不出是谁
	seed(tag+"-few", threshold-1, now)
	seed(tag+"-old", 20, now.Add(-2*time.Hour))

	store, filter := NewCounterStore(db), CounterFilter{MinFailures: threshold, Since: now.Add(-time.Hour)}
	got, err := store.AccountCounters(context.Background(), filter, "")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, c := range got {
		owner, mine := want[c.Key]
		if !mine {
			if strings.Contains(c.Key, tag) {
				t.Errorf("不该读到 %q", c.Key)
			}
			continue // 别的包的测试同时在用这张表
		}
		seen++
		if (c.Owner == nil) != (owner == "") || c.Owner != nil && (c.Owner.ID != owner || (c.Owner.Username != tag+"-local" || c.Owner.Email != tag+"-ok@example.test")) {
			t.Errorf("%q 对上了 %+v，期望 %q", c.Key, c.Owner, owner)
		}
		if c.State.Count != threshold || !c.State.DecayFrom.Equal(now) {
			t.Errorf("%q：%+v", c.Key, c.State)
		}
	}
	if seen != len(want) {
		t.Errorf("读到 %d 条，期望 %d 条", seen, len(want))
	}
	if his, err := store.AccountCounters(context.Background(), filter, local); err != nil || len(his) != 3 {
		t.Errorf("他名下 %d 条，期望 3 条，%v", len(his), err)
	}
}
