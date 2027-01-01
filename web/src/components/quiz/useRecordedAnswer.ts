import { useEffect, useRef, useState } from "react";
import type { DrillContext } from "@/lib/claims";
import type { SaveState } from "@/lib/quiz/actions";

/** 记一次作答最多等多久：等不到就当没记上，说出来让人再试，⛔ 不一直占着「下一题」。 */
const SAVE_TIMEOUT_MS = 15_000;

/**
 * 揭晓的那一刻就把作答记下来，⛔ 不等任何后续动作 ——
 * 作答本身就是事实，靠「再点一下什么」才保存，答完直接翻页的人就一条都留不下。
 */
export function useRecordedAnswer({ questionId, chosen, revealed, context }: {
  questionId: number; chosen: string; revealed: boolean; context: DrillContext;
}) {
  const [save, setSave] = useState<SaveState>("idle");
  const startedAt = useRef(0);
  useEffect(() => { startedAt.current = Date.now(); }, []);

  async function record(durationMs: number) {
    setSave("saving");
    try {
      const res = await fetch("/api/attempts", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ questionId, chosen, durationMs, context }),
        signal: AbortSignal.timeout(SAVE_TIMEOUT_MS),
      });
      // 401 = 会话过期，重试没有用，只能重新登录
      setSave(res.ok ? "saved" : res.status === 401 ? "expired" : "failed");
    } catch {
      setSave("failed");
    }
  }

  // ⚠️ 用 ref 去重，⛔ 不看 save：状态更新是异步的，同一次揭晓可能触发两次，靠状态判重会记两条
  const duration = useRef<number | null>(null);
  useEffect(() => {
    if (!revealed || duration.current != null) return;
    duration.current = Date.now() - startedAt.current;
    void record(duration.current);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [revealed]);

  return { save, retry: () => void record(duration.current ?? 0) };
}
