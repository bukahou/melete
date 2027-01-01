package study

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/bukahou/melete/backend/internal/userid"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	_ "github.com/go-sql-driver/mysql"

	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/study/scheduler"
)

// 集成测试：作答 → 纠正 → 调度 → 落库，走真实事务。
//
// 需要一个可写的 MySQL —— 设 MELETE_TEST_DSN 才运行，⛔ 不要指向开发库或生产库：
// 它会建账号、写作答、写卡片。用一次性容器：
//
//	docker run -d --name melete-cardtest -e MYSQL_ROOT_PASSWORD=t \
//	  -e MYSQL_DATABASE=melete -p 13307:3306 mysql:8.0
//	mysql -h 127.0.0.1 -P 13307 -uroot -pt melete < db/schema.sql
//	MELETE_TEST_DSN='root:t@tcp(127.0.0.1:13307)/melete?parseTime=true&loc=UTC&time_zone=%27%2B00%3A00%27' \
//	  go test ./internal/study/ -run Integration -v
//
//	⛔ 多个包一起跑必须加 -p 1：
//	   各包的 fixture 都会 DELETE 全表，共用同一个库时并行会互相踩。
//	   （go test 默认按包并行，实测 study 与 question 一起跑必然有一个红。）
//	   go test -p 1 ./internal/... 才对。
func openTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("MELETE_TEST_DSN")
	if dsn == "" {
		t.Skip("未设 MELETE_TEST_DSN，跳过集成测试")
	}
	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		t.Fatalf("连接测试库: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// fixture 建一个题库、一道四选一的题、一条 ai_verdict 主张（正确答案 A）和一个账号。
//
// ⭐ 2026-09-07（阶段 6）改成【非破坏性】：造自己的数据、只删自己造的行。
//
// ⚠️ 它原本 `DELETE FROM card/attempt/answer_claim/choice/question/bank/account` ——
// 也就是【清空整个库】。后果是这个测试处在一种第三态：
// 设了 DSN 就清库、不设就 skip ⇒ **从来没有被执行过**。
// ⛔ 那既不是通过也不是失败，是从未运行 —— 与 cross-exam 005 在 geass-v3
// 发现的「契约测试有但从未带 DSN 跑过」同一种状态。
//
// ⭐ 改造的直接触发点是阶段 6 要 DROP account 表：不改的话它会从
// 「能跑但清库」变成「必定报表不存在」——⚠️ 性质变了但依然没人跑，
// 而那正是让一笔债永远看不见的方式。
func fixture(t *testing.T, db *sqlx.DB, stem string) (accountID userid.UserID, questionID int64, slug string) {
	t.Helper()
	ctx := context.Background()
	tag := fmt.Sprintf("it-%d", time.Now().UnixNano()%1e9)

	r, err := db.ExecContext(ctx,
		`INSERT INTO bank (slug,name,locale,kind) VALUES (?,?,'zh','custom')`, tag, tag)
	if err != nil {
		t.Fatalf("建题库: %v", err)
	}
	bankID, _ := r.LastInsertId()
	slug = tag
	t.Cleanup(func() {
		// ⛔ 只删自己造的：按 bank_id 逐级清掉，⛔ 不碰任何别的行。
		_, _ = db.Exec(`DELETE c FROM card c JOIN question q ON q.id=c.question_id WHERE q.bank_id=?`, bankID)
		_, _ = db.Exec(`DELETE a FROM attempt a JOIN question q ON q.id=a.question_id WHERE q.bank_id=?`, bankID)
		_, _ = db.Exec(`DELETE x FROM answer_claim x JOIN question q ON q.id=x.question_id WHERE q.bank_id=?`, bankID)
		_, _ = db.Exec(`DELETE c FROM choice c JOIN question q ON q.id=c.question_id WHERE q.bank_id=?`, bankID)
		_, _ = db.Exec(`DELETE FROM question WHERE bank_id=?`, bankID)
		_, _ = db.Exec(`DELETE FROM bank WHERE id=?`, bankID)
	})

	r, err = db.ExecContext(ctx,
		`INSERT INTO question (bank_id,external_no,stem,kind,pick_count) VALUES (?,1,?,'single',1)`,
		bankID, stem)
	if err != nil {
		t.Fatal(err)
	}
	questionID, _ = r.LastInsertId()

	for _, l := range []string{"A", "B", "C", "D"} {
		if _, err := db.ExecContext(ctx,
			`INSERT INTO choice (question_id,label,body) VALUES (?,?,?)`, questionID, l, "选项"+l); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO answer_claim (question_id,source,answer) VALUES (?,'ai_verdict','A')`, questionID); err != nil {
		t.Fatal(err)
	}
	accountID = mkUser(t, db, fmt.Sprintf("t-%d", time.Now().UnixNano()%1e9))
	return accountID, questionID, slug
}

func readCard(t *testing.T, db *sqlx.DB, acct userid.UserID, q int64) cardRow {
	t.Helper()
	var row cardRow
	err := db.Get(&row, `SELECT state,due,stability,difficulty,reps,lapses,last_review
	                     FROM card WHERE user_id=? AND question_id=?`, acct, q)
	if err != nil {
		t.Fatalf("读卡片: %v", err)
	}
	return row
}

func TestRecordAttemptIntegration(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	// 1000 字的题面 → 按 200 字/分，读完至少 5 分钟
	stem := ""
	for len(([]rune(stem))) < 1000 {
		stem += "题面文字"
	}
	acct, qid, slug := fixture(t, db, stem)
	svc := NewService(db, question.NewMySQLRepository(db))

	t.Run("诚实答错 → 卡片进入 relearning/learning，reps=1", func(t *testing.T) {
		res, err := svc.RecordAttempt(ctx, Attempt{
			AccountID: acct, QuestionID: qid, Chosen: "B", Rating: ratingPtr(scheduler.RatingAgain),
			DurationMs: ptr(600_000),
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.Correct {
			t.Errorf("选了 B 而答案是 A，不该判对")
		}
		if res.Correction.Adjusted() {
			t.Errorf("诚实作答不该被纠正，却给了 %v", res.Correction.Reasons)
		}
		c := readCard(t, db, acct, qid)
		if c.Reps != 1 {
			t.Errorf("reps = %d，期望 1", c.Reps)
		}
		t.Logf("卡片: state=%v due=%s reps=%d", scheduler.State(c.State), c.Due.Format(time.RFC3339), c.Reps)
	})

	t.Run("⭐ 嘴硬：答错却按「掌握」→ 有效评分被压到 1 且理由入库可见", func(t *testing.T) {
		res, err := svc.RecordAttempt(ctx, Attempt{
			AccountID: acct, QuestionID: qid, Chosen: "C", Rating: ratingPtr(scheduler.RatingGood),
			DurationMs: ptr(600_000),
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.Correction.Effective != scheduler.RatingAgain {
			t.Errorf("有效评分 = %d，期望 1", res.Correction.Effective)
		}
		if res.Correction.Raw != scheduler.RatingGood {
			t.Errorf("⛔ Raw 被改了：%d", res.Correction.Raw)
		}
		// attempt 表里存的必须是用户按的那个键，不是纠正后的
		// ⚠️ 按本次作答的 id 读：「全表最新一行」在几个包并行跑时会读到别的测试刚写的记录
		var stored int
		if err := db.Get(&stored,
			`SELECT rating FROM attempt WHERE id=?`, res.AttemptID); err != nil {
			t.Fatal(err)
		}
		if stored != scheduler.RatingGood {
			t.Errorf("⛔ attempt.rating = %d —— 落库的必须是原始自评（3），纠正只影响调度", stored)
		}
		t.Logf("纠正理由: %v", res.Correction.Reasons)
	})

	t.Run("用时读不完题面 → 答对也压到 2", func(t *testing.T) {
		res, err := svc.RecordAttempt(ctx, Attempt{
			AccountID: acct, QuestionID: qid, Chosen: "A", Rating: ratingPtr(scheduler.RatingEasy),
			DurationMs: ptr(3_000), // 3 秒读 1000 字？
		})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Correct {
			t.Fatalf("选了 A 应判对")
		}
		if res.Correction.Effective != scheduler.RatingHard {
			t.Errorf("有效评分 = %d，期望 2（理由 %v）", res.Correction.Effective, res.Correction.Reasons)
		}
		t.Logf("纠正理由: %v", res.Correction.Reasons)
	})

	t.Run("同一张卡反复作答只有一行，reps 递增", func(t *testing.T) {
		var n int
		if err := db.Get(&n, `SELECT COUNT(*) FROM card WHERE user_id=? AND question_id=?`, acct, qid); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("卡片行数 = %d，期望 1（主键应当去重）", n)
		}
		c := readCard(t, db, acct, qid)
		if c.Reps != 3 {
			t.Errorf("reps = %d，期望 3（前面做了三次）", c.Reps)
		}
		if !c.LastReview.Valid {
			t.Errorf("last_review 仍为 NULL —— 复习过就该有值")
		}
	})

	// ⚠️ 2026-09-07：这两条断言原本写成 len(sum)==1 && sum[0]，
	// 那是【清库测试】的遗产 —— 库里只有一个题库时下标 0 当然是自己那个。
	// 改成非破坏性之后库里有真实题库，⛔ 下标不再有意义。
	// ⭐ 按自己的 slug 定位，顺带让断言表达的东西更准确：
	//   要断言的从来不是「全库只有一个题库」，而是「我这个题库的数字对」。
	mine := func(t *testing.T) DueSummary {
		t.Helper()
		sum, err := svc.LoadDueSummary(ctx, acct)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range sum {
			if r.BankSlug == slug {
				return r
			}
		}
		t.Fatalf("汇总里找不到本测试的题库 %q（共 %d 个题库）", slug, len(sum))
		return DueSummary{}
	}

	t.Run("到期统计：这题刚做完不该算到期", func(t *testing.T) {
		r := mine(t)
		t.Logf("题库 %s: 到期 %d，没做过 %d", r.BankSlug, r.Due, r.Unseen)
		if r.Unseen != 0 {
			t.Errorf("唯一那道题已做过，unseen 应为 0，实际 %d", r.Unseen)
		}
		if r.Due != 0 {
			t.Errorf("刚做完不该算到期，实际 %d", r.Due)
		}
	})

	t.Run("把 due 拨到过去 → 该题变成到期", func(t *testing.T) {
		if _, err := db.Exec(`UPDATE card SET due = UTC_TIMESTAMP() - INTERVAL 1 DAY
		                      WHERE user_id=? AND question_id=?`, acct, qid); err != nil {
			t.Fatal(err)
		}
		if r := mine(t); r.Due != 1 {
			t.Errorf("到期数 = %d，期望 1", r.Due)
		}
	})
}

// 无参考答案的题（题库里有 6 道）：correct 恒为 false，⛔ 不得据此判嘴硬。
func TestNoReferenceNotJudgedAsLyingIntegration(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	acct, qid, _ := fixture(t, db, "短题面")
	if _, err := db.Exec(`DELETE FROM answer_claim WHERE question_id=?`, qid); err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, question.NewMySQLRepository(db))

	res, err := svc.RecordAttempt(ctx, Attempt{
		AccountID: acct, QuestionID: qid, Chosen: "A", Rating: ratingPtr(scheduler.RatingEasy),
		DurationMs: ptr(600_000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Reference != nil {
		t.Fatalf("这题不该有参考答案")
	}
	if res.Correction.Adjusted() {
		t.Errorf("⛔ 判不了对错的题被当成嘴硬纠正了：%v", res.Correction.Reasons)
	}
	if res.Correction.Effective != scheduler.RatingEasy {
		t.Errorf("有效评分 = %d，期望原样 4", res.Correction.Effective)
	}
}

// ⭐⭐ 纠正必须真的作用到【调度】上，不能只体现在返回值里。
//
// ⚠️ 这条是补上来的：第一版测试只断言 res.Correction.Effective 的数值，
// 于是把 `s.sched.Next(card, correction.Effective, ...)` 改成
// `s.sched.Next(card, a.Rating, ...)`（纠正完全失效）测试照样全绿 ——
// 而那一行是整个功能的全部意义。2026-09-04 变异测试实测过。
func TestCorrectionActuallyDrivesSchedulingIntegration(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	acct, qid, _ := fixture(t, db, "短题面")
	svc := NewService(db, question.NewMySQLRepository(db))

	// 答错（答案是 A，选 C）却按「掌握」—— 嘴硬
	if _, err := svc.RecordAttempt(ctx, Attempt{
		AccountID: acct, QuestionID: qid, Chosen: "C", Rating: ratingPtr(scheduler.RatingGood),
		DurationMs: ptr(600_000),
	}); err != nil {
		t.Fatal(err)
	}
	got := readCard(t, db, acct, qid)

	// 拿同一个调度器算出「按 Again 排」和「按 Good 排」两种结果，看库里到底是哪一种
	sch := scheduler.New()
	fresh := scheduler.NewCard()
	asAgain := sch.Next(fresh, scheduler.RatingAgain, time.Now().UTC())
	asGood := sch.Next(fresh, scheduler.RatingGood, time.Now().UTC())

	t.Logf("库里     S=%.4f", got.Stability)
	t.Logf("按 Again S=%.4f   按 Good S=%.4f", asAgain.Stability, asGood.Stability)

	// ⚠️ 先确认这个维度分得开。第一版拿 state 比，而新卡按 Again 和按 Good
	// 都进 learning —— 断言恒成立，等于没断言。守卫必须在断言之前。
	if asAgain.Stability == asGood.Stability {
		t.Fatal("这个测试失去了鉴别力：两种评分给出了同一个稳定性，换个断言维度")
	}
	if got.Stability != asAgain.Stability {
		t.Errorf("⛔ 卡片是按【原始评分】排的（S=%.4f，Again 应为 %.4f、Good 是 %.4f）"+
			" —— 纠正没有作用到调度上", got.Stability, asAgain.Stability, asGood.Stability)
	}
}

// LoadProgress 的 dueCount —— 首页那个「该复习 N 题」的数据来源。
//
// ⚠️ 这条是补上来的：加 due_count 那次只验了编译。多出来的占位符绑错位置
// 不会报错，只会让数字莫名其妙 —— 而首页上一个错的数字没人看得出它是错的。
func TestLoadProgressDueCountIntegration(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	acct, qid, slug := fixture(t, db, "短题面")
	svc := NewService(db, question.NewMySQLRepository(db))

	// ⚠️ 同时断言【其它字段】。LoadProgress 有 4 个占位符，
	// 只断言 dueCount 的话，占位符整体错位（把 slug 绑到 LatestAttempts 的
	// user_id 上）会让 seen/correct/wrong 全变 0 而 dueCount 恰好还对 ——
	// 2026-09-04 变异测试实测：那个变异在只查 dueCount 的版本下完全不红。
	must := func(wantDue, wantSeen int, when string) {
		t.Helper()
		p, err := svc.LoadProgress(ctx, acct, slug)
		if err != nil {
			t.Fatal(err)
		}
		if p.DueCount != wantDue {
			t.Errorf("%s：dueCount = %d，期望 %d", when, p.DueCount, wantDue)
		}
		if p.SeenCount != wantSeen {
			t.Errorf("%s：seenCount = %d，期望 %d（占位符错位会打乱这一组）",
				when, p.SeenCount, wantSeen)
		}
		if p.QuestionCount != 1 {
			t.Errorf("%s：questionCount = %d，期望 1（本题库只有一道题）",
				when, p.QuestionCount)
		}
	}

	// ⚠️ 另建一个题库并给它一张到期卡片：统计必须按题库隔离。
	// 没有第二个题库，「漏掉 bank_id 条件」这个缺陷测不出来 ——
	// 单题库时期所有跨题库缺陷都是隐形的（首页 500 那次就是这么来的）。
	otherTag := fmt.Sprintf("t-other-%d", time.Now().UnixNano()%1e9)
	rb, err := db.Exec(`INSERT INTO bank (slug,name,locale,kind) VALUES (?,?,'zh','cert')`, otherTag, otherTag)
	if err != nil {
		t.Fatal(err)
	}
	otherBank, _ := rb.LastInsertId()
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE c FROM card c JOIN question q ON q.id=c.question_id WHERE q.bank_id=?`, otherBank)
		_, _ = db.Exec(`DELETE FROM question WHERE bank_id=?`, otherBank)
		_, _ = db.Exec(`DELETE FROM bank WHERE id=?`, otherBank)
	})
	rq, err := db.Exec(`INSERT INTO question (bank_id,external_no,stem,kind,pick_count)
	                    VALUES (?,1,'别的题','single',1)`, otherBank)
	if err != nil {
		t.Fatal(err)
	}
	otherQ, _ := rq.LastInsertId()
	if _, err := db.Exec(`
		INSERT INTO card (user_id,question_id,state,due,stability,difficulty,reps,lapses)
		VALUES (?,?,2, UTC_TIMESTAMP() - INTERVAL 5 DAY, 1,5,1,0)`, acct, otherQ); err != nil {
		t.Fatal(err)
	}

	must(0, 0, "还没做过任何题（另一个题库那张到期卡片不得计入）")

	if _, err := svc.RecordAttempt(ctx, Attempt{
		AccountID: acct, QuestionID: qid, Chosen: "A", Rating: ratingPtr(scheduler.RatingGood),
		DurationMs: ptr(600_000),
	}); err != nil {
		t.Fatal(err)
	}
	must(0, 1, "刚做完，下次到期在未来")

	if _, err := db.Exec(`UPDATE card SET due = UTC_TIMESTAMP() - INTERVAL 1 DAY
	                      WHERE user_id=? AND question_id=?`, acct, qid); err != nil {
		t.Fatal(err)
	}
	must(1, 1, "把 due 拨到过去")

	// ⛔ 别人的到期卡片不得计入我的数字
	other := mkUser(t, db, fmt.Sprintf("other-%d", time.Now().UnixNano()%1e9))
	if _, err := db.Exec(`
		INSERT INTO card (user_id,question_id,state,due,stability,difficulty,reps,lapses)
		VALUES (?,?,2, UTC_TIMESTAMP() - INTERVAL 9 DAY, 1,5,1,0)`, other, qid); err != nil {
		t.Fatal(err)
	}
	must(1, 1, "别人也有一张到期卡片")
}

func ptr(v int) *int { return &v }

var _ = sql.ErrNoRows

// mkUser 建一个测试账号，返回 canonical UUID。
//
// ⚠️ 2026-09-07 起账号在 users 表、id 是 BINARY(16) 的 UUIDv7 ——
// ⛔ 不再有自增 id 可以从 LastInsertId 拿。
func mkUser(t *testing.T, db *sqlx.DB, name string) userid.UserID {
	t.Helper()
	id, err := userid.New()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := userid.Encode(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (id,username,status,created_at,updated_at,display_name)
	                      VALUES (?,?,1,UTC_TIMESTAMP(),UTC_TIMESTAMP(),?)`, bin, name, name); err != nil {
		t.Fatal(err)
	}
	// ⛔ 只删自己造的这一个账号及其数据。
	// ⚠️ 少了这段就是上一版留下 6 个僵尸用户的原因 —— 而那正是
	// 「非破坏性」被说成做到了、其实只做了一半的样子。
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM card WHERE user_id=?`, bin)
		_, _ = db.Exec(`DELETE FROM attempt WHERE user_id=?`, bin)
		_, _ = db.Exec(`DELETE FROM user_sessions WHERE user_id=?`, bin)
		_, _ = db.Exec(`DELETE FROM users WHERE id=?`, bin)
	})
	return userid.UserID(id)
}

// ratingPtr 把自评包成指针 —— 2026-09-08 起 Attempt.Rating 可为 nil
// （揭晓即记录，自评可选）。测试固件里给的都是「确实评了分」的场景。
func ratingPtr(r int) *int { return &r }

// TestUnratedAttemptPersistsIntegration 锁住两次行为变更：
//
// ① 2026-09-08：**答完不评分，作答也必须落库**。
//
//	⚠️ 对应一次真实的数据缺失：一个用户连续多天在用，attempt 表一条都没有 ——
//	她答完直接翻页、从不点自评，而当时「保存」整个挂在自评那个动作上。
//
// ② 2026-10-08（P9 #15 #16）：界面去掉自评，FSRS 搁置但算法保留 ⇒
//
//	**不评分也按对错代打分并排卡片**（答对 Good、答错 Again），后台继续积累。
//	⚠️ 这条推翻了①时写下的「未评分不排卡片」—— 那时自评还在界面上，
//	不排是为了不制造假信号；现在自评不存在了，不排就等于永远断了 FSRS 的输入。
//	⭐ 但代打的分【不写进 attempt.rating】：那一列是用户自己的评价，用户确实没评。
func TestUnratedAttemptPersistsIntegration(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	acct, qid, _ := fixture(t, db, "不评分也要记录")
	svc := NewService(db, question.NewMySQLRepository(db))

	res, err := svc.RecordAttempt(ctx, Attempt{
		AccountID: acct, QuestionID: qid, Chosen: "A", Rating: nil,
	})
	if err != nil {
		t.Fatalf("记录未评分的作答: %v", err)
	}
	if res.AttemptID == 0 {
		t.Error("⛔ 未返回 AttemptID")
	}
	if !res.Correct {
		t.Error("⛔ 选了 A（参考答案 A）却判为错")
	}
	if !res.Scheduled {
		t.Error("⛔ 判得了对错却没排卡片 —— 去掉自评后 FSRS 就再也收不到输入")
	}

	// 落库了吗，且 rating 确实是 NULL（代打分没有冒充用户的评价）
	var got struct {
		ID     int64 `db:"id"`
		Rating *int  `db:"rating"`
	}
	if err := db.GetContext(ctx, &got,
		`SELECT id, rating FROM attempt WHERE user_id=? AND question_id=?`, acct, qid); err != nil {
		t.Fatalf("⛔ 未评分的作答没有落库 —— 这正是 9/8 那次数据缺失的形状: %v", err)
	}
	if got.ID != res.AttemptID {
		t.Errorf("⛔ 返回的 AttemptID=%d 与库中 id=%d 不符", res.AttemptID, got.ID)
	}
	if got.Rating != nil {
		t.Errorf("⛔ attempt.rating 应为 NULL（用户没评），实为 %d —— 代打分冒充了用户的评价", *got.Rating)
	}
	if c := readCard(t, db, acct, qid); c.Reps != 1 {
		t.Errorf("⛔ 代打分后 reps=%d，应为 1", c.Reps)
	}

	t.Run("答错 → 代打 Again，同样排卡片", func(t *testing.T) {
		acct2 := mkUser(t, db, fmt.Sprintf("wrong-%d", time.Now().UnixNano()%1e9))
		r, err := svc.RecordAttempt(ctx, Attempt{AccountID: acct2, QuestionID: qid, Chosen: "B"})
		if err != nil {
			t.Fatal(err)
		}
		if r.Correct || !r.Scheduled {
			t.Errorf("⛔ 选 B 应判错且排卡片，实为 correct=%v scheduled=%v", r.Correct, r.Scheduled)
		}
		if c := readCard(t, db, acct2, qid); c.Reps != 1 {
			t.Errorf("⛔ reps=%d，应为 1", c.Reps)
		}
	})

	t.Run("⛔ 判不了对错的题不排卡片 —— 没有信号就不制造信号", func(t *testing.T) {
		acct3, qid3, _ := fixture(t, db, "没有参考答案")
		if _, err := db.Exec(`DELETE FROM answer_claim WHERE question_id=?`, qid3); err != nil {
			t.Fatal(err)
		}
		r, err := svc.RecordAttempt(ctx, Attempt{AccountID: acct3, QuestionID: qid3, Chosen: "A"})
		if err != nil {
			t.Fatal(err)
		}
		if r.Scheduled {
			t.Error("⛔ 无参考答案却排了卡片 —— 代打分的前提是判得了对错")
		}
		var n int
		if err := db.GetContext(ctx, &n, `SELECT COUNT(*) FROM card WHERE user_id=? AND question_id=?`, acct3, qid3); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("⛔ 无参考答案却有 %d 张卡片", n)
		}
	})

	t.Run("补自评 → 只记录评价，⛔ 不再推进卡片", func(t *testing.T) {
		rated, err := svc.RateAttempt(ctx, acct, res.AttemptID, scheduler.RatingGood)
		if err != nil {
			t.Fatalf("补自评: %v", err)
		}
		if rated.Scheduled {
			t.Error("⛔ 补自评又推进了卡片 —— 卡片在记录时已推进过，同一次作答会被算两遍")
		}
		// ⭐ 关键一：是 UPDATE 不是 INSERT
		var n int
		if err := db.GetContext(ctx, &n,
			`SELECT COUNT(*) FROM attempt WHERE user_id=? AND question_id=?`, acct, qid); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("⛔ 补自评后作答记录变成 %d 条，应仍为 1 条", n)
		}
		var r *int
		if err := db.GetContext(ctx, &r, `SELECT rating FROM attempt WHERE id=?`, res.AttemptID); err != nil {
			t.Fatal(err)
		}
		if r == nil || *r != scheduler.RatingGood {
			t.Errorf("⛔ rating 未被补上: %v", r)
		}
		// ⭐ 关键二：卡片仍只走了一步
		if c := readCard(t, db, acct, qid); c.Reps != 1 {
			t.Errorf("⛔ 补自评后 reps=%d，应仍为 1 —— FSRS 被同一次作答推进了两次", c.Reps)
		}
	})

	t.Run("⛔ 改不到别人的作答", func(t *testing.T) {
		other := mkUser(t, db, fmt.Sprintf("other-%d", time.Now().UnixNano()%1e9))
		_, err := svc.RateAttempt(ctx, other, res.AttemptID, scheduler.RatingEasy)
		if !errors.Is(err, ErrAttemptNotFound) {
			t.Errorf("⛔ 别人的账号竟能给这条作答评分，err=%v —— 归属校验失效", err)
		}
		// 阳性对照：本人仍然改得动，证明上面的失败不是「这条记录本身有问题」
		if _, err := svc.RateAttempt(ctx, acct, res.AttemptID, scheduler.RatingEasy); err != nil {
			t.Errorf("阳性对照失败：本人补自评应当成功，err=%v", err)
		}
	})
}
