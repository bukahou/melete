/**
 * 一段提示：一句话，下面可以再补一句。只有描边与字上色，⛔ 不铺底。
 *   problem  没做成     warn  做成了，但有件事要注意     note  平常的说明     done  做好了
 * problem 会立刻念给用读屏的人听。
 */
type Tone = "problem" | "warn" | "note" | "done";

export function Notice({ tone, title, children }: { tone: Tone; title: React.ReactNode; children?: React.ReactNode }) {
  return (
    <div role={tone === "problem" ? "alert" : tone === "done" ? "status" : undefined} className="note" data-tone={tone}>
      <p className="font-semibold">{title}</p>
      {children && <p className="mt-0.5 text-[0.8125rem] text-muted">{children}</p>}
    </div>
  );
}
