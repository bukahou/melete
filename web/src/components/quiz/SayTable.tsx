import { useLocale, useTranslations } from "next-intl";
import type { AnswerClaim, Choice } from "@/lib/claims";
import { claimTable, type ClaimRow } from "@/lib/quiz/claims";

/**
 * 各方说法：一方一行、一个选项一列。⛔ 不合并成一个「正确答案」，不一致时照实摆出来。
 * 有几方画几行，⛔ 只有一方时不叫「三方」；一方都没有时照实说。children 放在表下面（AI 为什么不同意）。
 */
export function SayTable({ claims, choices, children }: { claims: AnswerClaim[]; choices: Choice[]; children?: React.ReactNode }) {
  const t = useTranslations("quiz");
  const locale = useLocale();
  const labels = choices.map((c) => c.label);
  const { verdict, rows, sides } = claimTable(claims, labels);
  const who = (source: ClaimRow["source"]) => t(`source_${source}`);
  const names = (sources: ClaimRow["source"][]) => new Intl.ListFormat(locale, { type: "conjunction" }).format(sources.map(who));
  const answer = (a: string) => [...a].join(t("answerJoin"));

  if (verdict === "none") {
    return <section><h2 className="section-title">{t("sayNone")}</h2><p className="cap">{t("sayNoneHint")}</p></section>;
  }
  return (
    <section>
      <h2 className="section-title">{verdict === "single" ? t("saySingle", { source: who(rows[0].source) }) : t(verdict === "agree" ? "sayAgree" : "sayDisagree", { n: rows.length })}</h2>
      <p className="cap">
        {verdict === "disagree"
          ? sides.map((s) => t("saySide", { sources: names(s.sources), answer: answer(s.answer) })).join(t("comma"))
          : verdict === "agree" ? t(rows.length > 2 ? "sayAllSure" : "sayAll", { answer: answer(sides[0].answer) }) : t("sayOnly", { answer: answer(sides[0].answer) })}
      </p>
      <table className="say" style={{ "--cols": labels.length } as React.CSSProperties}>
        <thead>
          <tr><th><span className="sr-only">{t("sayWho")}</span></th>{labels.map((l) => <th key={l} scope="col">{l}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.source}>
              <th scope="row">{who(r.source)}{r.share != null && <small>{r.share}%</small>}</th>
              {r.cells.map((c) => <td key={c.label} className={c.on ? "on" : ""}>{c.text}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
      {children}
    </section>
  );
}
