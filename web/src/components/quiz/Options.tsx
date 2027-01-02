import { useTranslations } from "next-intl";
import type { Choice } from "@/lib/claims";

/** 选项，还没揭晓：点一下就选中。focus 的判断靠 data-option（lib/quiz/keys）。 */
export function OptionPicker({ choices, lang, picked, onPick }: { choices: Choice[]; lang?: string; picked: string[]; onPick: (label: string) => void }) {
  return (
    <div className="options">
      {choices.map((c) => (
        <button key={c.label} type="button" className="option" data-option aria-pressed={picked.includes(c.label)} onClick={() => onPick(c.label)}>
          <span className="letter">{c.label}</span>
          <span className="option-body" lang={lang}>{c.body}</span>
        </button>
      ))}
    </div>
  );
}

/**
 * 选项，揭晓之后：每项下面写它自己的点评。对错既有颜色也有字，⛔ 不只靠颜色。
 * answer 没有 = 这题判不了对错；picked 没有 = 只是在看这道题，没作答。
 */
export function OptionReview({ choices, lang, answer, picked = "" }: { choices: Choice[]; lang?: string; answer?: string; picked?: string }) {
  const t = useTranslations("quiz");
  return (
    <div className="options">
      {choices.some((c) => c.explanation && !c.explanation.localized) && <p className="text-[0.84rem] text-muted">{t("notesFallback")}</p>}
      {choices.map((c) => {
        const mine = picked.includes(c.label);
        const right = answer?.includes(c.label) ?? false;
        const wrong = answer != null && mine && !right;
        const tag = right ? t(mine ? "tagRightPicked" : "tagRight") : mine ? t("tagPicked") : null;
        return (
          <section key={c.label} className={`option ${right ? "right" : wrong ? "wrong" : ""}`}>
            <span className="letter">{c.label}</span>
            <div className="option-body">
              <h3><span lang={lang}>{c.body}</span>{tag && <em>{tag}</em>}</h3>
              {c.explanation && <p lang={c.explanation.locale}>{c.explanation.body}</p>}
            </div>
          </section>
        );
      })}
    </div>
  );
}
