package identitykernel

import (
	"context"
	"log/slog"

	"github.com/bukahou/akasha/pkg/idp/audit"
)

// eventLogger 把内核的事件写进日志。告警与统计认 event 字段，⛔ 不认 msg。
//
// 事件里没有令牌、授权码与稳定键（内核的约定）；user_id 是本应用自己的账号编号。
// 会被并发调用，且多半在处理请求的途中同步调用 —— 只写日志，不做别的。
func eventLogger(log *slog.Logger) audit.Observer {
	return func(ctx context.Context, e audit.Event) {
		attrs := []any{"event", string(e.Kind)}
		for _, field := range []struct{ name, value string }{
			{"provider", e.Provider}, {"reason", e.Reason}, {"user_id", string(e.UserID)},
			{"actor", string(e.Actor)}, {"detail", e.Detail},
		} {
			if field.value != "" {
				attrs = append(attrs, field.name, field.value)
			}
		}
		if e.Kind == audit.UpstreamSignedIn {
			attrs = append(attrs, "created", e.Created)
		}
		note := noteOf(e.Kind)
		log.Log(ctx, note.level, note.message, attrs...)
	}
}

type eventNote struct {
	level   slog.Level
	message string
}

// noteOf 没专门写说法的种类（内核以后新加的）照样记，⛔ 不漏；其中说明某道防护没有生效的记 WARN。
func noteOf(kind audit.Kind) eventNote {
	if note, ok := eventNotes[kind]; ok {
		return note
	}
	if kind.Degraded() {
		return eventNote{slog.LevelWarn, "身份内核的一道防护没有生效"}
	}
	return eventNote{slog.LevelInfo, "身份内核事件"}
}

// eventNotes 第三方登录会发的每种事件的级别与说法。用户取消、状态过期都是正常业务，记 INFO。
var eventNotes = map[audit.Kind]eventNote{
	audit.UpstreamSignedIn:       {slog.LevelInfo, "第三方登录成功"},
	audit.UpstreamFailed:         {slog.LevelInfo, "第三方登录没有成功"},
	audit.BackgroundTaskPanicked: {slog.LevelWarn, "身份内核的后台任务 panic，已重启"},
}
