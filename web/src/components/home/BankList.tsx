import { Check } from "lucide-react";
import { CardTitle, HOME_CARD } from "./HomeParts";
import type { HomeT } from "./PassEstimate";

export type BankRow = {
  slug: string;
  name: string;
  isPrivate: boolean;
  questionCount: number;
  /** 只有正在学的那个有：做过的题数（去重） */
  seenCount?: number;
};

/**
 * 题库一览：一行一个。正在学的打勾 + 浅底；点其余的行就切换过去（复用设置页的表单路由，成功回首页）。
 * 设置页的题库一节照样保留，两处都能换。只有一个题库时没得选，整块不出现。
 */
export function BankList({ t, banks, current }: { t: HomeT; banks: BankRow[]; current: string }) {
  if (banks.length < 2) return null;
  const row = "flex w-full items-center gap-2.5 rounded-lg border px-3 py-2.5 text-left";
  return (
    <section id="banks" className={`${HOME_CARD} scroll-mt-6`}>
      <CardTitle>{t("banksTitle")}</CardTitle>
      <ul className="grid gap-2">
        {banks.map((b) => {
          const isCurrent = b.slug === current;
          const body = (
            <>
              <span className="min-w-0 flex-1">
                <span className={`block text-[0.9rem] leading-snug ${isCurrent ? "font-semibold" : ""}`}>{b.name}</span>
                <span className="mt-0.5 block text-[0.72rem] text-muted tabular-nums">
                  {b.seenCount != null ? `${b.seenCount} / ${b.questionCount}` : t("banksCount", { n: b.questionCount })}
                  {/* 私有题库只有高级用户与 admin 看得到 —— 标出来，让他们分得清哪些是普通用户看不到的 */}
                  {b.isPrivate && ` · ${t("banksPrivate")}`}
                </span>
              </span>
              {isCurrent && (
                <>
                  <span className="sr-only">{t("banksCurrent")}</span>
                  <Check size={16} strokeWidth={2.6} className="shrink-0 text-accent-ink" aria-hidden />
                </>
              )}
            </>
          );
          return (
            <li key={b.slug}>
              {isCurrent ? (
                <div className={`${row} border-accent-ink bg-accent-soft`}>{body}</div>
              ) : (
                <form method="POST" action="/settings/bank">
                  <input type="hidden" name="bank" value={b.slug} />
                  <button type="submit" className={`${row} border-line bg-tile transition-colors hover:bg-accent-soft`}>{body}</button>
                </form>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
