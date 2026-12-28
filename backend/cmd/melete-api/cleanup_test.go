package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// 某一样没清成不影响别的；每小时一轮；停下来时不再报错。
func TestCleanRegularly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		broken, good := 0, 0
		ctx, cancel := context.WithCancel(t.Context())
		go cleanRegularly(ctx, []cleanupTask{
			{"坏的", func(context.Context) error { broken++; return errors.New("库断了") }},
			{"好的", func(context.Context) error { good++; return nil }},
		}, slog.New(slog.NewTextHandler(&logs, nil)))
		time.Sleep(2*cleanupInterval + time.Minute)
		synctest.Wait()
		if broken != 3 || good != 3 || strings.Count(logs.String(), "cleanup.failed") != 3 {
			t.Errorf("坏的 %d 次，好的 %d 次，日志：%s", broken, good, logs.String())
		}
		cancel()
		synctest.Wait()
	})
}

// 装配里要清的三样都接上了，真的跑一轮不出错。
func TestCleanupIsWiredIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	if len(e.app.cleanup) != 3 {
		t.Fatalf("要清的有 %d 样", len(e.app.cleanup))
	}
	for _, task := range e.app.cleanup {
		if err := task.run(t.Context()); err != nil {
			t.Errorf("%s：%v", task.name, err)
		}
	}
}
