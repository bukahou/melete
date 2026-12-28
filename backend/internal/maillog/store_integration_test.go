package maillog

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/letters"
	"github.com/bukahou/melete/backend/internal/mailer"
	"github.com/bukahou/melete/backend/internal/userid"
)

// createTable 从一份 SQL 文件里取出建表语句。
func createTable(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const begin = "CREATE TABLE IF NOT EXISTS mail_deliveries ("
	_, rest, found := strings.Cut(string(raw), begin)
	statement, _, ended := strings.Cut(rest, ";")
	if !found || !ended {
		t.Fatalf("%s 里没有这张表", path)
	}
	return begin + statement
}

// 新库照 schema.sql 建，已有的库照迁移加：两边是同一张表。
func TestMigrationMatchesSchema(t *testing.T) {
	if createTable(t, "../../../db/schema.sql") != createTable(t, "../../../db/migrations/2026-12-29-mail-deliveries.sql") {
		t.Error("两份建表语句不一样")
	}
}

// privateStore 在只有本用例看得到的同名临时表上：数得准、清得动，也不受别的包同时寄信、清理的影响。
func privateStore(t *testing.T) (s *Store, count func() int) {
	t.Helper()
	dsn := os.Getenv("MELETE_TEST_DSN")
	if dsn == "" {
		t.Skip("未设 MELETE_TEST_DSN，跳过")
	}
	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1) // 临时表只在建它的那条连接上
	db.SetConnMaxLifetime(0)
	statement := createTable(t, "../../../db/migrations/2026-12-29-mail-deliveries.sql")
	if _, err := db.Exec(strings.Replace(statement, "CREATE TABLE IF NOT EXISTS", "CREATE TEMPORARY TABLE", 1)); err != nil {
		t.Fatalf("建临时表: %v", err)
	}
	return NewStore(db), func() (n int) {
		if err := db.Get(&n, "SELECT COUNT(*) FROM mail_deliveries"); err != nil {
			t.Fatal(err)
		}
		return n
	}
}

func sample(failure mailer.Cause) mailer.Delivery {
	return mailer.Delivery{Letter: letters.KindOf(messages.Message{Notice: messages.NoticeEmailChanged}), Locale: "ja", Failure: failure}
}

func TestReportIntegration(t *testing.T) {
	s, _ := privateStore(t)
	present := s.now
	record := func(ago time.Duration, failure mailer.Cause) {
		t.Helper()
		s.now = func() time.Time { return present().Add(-ago) }
		if err := s.Record(context.Background(), sample(failure)); err != nil {
			t.Fatal(err)
		}
		s.now = present
	}
	record(8*24*time.Hour, mailer.CauseAuth) // 太早了，不算进近几天
	for i := range 6 {
		record(time.Duration(i+1)*time.Hour, mailer.CauseTimeout)
	}
	record(time.Minute, mailer.CauseRefused)
	record(3*time.Hour, "")
	got, err := s.Report(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Sent != 1 || got.Failed != 7 || got.LastSentAt.IsZero() || len(got.RecentFailures) != 5 {
		t.Errorf("%+v", got)
	}
	if newest := got.RecentFailures[0]; newest.Cause != "refused" || newest.Letter != "notice:email_changed" || newest.At.After(time.Now()) {
		t.Errorf("%+v", newest)
	}
}

// 太旧的删，新的留；超过上限的从旧的开始删。
func TestPurgeIntegration(t *testing.T) {
	s, count := privateStore(t)
	insert := func(n int, ago time.Duration) {
		t.Helper()
		for start := 0; start < n; start += 500 {
			var rows []map[string]any
			for i := start; i < min(start+500, n); i++ {
				id, err := userid.New()
				if err != nil {
					t.Fatal(err)
				}
				rows = append(rows, map[string]any{"letter": "code:register", "id": userid.UserID(id), "at": s.now().UTC().Add(-ago - time.Duration(i)*time.Second)})
			}
			if _, err := s.db.NamedExec(`INSERT INTO mail_deliveries (id, sent_at, letter, locale) VALUES (:id, :at, :letter, 'zh-CN')`, rows); err != nil {
				t.Fatal(err)
			}
		}
	}
	insert(1200, retention+time.Hour)
	insert(3, time.Hour)
	if n, err := s.PurgeExpired(context.Background()); err != nil || n != 1200 || count() != 3 {
		t.Errorf("删了 %d 行，留下 %d 行，%v", n, count(), err)
	}
	insert(maxRows+50, 2*time.Hour)
	if _, err := s.PurgeExpired(context.Background()); err != nil || count() != maxRows {
		t.Errorf("留下 %d 行，%v", count(), err)
	}
}
