package main

import (
	"context"
	"log/slog"
	"time"
)

// 过期数据的清理：启动后清一轮，之后每小时一轮。每一项都是幂等的，几个副本同时跑无害。

const cleanupInterval = time.Hour

// cleanupTask 清一样东西。
type cleanupTask struct {
	name string
	run  func(ctx context.Context) error
}

// cleanRegularly 到 ctx 取消为止。
func cleanRegularly(ctx context.Context, tasks []cleanupTask, log *slog.Logger) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		cleanOnce(ctx, tasks, log)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// cleanOnce 某一样没清成不影响别的，下一轮接着清。
func cleanOnce(ctx context.Context, tasks []cleanupTask, log *slog.Logger) {
	for _, task := range tasks {
		if err := task.run(ctx); err != nil && ctx.Err() == nil {
			log.WarnContext(ctx, "过期的数据没清成，下一轮再清", "event", "cleanup.failed", "what", task.name, "err", err)
		}
	}
}
