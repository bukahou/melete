// Package lesson 是课：题库按考纲的任务切成一课一课，每道题归在恰好一课。
//
// ⛔ 课和 type=topic 的标签不是一回事：标签是题目涉及的服务，一课讲的是一件要学会的事，常常跨几个服务。
// 内容由导入器整批写入，这里只读。
package lesson

// Task 是考纲的一个任务，里面的课照显示的次序。
type Task struct {
	Code    string
	Domain  int // 考纲域的编号
	Name    map[string]string
	Lessons []Lesson
}

// Lesson 是一课，和它的题现在做得怎样。停用的题不算。
type Lesson struct {
	Key      string // 稳定标识：地址与作答出处里用它
	Title    map[string]string
	Scope    map[string]string
	Services []string

	All      Progress // 这一课全部的题
	Featured Progress // 其中精选的
}

// Progress 是一批题现在做得怎样。
type Progress struct {
	Questions int
	Answered  int
	Correct   int // 最近一次答对的
	// FirstUnseen 第一道没做过的是这批题里的第几题（0 起），次序同题目列表；都做过了为 0
	FirstUnseen int
}

func (p *Progress) add(seen, correct bool) {
	if !seen && p.Answered == p.Questions { // 前面的都做过
		p.FirstUnseen = p.Questions
	}
	p.Questions++
	if seen {
		p.Answered++
		if correct {
			p.Correct++
		}
	}
}

// QuestionLesson 是一道题挂着的一课。Main 为真 = 归在这一课，为假 = 只是沾边。
type QuestionLesson struct {
	Key   string
	Title map[string]string
	Main  bool
}
