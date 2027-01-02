// Package topiccover 是考点封面的形状：用哪种画法、什么颜色、随机部分用哪个种子。
//
// 封面是题库配置里的数据（bank.meta 的 topicCovers），画是客户端的事。
// 后端只搬运，⛔ 不认识任何一种画法 —— 加一种画法不用改这里。
package topiccover

// Cover 是一个考点的封面。
type Cover struct {
	// Motif 是画法的名字，按几何样子起；客户端不认识时用通用画法
	Motif string `json:"motif"`
	// Hue 是 oklch 的色相，0~359
	Hue int `json:"hue"`
	// Seed 定画面里的随机部分：同一个种子永远同一张画
	Seed int64 `json:"seed"`
}
