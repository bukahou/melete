package identitykernel

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/audit"
)

// 每种事件都有日志，带着 event 字段与各个字段；提交上来的登录名不记：那一格里常有人误填口令。
func TestEveryKernelEventIsLogged(t *testing.T) {
	for _, kind := range audit.AllKinds() {
		var buf bytes.Buffer
		EventLogger(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))(context.Background(), audit.Event{
			Kind: kind, UserID: "u1", Provider: "google", Reason: "why", Actor: "boss", Method: "password",
			Source: "203.0.113.7", Dimension: "account", Detail: "补充说明", Count: 3, Attempted: "typed-by-mistake",
		})
		var line map[string]any
		if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
			t.Fatalf("%s 没有产出一条合法的日志：%q", kind, buf.String())
		}
		for name, want := range map[string]any{
			"event": string(kind), "user_id": "u1", "provider": "google", "reason": "why", "actor": "boss", "method": "password",
			"source": "203.0.113.7", "dimension": "account", "detail": "补充说明", "count": float64(3),
		} {
			if line[name] != want {
				t.Errorf("%s：%s = %v，期望 %v", kind, name, line[name], want)
			}
		}
		if kind.Degraded() && line["level"] != "WARN" {
			t.Errorf("%s 说明有一道防护没生效，级别却是 %v", kind, line["level"])
		}
		if strings.Contains(buf.String(), "typed-by-mistake") {
			t.Errorf("%s：把提交上来的登录名记进了日志", kind)
		}
	}
}

// 本应用会遇到的种类都要专门写级别与说法；只有别的入口或第二因素才发的除外。
func TestEventsHaveNotes(t *testing.T) {
	elsewhere := []string{"consent.", "token.", "second_factor.", "recovery_codes.", "passkey."}
	for _, kind := range audit.AllKinds() {
		_, noted := eventNotes[kind]
		notOurs := slices.ContainsFunc(elsewhere, func(prefix string) bool { return strings.HasPrefix(string(kind), prefix) })
		if noted == notOurs {
			t.Errorf("%s：写了说法 = %v，属于别的入口 = %v", kind, noted, notOurs)
		}
	}
}

// 不算降级、但也要有人看的，级别不能低。
func TestEventLevels(t *testing.T) {
	for kind, want := range map[audit.Kind]slog.Level{
		audit.PasswordRevokeFailed: slog.LevelError, audit.AccountDeletionFailed: slog.LevelError,
		audit.VerificationSendFailed: slog.LevelWarn, audit.EmailNotifyFailed: slog.LevelWarn, audit.VerificationConsumeFailed: slog.LevelWarn,
		audit.PasswordHashBusy: slog.LevelWarn, audit.SessionReplayDetected: slog.LevelWarn,
		audit.LoginDenied: slog.LevelInfo, audit.LoginLocked: slog.LevelInfo, audit.LoginIPBlocked: slog.LevelInfo, // 用户输错是正常业务
		"kernel.added_later": slog.LevelInfo,
	} {
		if got := noteOf(kind).level; got != want {
			t.Errorf("%s 的级别是 %v，期望 %v", kind, got, want)
		}
	}
}
