import Link from "next/link";
import { useTranslations } from "next-intl";
import type { QuizActions } from "@/lib/quiz/actions";

/**
 * 做题页底部固定的操作条。该给哪些操作由 lib/quiz/actions 定，这里只画：
 * 右边是这一步的主按钮，左边是不起眼的文字按钮；键盘提示只在电脑上出现。
 */
export function QuizFooter({ actions, prevHref, explanation, keys, onConfirm }: {
  actions: QuizActions;
  prevHref?: string;
  /** 完整解析能不能展开、开着没有；没有 = 还没揭晓，或这题没有 */
  explanation?: { open: boolean; toggle: () => void };
  /** 按几到几作答；没有 = 已经揭晓，不用再提示怎么选 */
  keys?: { first: string; last: string };
  onConfirm: () => void;
}) {
  const t = useTranslations("quiz");
  const { skip, main } = actions;
  return (
    <footer className="quiz-footer">
      <div>
        {prevHref && <Link href={prevHref}>{t("prev")}</Link>}
        {explanation && <button type="button" aria-expanded={explanation.open} onClick={explanation.toggle}>{t(explanation.open ? "hideExplanation" : "showExplanation")}</button>}
        {skip && <Link href={skip} title={t("skipTitle")}>{t("skip")}</Link>}
        {keys && <span className="quiz-keys">{t.rich(main ? "keysMulti" : "keysSingle", { ...keys, kbd: (c) => <kbd>{c}</kbd> })}</span>}
        {main && main.kind !== "confirm" && main.href && <span className="quiz-keys">{t.rich("keysNext", { kbd: (c) => <kbd>{c}</kbd> })}</span>}
        {main?.kind === "confirm" && (
          <button type="button" className="btn" disabled={main.missing > 0} onClick={onConfirm}>
            {main.missing > 0 ? t("missing", { n: main.missing }) : t("confirm")}
          </button>
        )}
        {main && main.kind !== "confirm" && (main.href
          ? <Link href={main.href} className="btn" data-advance>{t(main.kind)}</Link>
          : <button type="button" className="btn" disabled aria-busy>{t(main.kind)}</button>)}
      </div>
    </footer>
  );
}
