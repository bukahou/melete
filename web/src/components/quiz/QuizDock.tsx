import Link from "next/link";
import { ChevronLeft } from "lucide-react";
import { useTranslations } from "next-intl";
import { CoverArt } from "@/components/cover/CoverArt";
import type { TopicCover } from "@/lib/claims";
import type { QuizActions } from "@/lib/quiz/actions";

/** 在做哪一批、做到第几题。会缩短的集合里 of 是这一轮一共要做的（做完的加上还剩的）。 */
export type QuizProgress = { label: string; cover?: TopicCover; at: number; of: number };

/**
 * 做题页底部悬着的一条：左边是在做哪一批、做到哪了，右边是这一步能做什么。
 * 该给哪些操作由 lib/quiz/actions 定，这里只画：主按钮在最右，跳过只是不起眼的文字；键盘提示只在电脑上出现。
 */
export function QuizDock({ progress, actions, prevHref, keys, onConfirm }: {
  progress: QuizProgress;
  actions: QuizActions;
  prevHref?: string;
  /** 按几到几作答；没有 = 已经揭晓，不用再提示怎么选 */
  keys?: { first: string; last: string };
  onConfirm: () => void;
}) {
  const t = useTranslations("quiz");
  const { skip, main } = actions;
  const { label, cover, at, of } = progress;
  return (
    <footer className="quiz-dock">
      {prevHref && <Link href={prevHref} className="dock-prev" aria-label={t("prev")} title={t("prev")}><ChevronLeft size={19} aria-hidden /></Link>}
      <span className="cover-thumb"><CoverArt cover={cover} framing="square" /></span>
      <div className="dock-set"><b>{label}</b><small className="num">{at} / {of}</small></div>
      <div className="bar bar-progress" role="progressbar" aria-label={t("progress", { at, of })} aria-valuemin={0} aria-valuenow={at} aria-valuemax={of}>
        <span style={{ width: `${Math.min(100, (at / Math.max(of, 1)) * 100)}%` }} />
      </div>
      {keys && <span className="dock-keys">{t.rich(main ? "keysMulti" : "keysSingle", { ...keys, kbd: (c) => <kbd>{c}</kbd> })}</span>}
      {main && main.kind !== "confirm" && main.href && <span className="dock-keys">{t.rich("keysNext", { kbd: (c) => <kbd>{c}</kbd> })}</span>}
      {skip && <Link href={skip} className="dock-skip" title={t("skipTitle")}>{t("skip")}</Link>}
      {main?.kind === "confirm" && (
        <button type="button" className="btn" disabled={main.missing > 0} onClick={onConfirm}>
          {main.missing > 0 ? t("missing", { n: main.missing }) : t("confirm")}
        </button>
      )}
      {main && main.kind !== "confirm" && (main.href
        ? <Link href={main.href} className="btn" data-advance>{t(main.kind)}</Link>
        : <button type="button" className="btn" disabled aria-busy>{t(main.kind)}</button>)}
    </footer>
  );
}
