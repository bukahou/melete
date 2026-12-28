/**
 * 一段提示：一句话，下面可以再补一句。
 *   problem  没做成     warn  做成了，但有件事要注意     note  平常的说明     done  做好了
 * problem 会立刻念给用读屏的人听。
 */
type Tone = "problem" | "warn" | "note" | "done";

const LOOK: Record<Tone, { box: string; title: string }> = {
  problem: { box: "border-warn bg-[color-mix(in_oklab,var(--color-warn)_8%,transparent)]", title: "text-warn" },
  warn: { box: "border-caution bg-[color-mix(in_oklab,var(--color-caution)_8%,transparent)]", title: "text-caution" },
  note: { box: "border-line bg-tile", title: "text-ink" },
  done: { box: "border-ok bg-[color-mix(in_oklab,var(--color-ok)_8%,transparent)]", title: "text-ok" },
};

export function Notice({ tone, title, children }: { tone: Tone; title: React.ReactNode; children?: React.ReactNode }) {
  return (
    <div role={tone === "problem" ? "alert" : tone === "done" ? "status" : undefined}
         className={`rounded-[9px] border px-3.5 py-2.5 text-[0.85rem] leading-relaxed ${LOOK[tone].box}`}>
      <p className={`font-semibold ${LOOK[tone].title}`}>{title}</p>
      {children && <p className="mt-0.5 text-[0.78rem] text-muted">{children}</p>}
    </div>
  );
}
