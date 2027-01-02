package bank

// Bank 是一个题库。SAA-C03 是第一个，不是唯一一个 ——
// 所以这里不出现任何 AWS / 认证考试特有的字段。
type Bank struct {
	ID          int64   `db:"id"`
	Slug        string  `db:"slug"`
	Name        string  `db:"name"`
	Description *string `db:"description"`
	Locale      string  `db:"locale"`
	Kind        string  `db:"kind"`
	// Meta 是题库自描述的展示元数据（标签轴名 / 考纲权重 / 及格线），透传给 API。
	// 领域层只解析其中的考试参数（见 exam.go，合格判断要用）；其余的词只有前端要用，
	// 后端不该认识「考纲域」。
	Meta *string `db:"meta"`
	// Visibility 是 public / private（P9 #27 #30）。能不能看由 access.Scope 判断，⛔ 不在这里判断。
	Visibility string `db:"visibility"`
}

// Stats 是题库的内容侧统计，与具体用户无关。
type Stats struct {
	QuestionCount int `db:"question_count"`
	// RetiredCount 停用的题数（见 currency 包）；不在 QuestionCount 里
	RetiredCount   int `db:"retired_count"`
	LessonCount    int `db:"lesson_count"`
	EnrichedCount  int `db:"enriched_count"`
	ContestedCount int `db:"contested_count"`
	// Sessions 各套卷子（P9 4.1）。单套题库只有一项、Session 为空串。
	Sessions []SessionStat `db:"-"`
}

// SessionStat 是一套卷子的规模与题号范围。
type SessionStat struct {
	Session       string `db:"session"`
	QuestionCount int    `db:"question_count"`
	NoFrom        int    `db:"no_from"`
	NoTo          int    `db:"no_to"`
}

// Tag 采用通用 (type, value) 结构。
// BankID 为 0 表示全局标签（concept 类，跨题库共享）。
type Tag struct {
	ID            int64   `db:"id"`
	BankID        int64   `db:"bank_id"`
	Type          string  `db:"type"`
	Value         string  `db:"value"`
	I18n          *string `db:"i18n"`
	QuestionCount int     `db:"question_count"`
	// Aliases 同一样东西的别的叫法，检索时也认
	Aliases []string `db:"-"`
}
