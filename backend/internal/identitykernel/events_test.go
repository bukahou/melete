package identitykernel

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/audit"
)

// 每种事件都有日志，带着 event 字段；说明防护没有生效的至少是 WARN，登录成败是 INFO。
// 提交上来的登录名不记：那一格里常有人误填口令（第三方登录现在不会带它，内核以后加了也不该漏进日志）。
func TestEveryKernelEventIsLogged(t *testing.T) {
	for _, kind := range audit.AllKinds() {
		var buf bytes.Buffer
		eventLogger(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))(context.Background(), audit.Event{
			Kind: kind, UserID: "u1", Provider: "google", Reason: "why", Actor: "boss", Detail: "补充说明", Attempted: "typed-by-mistake",
		})
		var line map[string]any
		if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
			t.Fatalf("%s 没有产出一条合法的日志：%q", kind, buf.String())
		}
		for name, want := range map[string]any{"event": string(kind), "user_id": "u1", "provider": "google", "reason": "why", "actor": "boss", "detail": "补充说明"} {
			if line[name] != want {
				t.Errorf("%s：%s = %v，期望 %v", kind, name, line[name], want)
			}
		}
		want := "INFO"
		if kind.Degraded() {
			want = "WARN"
		}
		if line["level"] != want {
			t.Errorf("%s 的级别是 %v，期望 %s", kind, line["level"], want)
		}
		if strings.Contains(buf.String(), "typed-by-mistake") {
			t.Errorf("%s：把提交上来的登录名记进了日志", kind)
		}
	}
	for _, kind := range []audit.Kind{audit.UpstreamSignedIn, audit.UpstreamFailed, audit.BackgroundTaskPanicked} {
		if _, noted := eventNotes[kind]; !noted {
			t.Errorf("%s 会从第三方登录来，要写明说法", kind)
		}
	}
}
