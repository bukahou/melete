package question

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/currency"
	"github.com/bukahou/melete/backend/internal/userid"
)

var ErrNotFound = errors.New("question not found")

// Repository 是题目数据的读取契约。
type Repository interface {
	ListQuestions(ctx context.Context, bankID int64, f ListFilter) (*Page, error)
	// FindQuestionByID 的 locale 空串 = 只要源语言，⛔ 不查 i18n 表。
	FindQuestionByID(ctx context.Context, id int64, locale string) (*Detail, error)
	// LoadReference 只取参考答案（study 域判对错用的窄路径，避免拉全量详情）。
	LoadReference(ctx context.Context, questionID int64) (*Reference, error)
	// LoadTextLength 只取题面字数（题干 + 全部选项）。
	// study 域用它判断「这个用时根本读不完题面」，同样是窄路径 —— 不拉正文。
	LoadTextLength(ctx context.Context, questionID int64) (int, error)
	// ListStatuses 返回整个集合里每道题做得怎样，顺序与 ListQuestions 完全一致；不取题干，所以不分页。
	ListStatuses(ctx context.Context, bankID int64, f ListFilter) ([]Status, error)
	// ListMembers 返回整个集合的题，顺序与 ListQuestions 完全一致，只带 id 与是否停用。
	ListMembers(ctx context.Context, bankID int64, f ListFilter) ([]Member, error)
	// SummarizeAnswers 统计这些题里该账号做过几道、最近一次答对几道、答错几道。Total 由调用方填。
	SummarizeAnswers(ctx context.Context, account userid.UserID, ids []int64) (SetSummary, error)
}

type mysqlRepository struct{ db *sqlx.DB }

func NewMySQLRepository(db *sqlx.DB) Repository { return &mysqlRepository{db: db} }

// contestedExpr 判定「题库标注与社区投票不一致」。
// 放在 SQL 里而非应用层，是因为它要参与 WHERE 过滤和分页计数。
const contestedExpr = `EXISTS(
	SELECT 1 FROM answer_claim bl
	JOIN answer_claim cv
	  ON cv.question_id = bl.question_id AND cv.source = 'community_vote'
	WHERE bl.question_id = q.id AND bl.source = 'bank_label' AND bl.answer <> cv.answer
)`

const enrichedExpr = `EXISTS(SELECT 1 FROM explanation e WHERE e.question_id = q.id)`

// LatestAttempts 是一个账号每道题最近一次的作答，一题一行。占位符一个：账号。
//
// 「最近一次」的规则只写在这里（study 包的统计也用它）：按作答时间，同一秒内再按 id。
// ⛔ 不按 id 找最大的：TiDB 的各节点各领一段自增 id，后写的那条 id 可能更小 —— 刚做对的题会一直挂在错题里。
// 一条查询取完，⛔ 不逐题查：逐题的相关子查询在一千来题的题库上要几秒。
//
// 每题只看最近一次，是因为把历次作答全算进去的话，反复重做同一道错题会让正确率越刷越低。
const LatestAttempts = `SELECT question_id, correct, rating, created_at FROM (
	SELECT a.question_id, a.correct, a.rating, a.created_at,
	       ROW_NUMBER() OVER (PARTITION BY a.question_id ORDER BY a.created_at DESC, a.id DESC) AS recency
	FROM attempt a WHERE a.user_id = ?) ranked WHERE ranked.recency = 1`

// lastCorrectExpr 是一页题目上的「上次对错」，规则同 LatestAttempts。一页只有几十题，逐题查比整个账号取一遍便宜。
const lastCorrectExpr = `(SELECT a.correct FROM attempt a
	WHERE a.user_id = ? AND a.question_id = q.id
	ORDER BY a.created_at DESC, a.id DESC LIMIT 1)`

// dueExpr 判定「这道题已到期」。UTC_TIMESTAMP() 而非 NOW()：
// card.due 按 UTC 存（2026-09-03 时区迁移后全库统一），NOW() 取的是会话时区。
const dueExpr = `EXISTS (SELECT 1 FROM card c
	WHERE c.user_id = ? AND c.question_id = q.id AND c.due <= UTC_TIMESTAMP())`

// dueOrderExpr 让复习队列按【到期时间】排，最该复习的排在最前。
// 其余模式按原题号排 —— 那是浏览列表，「第 N 题」要可预期；
// 复习队列不是浏览列表，按题号排等于把最危险的题排到最后。
const dueOrderExpr = `(SELECT c.due FROM card c
	WHERE c.user_id = ? AND c.question_id = q.id)`

// canonicalTag 一个标签现在算哪个：并进别的考点的（另一个叫法）指到那一个，其余是它自己。
const canonicalTag = "COALESCE(t0.merged_into, t0.id)"

// buildFilter 拼出 WHERE 子句与参数。
// 多个标签取**交集**（同时命中全部标签）：一个标签一个 EXISTS。
//
// ⚠️ 交集 ⛔ 不得改成「外层 JOIN question_tag + GROUP BY q.id HAVING」：外层一旦 GROUP BY，
// SELECT 里每一列都要能由 q.id 推出。TiDB 推不过 LEFT JOIN question_i18n（qi.stem），
// only_full_group_by 下整条查询报错。列表 / 计数 / id 集合三条查询共用同一个 WHERE，都不带分组。
//
// 标签 id 可能是并进别的考点之前的那个（旧地址、客户端存着的出处），都先换成现在的（canonicalTag）。
func buildFilter(bankID int64, f ListFilter) (where string, args []any) {
	conds := []string{"q.bank_id = ?"}
	args = append(args, bankID)
	if !f.WithRetired && !f.admits(true) {
		conds = append(conds, currency.Counted("q"))
	}

	for _, id := range f.TagIDs {
		conds = append(conds, "EXISTS (SELECT 1 FROM question_tag qt WHERE qt.question_id = q.id AND qt.tag_id IN (SELECT "+canonicalTag+" FROM tag t0 WHERE t0.id = ?))")
		args = append(args, id)
	}
	if f.OnlyContested {
		conds = append(conds, contestedExpr)
	}
	if f.OnlyEnriched {
		conds = append(conds, enrichedExpr)
	}
	if f.Session != nil {
		conds = append(conds, "q.session = ?")
		args = append(args, *f.Session)
	}
	if f.NoFrom > 0 {
		conds = append(conds, "q.external_no >= ?")
		args = append(args, f.NoFrom)
	}
	if f.NoTo > 0 {
		conds = append(conds, "q.external_no <= ?")
		args = append(args, f.NoTo)
	}
	for _, anyOf := range [][]int64{f.AnyTagIDs, f.WithinTagIDs} {
		if len(anyOf) == 0 {
			continue
		}
		// 并集用 EXISTS 而不是 JOIN：JOIN 会让命中两个标签的题出现两次，分页与计数都会错。
		conds = append(conds, "EXISTS (SELECT 1 FROM question_tag qa WHERE qa.question_id = q.id AND qa.tag_id IN (SELECT "+canonicalTag+" FROM tag t0 WHERE t0.id IN (?"+
			strings.Repeat(",?", len(anyOf)-1)+")))")
		for _, id := range anyOf {
			args = append(args, id)
		}
	}
	if f.TermID > 0 {
		conds = append(conds, "q.id IN (SELECT tq.question_id FROM term_question tq WHERE tq.term_id = ?)")
		args = append(args, f.TermID)
	}
	if f.OnlyBookmarked {
		conds = append(conds, "EXISTS (SELECT 1 FROM bookmark bm WHERE bm.user_id = ? AND bm.question_id = q.id)")
		args = append(args, f.AccountID)
	}
	if f.RetiredItem != "" {
		conds = append(conds, currency.InRetiredItem("q"))
		args = append(args, bankID, f.RetiredItem)
	}
	if f.LessonKey != "" {
		conds = append(conds, `q.id IN (SELECT lq.question_id FROM lesson_question lq JOIN lesson l ON l.id = lq.lesson_id
			WHERE l.bank_id = ? AND l.lesson_key = ? AND lq.is_main = 1)`)
		args = append(args, bankID, f.LessonKey)
	}
	if f.FeaturedOnly {
		conds = append(conds, "q.featured = 1")
	}
	switch f.Mode {
	case "wrong":
		conds = append(conds, "q.id IN (SELECT last.question_id FROM ("+LatestAttempts+") last WHERE last.correct = 0)")
		args = append(args, f.AccountID)
	case "unsure":
		conds = append(conds, "q.id IN (SELECT last.question_id FROM ("+LatestAttempts+") last WHERE last.rating <= 2)")
		args = append(args, f.AccountID)
	case "unseen":
		conds = append(conds, `NOT EXISTS (SELECT 1 FROM attempt a
			WHERE a.user_id = ? AND a.question_id = q.id)`)
		args = append(args, f.AccountID)
	case "due":
		// FSRS 复习队列：已到期的卡片。
		// ⚠️ 从没做过的题【不算到期】—— 它们没有 card 行，属于「没做过」那个入口。
		// 把两者混进同一个数字，「今天要复习 300 题」就没有意义了，
		// 而那正是间隔重复最劝退的失败模式。
		conds = append(conds, dueExpr)
		args = append(args, f.AccountID)
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (r *mysqlRepository) ListQuestions(ctx context.Context, bankID int64, f ListFilter) (*Page, error) {
	where, args := buildFilter(bankID, f)

	countQuery := `SELECT COUNT(*) FROM question q` + where
	var total int
	if err := r.db.GetContext(ctx, &total, countQuery, args...); err != nil {
		return nil, fmt.Errorf("统计题目数: %w", err)
	}

	// ⭐ 译文：LEFT JOIN + COALESCE，没有该语言就回退源语言，并用 localized 标记出来。
	//
	// ⚠️⚠️ 这个 JOIN 的 `?` 出现在 where 的占位符【之前】—— 占位符按出现顺序绑定，
	//   所以 locale 必须排在 args 最前面。这正是本函数下面那条注释警告过的同一个陷阱：
	//   顺序错了不报错，只会把参数喂给错误的位置（静默返回错数据）。
	i18nJoin, localeArgs := "", []any{}
	stemExpr, localizedExpr := "q.stem", "FALSE"
	if f.Locale != "" {
		i18nJoin = " LEFT JOIN question_i18n qi ON qi.question_id = q.id AND qi.locale = ?"
		localeArgs = []any{f.Locale}
		stemExpr, localizedExpr = "COALESCE(qi.stem, q.stem)", "(qi.stem IS NOT NULL)"
	}

	// ⚠️ 占位符顺序陷阱又一处：last_correct 的 user_id 在 SELECT 列里，排在 i18n JOIN 与 WHERE 【之前】。
	lastExpr, lastArgs := "NULL", []any{}
	bookmarkExpr := "FALSE"
	if f.AccountID != "" {
		lastExpr = lastCorrectExpr
		bookmarkExpr = "EXISTS (SELECT 1 FROM bookmark bk WHERE bk.user_id = ? AND bk.question_id = q.id)"
		lastArgs = []any{f.AccountID, f.AccountID} // 依次对应 last_correct、bookmarked 两列
	}
	listQuery := `SELECT q.id, q.external_no, ` + stemExpr + ` AS stem, q.kind, q.pick_count,
		` + contestedExpr + ` AS contested, ` + enrichedExpr + ` AS enriched,
		` + localizedExpr + ` AS localized, ` + lastExpr + ` AS last_correct, ` + bookmarkExpr + ` AS bookmarked, q.retired
		FROM question q` + i18nJoin + where
	// 排序：复习队列按到期时间，其余按原题号（让「第 N 题」在界面上可预期）。
	// ⚠️ 排序参数必须插在 LIMIT/OFFSET 【之前】—— 占位符是按出现顺序绑定的，
	// 顺序错了不会报错，只会把 user_id 当成 LIMIT。
	listArgs := append(append(append([]any{}, lastArgs...), localeArgs...), args...)
	order, orderArgs := orderBy(f)
	listQuery += order
	listArgs = append(listArgs, orderArgs...)
	listQuery += " LIMIT ? OFFSET ?"

	// Take：集合 = 排序后的前 Take 题。total 与可取的 limit 都要跟着收窄，
	// 否则「第 11 题」会从集合外面拿 —— 排序是确定的，所以「前 Take 题」也是确定的。
	limit := f.Limit
	if f.Take > 0 {
		if total > f.Take {
			total = f.Take
		}
		if f.Offset >= total {
			return &Page{Items: []Summary{}, Total: total, Limit: f.Limit, Offset: f.Offset}, nil
		}
		if f.Offset+limit > total {
			limit = total - f.Offset
		}
	}

	items := []Summary{}
	if err := r.db.SelectContext(ctx, &items, listQuery, append(listArgs, limit, f.Offset)...); err != nil {
		return nil, fmt.Errorf("查询题目列表: %w", err)
	}
	if err := r.attachTagIDs(ctx, items); err != nil {
		return nil, err
	}
	return &Page{Items: items, Total: total, Limit: f.Limit, Offset: f.Offset}, nil
}

// attachTagIDs 给这一页的题目补上考纲域 / 考点标签（顺序见 Summary.TagIDs）。
// ⭐ 一页一次 IN 查询；按题目顺序回填，没有标签的题给空切片。
func (r *mysqlRepository) attachTagIDs(ctx context.Context, items []Summary) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
		items[i].TagIDs = []int64{}
	}
	query, args, err := sqlx.In(`SELECT qt.question_id, qt.tag_id FROM question_tag qt JOIN tag t ON t.id = qt.tag_id
		WHERE qt.question_id IN (?) AND t.type IN ('domain', 'topic')
		ORDER BY qt.question_id, t.type = 'topic', qt.weight DESC, t.value, t.id`, ids)
	if err != nil {
		return fmt.Errorf("拼题目标签查询: %w", err)
	}
	var rows []struct {
		QuestionID int64 `db:"question_id"`
		TagID      int64 `db:"tag_id"`
	}
	if err := r.db.SelectContext(ctx, &rows, r.db.Rebind(query), args...); err != nil {
		return fmt.Errorf("查询题目标签: %w", err)
	}
	pos := make(map[int64]int, len(items))
	for i, it := range items {
		pos[it.ID] = i
	}
	for _, row := range rows {
		if i, ok := pos[row.QuestionID]; ok {
			items[i].TagIDs = append(items[i].TagIDs, row.TagID)
		}
	}
	return nil
}

// BrowseOrder 是题目列表的次序：卷子、原题号。多套卷子的题库里题号会重复，只按题号会把各套交错在一起。
// 知识地图的点阵也用它 —— 点阵里的第几个点，就是题目列表里的第几题。
const BrowseOrder = "q.session, q.external_no"

// orderBy 是题目集合的唯一排序规则 —— 列表、定位（PositionAfter）、小结都用它，
// ⛔ 不各写一份：三处排序不一致，「继续」就会落到别的题上而且不报错。
//
//   - due：按到期时间（复习队列，最该复习的在前）
//   - seed：按种子固定打乱。MD5 两边（MySQL / TiDB）都有且结果一致；同哈希再按 id 排，保证顺序完全确定。
//     ⚠️ 2026-10-08 由 CRC32 改为 MD5：CRC32 是【线性】的 —— 对等长输入，换种子只等于把所有哈希
//     异或上同一个常数，不同种子的排序强相关（实测种子 11 / 12 在 6 题上一半概率给出完全相同的顺序）。
//     在 SAA 千题规模、随机大种子下没观察到「换一批还是同一批」，但打乱质量不该靠运气。
//   - 其余：BrowseOrder
func orderBy(f ListFilter) (string, []any) {
	switch {
	case f.Mode == "due":
		return " ORDER BY " + dueOrderExpr + " ASC, q.id", []any{f.AccountID}
	case f.Seed != nil:
		return " ORDER BY MD5(CONCAT(?, ':', q.id)), q.id", []any{*f.Seed}
	default:
		return " ORDER BY " + BrowseOrder, nil
	}
}

// ListMembers 按 orderBy 返回整个集合（已按 Take 截断，给了 WithRetired 时除外）。
// 只取 id，一个题库一千来题也只是几 KB —— 定位与小结在应用层做，比把同一套过滤再写成 SQL 窗口函数简单可靠。
func (r *mysqlRepository) ListMembers(ctx context.Context, bankID int64, f ListFilter) ([]Member, error) {
	where, args := buildFilter(bankID, f)
	query := `SELECT q.id, q.retired, q.featured FROM question q` + where
	order, orderArgs := orderBy(f)
	query += order
	args = append(args, orderArgs...)
	if f.Take > 0 && !f.WithRetired { // 停用的题不占名额：前 Take 题要数过才知道截到哪，交给 service
		query += " LIMIT ?"
		args = append(args, f.Take)
	}
	out := []Member{}
	if err := r.db.SelectContext(ctx, &out, query, args...); err != nil {
		return nil, fmt.Errorf("查询题目集合: %w", err)
	}
	return out, nil
}

// ListStatuses 与 ListMembers 同一套过滤、排序与截断，多带上次对错与收藏。
func (r *mysqlRepository) ListStatuses(ctx context.Context, bankID int64, f ListFilter) ([]Status, error) {
	where, args := buildFilter(bankID, f)
	query := `SELECT q.id, q.external_no, latest.correct AS last_correct, (mark.question_id IS NOT NULL) AS bookmarked, q.retired
		FROM question q
		LEFT JOIN (` + LatestAttempts + `) latest ON latest.question_id = q.id
		LEFT JOIN bookmark mark ON mark.question_id = q.id AND mark.user_id = ?` + where
	// ⚠️ 占位符按出现的先后绑定：两个连接在 WHERE 之前
	args = append([]any{f.AccountID, f.AccountID}, args...)
	order, orderArgs := orderBy(f)
	query += order
	args = append(args, orderArgs...)
	if f.Take > 0 && !f.WithRetired { // 停用的题不占名额：前 Take 题要数过才知道截到哪，交给 service
		query += " LIMIT ?"
		args = append(args, f.Take)
	}
	out := []Status{}
	if err := r.db.SelectContext(ctx, &out, query, args...); err != nil {
		return nil, fmt.Errorf("查询每道题的状态: %w", err)
	}
	return out, nil
}

func (r *mysqlRepository) SummarizeAnswers(ctx context.Context, account userid.UserID, ids []int64) (SetSummary, error) {
	var sum SetSummary
	for i := 0; i < len(ids); i += 500 { // 分批：IN 列表别无限长
		chunk := ids[i:min(i+500, len(ids))]
		q, args, err := sqlx.In(`
			SELECT COUNT(*) AS answered, COALESCE(SUM(last.correct = 1), 0) AS correct, COALESCE(SUM(last.correct = 0), 0) AS wrong
			FROM (`+LatestAttempts+`) last WHERE last.question_id IN (?)`, account, chunk)
		if err != nil {
			return SetSummary{}, err
		}
		var row struct {
			Answered int `db:"answered"`
			Correct  int `db:"correct"`
			Wrong    int `db:"wrong"`
		}
		if err := r.db.GetContext(ctx, &row, r.db.Rebind(q), args...); err != nil {
			return SetSummary{}, fmt.Errorf("统计作答: %w", err)
		}
		sum.Answered += row.Answered
		sum.Correct += row.Correct
		sum.Wrong += row.Wrong
	}
	return sum, nil
}

// FindQuestionByID 拉取单题的全部关联数据。
// 分多条查询而非一条大 join —— 一对多的笛卡尔积在应用层拼装更清晰，
// 也避免了 stem / explanation 这类大字段被重复传输。
func (r *mysqlRepository) FindQuestionByID(ctx context.Context, id int64, locale string) (*Detail, error) {
	var row struct {
		Summary
		BankSlug     string         `db:"bank_slug"`
		SourceLocale string         `db:"source_locale"`
		DataIssue    *string        `db:"data_issue"`
		Raw          sql.NullString `db:"raw"`
	}
	// 同 ListQuestions：LEFT JOIN 译文、COALESCE 回退、localized 标记。
	// ⚠️ locale 的占位符在 WHERE 之前，args 顺序必须跟着。
	i18nJoin, stemExpr, localizedExpr := "", "q.stem", "FALSE"
	args := []any{id}
	if locale != "" {
		i18nJoin = " LEFT JOIN question_i18n qi ON qi.question_id = q.id AND qi.locale = ?"
		stemExpr, localizedExpr = "COALESCE(qi.stem, q.stem)", "(qi.stem IS NOT NULL)"
		args = []any{locale, id}
	}
	err := r.db.GetContext(ctx, &row, `
		SELECT q.id, q.external_no, `+stemExpr+` AS stem, q.kind, q.pick_count, q.data_issue, q.raw,
		       b.slug AS bank_slug, b.locale AS source_locale,
		       `+contestedExpr+` AS contested, `+enrichedExpr+` AS enriched,
		       `+localizedExpr+` AS localized, q.retired
		FROM question q JOIN bank b ON b.id = q.bank_id`+i18nJoin+`
		WHERE q.id = ?`, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询题目 %d: %w", id, err)
	}

	d := &Detail{
		Summary:      row.Summary,
		BankSlug:     row.BankSlug,
		SourceLocale: row.SourceLocale,
		DataIssue:    row.DataIssue,
		Warnings:     parseWarnings(row.Raw),
	}
	if d.Choices, err = r.loadChoices(ctx, id, locale); err != nil {
		return nil, err
	}
	if err = r.attachChoiceExplanations(ctx, id, locale, d.SourceLocale, d.Choices); err != nil {
		return nil, err
	}
	if d.Claims, err = r.loadClaims(ctx, id, locale, d.SourceLocale); err != nil {
		return nil, err
	}
	if d.Explanations, err = r.loadExplanations(ctx, id); err != nil {
		return nil, err
	}
	d.Explanation = pickExplanation(d.Explanations, locale, d.SourceLocale)
	if d.Tags, err = r.loadTags(ctx, id); err != nil {
		return nil, err
	}
	if d.Terms, err = r.loadTerms(ctx, id); err != nil {
		return nil, err
	}
	d.Reference = ResolveReference(d.Claims)
	return d, nil
}

// LoadReference 用一条 SQL 按信任顺序取参考答案（study 域的窄路径）。
func (r *mysqlRepository) LoadReference(ctx context.Context, questionID int64) (*Reference, error) {
	var ref Reference
	err := r.db.GetContext(ctx, &ref, `
		SELECT answer, source FROM answer_claim
		WHERE question_id = ? AND source IN ('ai_verdict', 'community_vote', 'bank_label')
		ORDER BY FIELD(source, 'ai_verdict', 'community_vote', 'bank_label')
		LIMIT 1`, questionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // 没有任何主张的题：能作答但无从判对错
	}
	if err != nil {
		return nil, fmt.Errorf("查询题目 %d 的参考答案: %w", questionID, err)
	}
	return &ref, nil
}

// LoadTextLength 返回题干与全部选项加起来的字符数。
//
// 用 CHAR_LENGTH 而不是 LENGTH：后者返回字节数，中文题面会被算成三倍，
// 于是「最低阅读时间」凭空变成三倍，规则②几乎不会触发 —— 而且不报任何错。
func (r *mysqlRepository) LoadTextLength(ctx context.Context, questionID int64) (int, error) {
	var n int
	err := r.db.GetContext(ctx, &n, `
		SELECT CHAR_LENGTH(q.stem) + COALESCE(
		         (SELECT SUM(CHAR_LENGTH(c.body)) FROM choice c WHERE c.question_id = q.id), 0)
		FROM question q WHERE q.id = ?`, questionID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil // 题目不存在：交给上层的其它校验去报，这里不制造第二处错误来源
	}
	if err != nil {
		return 0, fmt.Errorf("查询题目 %d 的题面字数: %w", questionID, err)
	}
	return n, nil
}

func (r *mysqlRepository) loadChoices(ctx context.Context, id int64, locale string) ([]Choice, error) {
	out := []Choice{}
	// 选项的译文与题干各自独立（可能只补了题干），所以各带各的 localized。
	query := `SELECT c.label, c.body, FALSE AS localized
	          FROM choice c WHERE c.question_id = ? ORDER BY c.label`
	args := []any{id}
	if locale != "" {
		query = `SELECT c.label, COALESCE(ci.body, c.body) AS body, (ci.body IS NOT NULL) AS localized
		         FROM choice c
		         LEFT JOIN choice_i18n ci ON ci.choice_id = c.id AND ci.locale = ?
		         WHERE c.question_id = ? ORDER BY c.label`
		args = []any{locale, id}
	}
	if err := r.db.SelectContext(ctx, &out, query, args...); err != nil {
		return nil, fmt.Errorf("查询题目 %d 的选项: %w", id, err)
	}
	return out, nil
}

// choiceExplanationRow 是 choice_explanation 的一行，带上所属选项的字母。
type choiceExplanationRow struct {
	Label  string `db:"label"`
	Source string `db:"source"`
	Locale string `db:"locale"`
	Body   string `db:"body"`
}

// attachChoiceExplanations 给每个选项挂上点评。同一选项有多条时按 pickChoiceExplanations 的规则选一条。
func (r *mysqlRepository) attachChoiceExplanations(ctx context.Context, id int64, locale, sourceLocale string, choices []Choice) error {
	rows := []choiceExplanationRow{}
	err := r.db.SelectContext(ctx, &rows, `
		SELECT c.label, ce.source, ce.locale, ce.body
		FROM choice c JOIN choice_explanation ce ON ce.choice_id = c.id
		WHERE c.question_id = ?`, id)
	if err != nil {
		return fmt.Errorf("查询题目 %d 的选项点评: %w", id, err)
	}
	picked := pickChoiceExplanations(rows, locale, sourceLocale)
	for i := range choices {
		if e, ok := picked[choices[i].Label]; ok {
			choices[i].Explanation = &e
		}
	}
	return nil
}

// explanationSourceRank 是多个来源并存时的优先顺序：人工订正优先于 AI，用户自己的笔记不替代公共点评。
var explanationSourceRank = map[string]int{"editor": 0, "ai": 1, "user": 2}

// versionPicker 从同一段内容的多个版本里挑一份显示（选项点评、题目解析共用这一套规则）：
// 语言：请求的语言 → 题库的语言 → 其他（按语言代码）；同一语言里按来源优先级。
// locale 为空表示请求没有指定语言，选到哪种语言都不算回退。
type versionPicker struct {
	locale, sourceLocale string
}

func (p versionPicker) rank(source, lang string) (int, int, string) {
	langRank := 2
	switch {
	case p.locale != "" && lang == p.locale:
		langRank = 0
	case lang == p.sourceLocale:
		langRank = 1
	}
	src, ok := explanationSourceRank[source]
	if !ok {
		src = len(explanationSourceRank)
	}
	return langRank, src, lang
}

// better：版本 a（来源、语言）是否比 b 更该显示。
func (p versionPicker) better(aSource, aLang, bSource, bLang string) bool {
	al, as, ac := p.rank(aSource, aLang)
	bl, bs, bc := p.rank(bSource, bLang)
	if al != bl {
		return al < bl
	}
	if as != bs {
		return as < bs
	}
	return ac < bc
}

func (p versionPicker) picked(source, lang, body string) PickedText {
	return PickedText{Source: source, Locale: lang, Body: body, Localized: p.locale == "" || lang == p.locale}
}

// pickChoiceExplanations 为每个选项选出一条点评（规则见 versionPicker）。
func pickChoiceExplanations(rows []choiceExplanationRow, locale, sourceLocale string) map[string]PickedText {
	p := versionPicker{locale: locale, sourceLocale: sourceLocale}
	best := map[string]choiceExplanationRow{}
	for _, row := range rows {
		if cur, ok := best[row.Label]; !ok || p.better(row.Source, row.Locale, cur.Source, cur.Locale) {
			best[row.Label] = row
		}
	}
	out := make(map[string]PickedText, len(best))
	for label, row := range best {
		out[label] = p.picked(row.Source, row.Locale, row.Body)
	}
	return out
}

// pickExplanation 从题目的全部解析里选出显示的那一份（规则见 versionPicker）；没有解析时返回 nil。
func pickExplanation(all []Explanation, locale, sourceLocale string) *PickedText {
	p := versionPicker{locale: locale, sourceLocale: sourceLocale}
	var best *Explanation
	for i := range all {
		if best == nil || p.better(all[i].Source, all[i].Locale, best.Source, best.Locale) {
			best = &all[i]
		}
	}
	if best == nil {
		return nil
	}
	out := p.picked(best.Source, best.Locale, best.Body)
	return &out
}

// loadClaims 的排序刻意固定：题库标注 → 社区投票 → AI 裁决 → 用户笔记。
// 界面按这个顺序并列展示，学习者一眼看到分歧在哪。
//
// 理由按请求语言挑：answer_claim_i18n 有该语言的译文就用译文，否则用原文（语言 = 题库语言 sourceLocale）。
// locale 为空 = 只要原文，⛔ 不查 i18n 表（与题干、选项同一约定）。
func (r *mysqlRepository) loadClaims(ctx context.Context, id int64, locale, sourceLocale string) ([]Claim, error) {
	out := []Claim{}
	query := `SELECT source, answer, confidence, rationale, meta, '' AS rationale_locale
	          FROM answer_claim WHERE question_id = ?
	          ORDER BY FIELD(source, 'bank_label', 'community_vote', 'ai_verdict', 'user_note')`
	args := []any{id}
	if locale != "" {
		query = `SELECT c.source, c.answer, c.confidence, COALESCE(ci.rationale, c.rationale) AS rationale, c.meta,
		                COALESCE(ci.locale, '') AS rationale_locale
		         FROM answer_claim c
		         LEFT JOIN answer_claim_i18n ci ON ci.question_id = c.question_id AND ci.source = c.source AND ci.locale = ?
		         WHERE c.question_id = ?
		         ORDER BY FIELD(c.source, 'bank_label', 'community_vote', 'ai_verdict', 'user_note')`
		args = []any{locale, id}
	}
	if err := r.db.SelectContext(ctx, &out, query, args...); err != nil {
		return nil, fmt.Errorf("查询题目 %d 的答案主张: %w", id, err)
	}
	for i := range out {
		markRationaleLocale(&out[i], locale, sourceLocale)
	}
	return out, nil
}

// markRationaleLocale 补上理由的语言标记：查询只在用了译文时给出语言，用原文时语言是题库语言。
func markRationaleLocale(c *Claim, locale, sourceLocale string) {
	if c.Rationale == nil {
		c.RationaleLocale, c.RationaleLocalized = "", false
		return
	}
	if c.RationaleLocale == "" {
		c.RationaleLocale = sourceLocale
	}
	c.RationaleLocalized = locale == "" || c.RationaleLocale == locale
}

func (r *mysqlRepository) loadExplanations(ctx context.Context, id int64) ([]Explanation, error) {
	out := []Explanation{}
	err := r.db.SelectContext(ctx, &out,
		`SELECT source, locale, body FROM explanation WHERE question_id = ? ORDER BY source, locale`, id)
	if err != nil {
		return nil, fmt.Errorf("查询题目 %d 的解析: %w", id, err)
	}
	return out, nil
}

func (r *mysqlRepository) loadTags(ctx context.Context, id int64) ([]Tag, error) {
	out := []Tag{}
	err := r.db.SelectContext(ctx, &out, `
		SELECT t.id, t.type, t.value, t.i18n
		FROM tag t JOIN question_tag qt ON qt.tag_id = t.id
		WHERE qt.question_id = ?
		ORDER BY FIELD(t.type, 'domain', 'topic', 'concept'), t.value`, id)
	if err != nil {
		return nil, fmt.Errorf("查询题目 %d 的标签: %w", id, err)
	}
	return out, nil
}

// maxTerms 一道题最多列几个术语：一道题常常关联十来个，全列出来就看不出重点了。
const maxTerms = 4

// loadTerms 取这题用到的术语，越专门的越靠前。
//
// 关联表上没有权重，用「在几道题里出现过」来估：只在几道题里出现的，才是这一题特有的；处处都有的说明不了什么。
// 分类的主条目（服务本身那一条）排在后面：它和这题的考点标签是同一个名字，界面上已经有了。
func (r *mysqlRepository) loadTerms(ctx context.Context, id int64) ([]Term, error) {
	out := []Term{}
	err := r.db.SelectContext(ctx, &out, `
		SELECT t.id, t.slug, t.names
		FROM term_question tq JOIN term t ON t.id = tq.term_id
		WHERE tq.question_id = ?
		ORDER BY t.is_lead, (SELECT COUNT(*) FROM term_question used WHERE used.term_id = t.id), t.slug
		LIMIT ?`, id, maxTerms)
	if err != nil {
		return nil, fmt.Errorf("查询题目 %d 的术语: %w", id, err)
	}
	for i := range out {
		// 坏数据给空 map，显示时退回 slug —— 一个术语的名字不该让整道题打不开（与用语集同一约定）
		_ = json.Unmarshal(out[i].NamesRaw, &out[i].Names)
	}
	return out, nil
}

// parseWarnings 从 question.raw 取出 P0 解析阶段的告警。
// 告警不静默丢弃 —— 21 道题带着题库自身的脏点，界面上要能看到。
func parseWarnings(raw sql.NullString) []string {
	if !raw.Valid {
		return nil
	}
	var payload struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(raw.String), &payload); err != nil {
		return nil
	}
	return payload.Warnings
}
