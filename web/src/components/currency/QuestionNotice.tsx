import { useLocale, useTranslations } from "next-intl";
import type { RenamedNotice, RetiredNotice } from "@/lib/claims";
import { retiredHref } from "@/lib/drillSpec";
import { longDate } from "@/lib/format";

/** 做题页里点开的都开新标签页：在同一页里走开，答过的状态就没了。 */
const NEW_TAB = { target: "_blank", rel: "noopener" };

/**
 * 停用的题顶上的说明。revealed 之前只说停用了，⛔ 不说是哪个服务、现在用什么：那等于提示答案。
 */
export function RetiredQuestionNotice({ slug, items, revealed }: { slug: string; items: readonly RetiredNotice[]; revealed: boolean }) {
  const t = useTranslations("retired");
  const quiz = useTranslations("quiz");
  const locale = useLocale();
  if (items.length === 0) return null;
  return (
    <div className="note mb-4">
      <b className="block font-semibold text-ink">{t("noticeTitle")}</b>
      {!revealed && t("noticeBefore")}
      {revealed && items.map((x) => {
        const date = x.stage === "closed" ? x.closedOn : x.endedOn;
        return (
          <p key={x.key}>
            {date ? t(`say_${x.stage}`, { name: x.name, date: longDate(date, locale) }) : t("say_endedNoDate", { name: x.name })}{" "}
            {x.replacement ? t("sayNow", { text: x.replacement }) : t("noReplacement")}{" "}
            <a href={retiredHref(slug, x.key)} {...NEW_TAB} className="underline underline-offset-4">{t("open")}<span className="sr-only">{quiz("newTab")}</span></a>
          </p>
        );
      })}
    </div>
  );
}

/** 题面用了旧说法：现在叫什么。⛔ 揭晓后才给 —— 名字常常就是答案。 */
export function RenamedQuestionNotice({ items }: { items: readonly RenamedNotice[] }) {
  const t = useTranslations("retired");
  if (items.length === 0) return null;
  return (
    <div className="note mt-5">
      {items.map((x) => (
        <p key={x.key}>
          {t.rich(x.kind, { old: x.oldName, new: x.newName, b: (text) => <b className="font-semibold text-ink">{text}</b> })}{x.note && ` ${x.note}`}
        </p>
      ))}
    </div>
  );
}
