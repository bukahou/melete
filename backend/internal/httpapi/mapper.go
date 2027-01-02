package httpapi

import (
	"database/sql"
	"encoding/json"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/expectedscore"
	"github.com/bukahou/melete/backend/internal/localize"
	"github.com/bukahou/melete/backend/internal/passgrade"
	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/study"
)

// 本文件只做「领域模型 → API 表示」的翻译。
// 放在接口适配层，让领域模型不必迁就 OpenAPI 生成的类型。

func toAPIBank(b bank.Bank) api.Bank {
	return api.Bank{
		Id: b.ID, Slug: b.Slug, Name: b.Name, Description: b.Description,
		Locale: b.Locale, Kind: api.BankKind(b.Kind), Meta: parseBankMeta(b.Meta),
		Visibility: api.BankVisibility(b.Visibility),
	}
}

// parseBankMeta 把 bank.meta JSON 列解成契约类型。
// 列里可能还有导入侧留下的其它键（如 domains 英文名表），未在契约中的一律忽略；
// 解析失败退回空 meta —— 展示元数据缺失只该让前端退回默认文案，不该让题库 404。
//
// safetyRate 以分档规则为准（passgrade）：列里存的只是题库显式指定的值，
// 没指定时按公式算。这样它与合格等级的 A 档下限永远是同一个数。
func parseBankMeta(raw *string) api.BankMeta {
	var m api.BankMeta
	if raw == nil || *raw == "" {
		return m
	}
	if err := json.Unmarshal([]byte(*raw), &m); err != nil {
		return api.BankMeta{}
	}
	m.SafetyRate = nil
	if exam, err := bank.ParseExam(raw); err == nil {
		if scale, ok, err := exam.Scale(); err == nil && ok {
			m.SafetyRate = &scale.Safety
		}
	}
	return m
}

func toAPIRecentAccuracy(r study.RecentAccuracy) api.RecentAccuracy {
	return api.RecentAccuracy{WindowDays: r.WindowDays, AttemptCount: r.AttemptCount, Rate: r.Rate}
}

func toAPIActivity(a *study.Activity) api.Activity {
	out := api.Activity{
		Range: api.ActivityRange(a.Range), Bucket: api.ActivityBucketUnit(a.Unit), Timezone: a.TimeZone,
		Total: api.ActivityStats{
			AttemptCount: a.Total.AttemptCount, CorrectCount: a.Total.CorrectCount,
			WrongCount: a.Total.WrongCount(), Rate: a.Total.Rate(),
		},
		Buckets: make([]api.ActivityBucket, 0, len(a.Buckets)),
	}
	for _, b := range a.Buckets {
		out.Buckets = append(out.Buckets, api.ActivityBucket{
			Date: openapi_types.Date{Time: b.Start}, EndDate: openapi_types.Date{Time: b.End},
			AttemptCount: b.AttemptCount, CorrectCount: b.CorrectCount,
			WrongCount: b.WrongCount(), Rate: b.Rate(),
		})
	}
	return out
}

func toAPIScoreEstimate(e expectedscore.Estimate) api.ScoreEstimate {
	out := api.ScoreEstimate{Rate: e.Rate, Remaining: e.Remaining}
	if e.Change != nil {
		out.Change = &api.ScoreChange{Days: e.Change.Days, Points: e.Change.Points}
	}
	return out
}

func toAPIPassGrade(j *passgrade.Judgement) *api.PassGrade {
	if j == nil {
		return nil
	}
	bands := make([]api.GradeBand, len(j.Bands))
	for i, b := range j.Bands {
		bands[i] = api.GradeBand{Grade: api.Grade(b.Grade), MinRate: b.Min, MaxRate: b.Max}
	}
	out := &api.PassGrade{
		Grade: toAPIGrade(j.Grade), Remaining: j.Remaining,
		PassRate: j.Pass, SafetyRate: j.Safety, Bands: bands,
	}
	if j.Next != nil {
		out.Next = &api.PassLineGap{Line: api.PassLineGapLine(j.Next.Line), Points: j.Next.Points}
	}
	return out
}

func toAPIGrade(g *passgrade.Grade) *api.Grade {
	if g == nil {
		return nil
	}
	out := api.Grade(*g)
	return &out
}

func toAPIBankDetail(b *bank.Bank, s *bank.Stats) api.BankDetail {
	return api.BankDetail{
		Id: b.ID, Slug: b.Slug, Name: b.Name, Description: b.Description,
		Locale: b.Locale, Kind: api.BankDetailKind(b.Kind), Meta: parseBankMeta(b.Meta),
		Visibility: api.BankDetailVisibility(b.Visibility),
		Stats: api.BankStats{
			QuestionCount:  s.QuestionCount,
			RetiredCount:   &s.RetiredCount,
			LessonCount:    &s.LessonCount,
			EnrichedCount:  s.EnrichedCount,
			ContestedCount: s.ContestedCount,
			Sessions:       toAPISessions(s.Sessions),
		},
	}
}

func toAPISessions(in []bank.SessionStat) *[]api.BankSession {
	out := make([]api.BankSession, len(in))
	for i, x := range in {
		out[i] = api.BankSession{Session: x.Session, QuestionCount: x.QuestionCount, NoFrom: x.NoFrom, NoTo: x.NoTo}
	}
	return &out
}

// parseI18n 把数据库里的 i18n JSON 列翻成 map。
// 解析失败时返回 nil 而不是报错 —— 标签的多语言名缺失不该让整个请求失败。
func parseI18n(raw *string) *map[string]string {
	if raw == nil || *raw == "" {
		return nil
	}
	m := map[string]string{}
	if err := json.Unmarshal([]byte(*raw), &m); err != nil || len(m) == 0 {
		return nil
	}
	return &m
}

// toAPITag 是 api.Tag 的唯一构造处：显示名按请求语言挑好（localize.PickName），各端点口径一致。
func toAPITag(id int64, typ, value string, i18n *string, locale string) api.Tag {
	names := parseI18n(i18n)
	out := api.Tag{Id: id, Type: api.TagType(typ), Value: value, I18n: names}
	out.Name, out.Localized = localize.PickName(derefNames(names), value, locale)
	return out
}

func derefNames(names *map[string]string) map[string]string {
	if names == nil {
		return nil
	}
	return *names
}

func toAPIBankTag(t bank.Tag, locale string) api.Tag {
	count := t.QuestionCount
	out := toAPITag(t.ID, t.Type, t.Value, t.I18n, locale)
	out.QuestionCount = &count
	if len(t.Aliases) > 0 {
		out.Aliases = &t.Aliases
	}
	return out
}

func toAPIQuestionTag(t question.Tag, locale string) api.Tag {
	return toAPITag(t.ID, t.Type, t.Value, t.I18n, locale)
}

// nullableText 把可空的文本列转成 parseI18n 要的形状。
func nullableText(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

func toAPISummary(q question.Summary) api.QuestionSummary {
	return api.QuestionSummary{
		Id: q.ID, ExternalNo: q.ExternalNo, Stem: q.Stem,
		Kind: api.QuestionSummaryKind(q.Kind), PickCount: q.PickCount,
		Contested: q.Contested, Enriched: q.Enriched,
		Localized: &q.Localized, LastCorrect: q.LastCorrect, Bookmarked: &q.Bookmarked,
		Retired: trueOrAbsent(q.Retired), TagIds: q.TagIDs,
	}
}

// trueOrAbsent 给只在成立时才出现的标记用。
func trueOrAbsent(on bool) *bool {
	if !on {
		return nil
	}
	return &on
}

// toAPIClaim 保留每一条主张的完整出处。
// 绝不在这里做「挑一个最可信的」之类的合并 —— 分歧本身就是要呈现的内容。
func toAPIClaim(c question.Claim) api.AnswerClaim {
	out := api.AnswerClaim{
		Source: api.AnswerClaimSource(c.Source), Answer: c.Answer,
		Confidence: c.Confidence, Rationale: c.Rationale,
	}
	if c.Rationale != nil {
		lang, localized := c.RationaleLocale, c.RationaleLocalized
		out.RationaleLocale, out.RationaleLocalized = &lang, &localized
	}
	if len(c.Meta) > 0 {
		m := map[string]any{}
		if err := json.Unmarshal(c.Meta, &m); err == nil && len(m) > 0 {
			out.Meta = &m
		}
	}
	return out
}

func toAPIReference(r *question.Reference) *api.Reference {
	if r == nil {
		return nil
	}
	return &api.Reference{Answer: r.Answer, Source: api.ReferenceSource(r.Source)}
}

func toAPIChoiceExplanation(e *question.PickedText) *api.ChoiceExplanation {
	if e == nil {
		return nil
	}
	return &api.ChoiceExplanation{
		Source: api.ChoiceExplanationSource(e.Source), Locale: e.Locale,
		Body: e.Body, Localized: e.Localized,
	}
}

func toAPIPickedExplanation(e *question.PickedText) *api.PickedExplanation {
	if e == nil {
		return nil
	}
	return &api.PickedExplanation{
		Source: api.PickedExplanationSource(e.Source), Locale: e.Locale,
		Body: e.Body, Localized: e.Localized,
	}
}

func toAPIDetail(d *question.Detail, locale string) api.QuestionDetail {
	out := api.QuestionDetail{
		Id: d.ID, ExternalNo: d.ExternalNo, Stem: d.Stem,
		Kind: api.QuestionDetailKind(d.Kind), PickCount: d.PickCount,
		Contested: d.Contested, Enriched: d.Enriched, Retired: trueOrAbsent(d.Retired),
		BankSlug: d.BankSlug, DataIssue: d.DataIssue,
		Localized: &d.Localized, SourceLocale: &d.SourceLocale,
		Reference:    toAPIReference(d.Reference),
		Explanation:  toAPIPickedExplanation(d.Explanation),
		Choices:      make([]api.Choice, 0, len(d.Choices)),
		Claims:       make([]api.AnswerClaim, 0, len(d.Claims)),
		Explanations: make([]api.Explanation, 0, len(d.Explanations)),
		Tags:         make([]api.Tag, 0, len(d.Tags)),
		Terms:        toAPITerms(d.Terms, locale),
	}
	for _, c := range d.Choices {
		out.Choices = append(out.Choices, api.Choice{
			Label: c.Label, Body: c.Body, Localized: &c.Localized,
			Explanation: toAPIChoiceExplanation(c.Explanation),
		})
	}
	for _, c := range d.Claims {
		out.Claims = append(out.Claims, toAPIClaim(c))
	}
	for _, e := range d.Explanations {
		out.Explanations = append(out.Explanations, api.Explanation{
			Source: api.ExplanationSource(e.Source), Locale: e.Locale, Body: e.Body,
		})
	}
	for _, t := range d.Tags {
		out.Tags = append(out.Tags, toAPIQuestionTag(t, locale))
	}
	// TagIds：契约里 QuestionDetail 继承 QuestionSummary（allOf），同一个口径 —— 考纲域在前，再考点；⛔ 不含 concept
	out.TagIds = []int64{}
	for _, typ := range []string{"domain", "topic"} {
		for _, t := range d.Tags {
			if t.Type == typ {
				out.TagIds = append(out.TagIds, t.ID)
			}
		}
	}
	if len(d.Warnings) > 0 {
		w := d.Warnings
		out.Warnings = &w
	}
	return out
}

func toAPIResume(r *study.Resume, locale string) api.Resume {
	seq := api.SequentialCursor{DoneCount: r.Sequential.DoneCount, TotalCount: r.Sequential.TotalCount}
	if r.Sequential.QuestionID.Valid {
		id := r.Sequential.QuestionID.Int64
		no := int(r.Sequential.ExternalNo.Int64)
		stem := r.Sequential.Stem.String
		seq.QuestionId, seq.ExternalNo, seq.Stem = &id, &no, &stem
	}
	if r.Sequential.LastAt.Valid {
		t := r.Sequential.LastAt.Time
		seq.LastAt = &t
	}
	out := api.Resume{BankSlug: r.BankSlug, Sequential: seq}
	if f := r.Focus; f != nil {
		fc := api.FocusCursor{
			Context: api.DrillContext{Mode: api.DrillContextMode(f.Mode), TagId: f.TagID},
			Label:   f.Mode, Total: f.Total, LastAt: f.LastAt, Done: f.Done,
		}
		if f.Tag != nil {
			fc.Label = f.Tag.Value
			tag := toAPITag(f.Tag.ID, f.Tag.Type, f.Tag.Value, nullableText(f.Tag.I18n), locale)
			fc.Tag = &tag
		}
		out.Focus = &fc
	}
	return out
}

func toAPISession(ss study.Session, locale string) api.StudySession {
	out := api.StudySession{
		BankSlug: ss.BankSlug, BankName: ss.BankName,
		Context: api.DrillContext{Mode: api.DrillContextMode(ss.Mode), TagId: ss.TagID},
		Label:   ss.Mode, StartedAt: ss.StartedAt, EndedAt: ss.EndedAt, Count: ss.Count, Correct: ss.Correct,
		FirstNo: ss.FirstNo, LastNo: ss.LastNo,
	}
	if ss.Tag != nil {
		out.Label = ss.Tag.Value
		tag := toAPITag(ss.Tag.ID, ss.Tag.Type, ss.Tag.Value, nullableText(ss.Tag.I18n), locale)
		out.Tag = &tag
	}
	return out
}

// toAPISchedule 把调度结果搬到契约类型。
//
// ⚠️ reasons 即便为空也返回空数组而不是 null —— 前端要能无条件 .map()，
// 而 Go 的 nil slice 会被 encoding/json 编成 null。这类「空 vs 不存在」
// 的差别在跨语言边界上最容易漏，而且不报错，只是界面上少一块。
// toAPISchedule 把调度结果映射给客户端。
//
// ⭐ 未自评时返回 nil —— 那时根本没有卡片被排。
// ⛔ 不能看零值猜：Correction 的零值是「rating 0、无理由」，Due 是零时间，
//
//	照直映射出去就成了一条「下次复习时间 0001-01-01」的假调度。
func toAPISchedule(r *study.Result) *api.ScheduleResult {
	if !r.Scheduled {
		return nil
	}
	reasons := r.Correction.Reasons
	if reasons == nil {
		reasons = []string{}
	}
	return &api.ScheduleResult{
		Rating:          r.Correction.Raw,
		EffectiveRating: r.Correction.Effective,
		Reasons:         reasons,
		Due:             r.NextDue,
		State:           api.ScheduleResultState(r.NextState.String()),
	}
}
