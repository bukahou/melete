import { useTranslations } from "next-intl";
import type { Choice } from "@/lib/claims";

/** 选项，还没揭晓：点一下就选中。focus 的判断靠 data-option（lib/quiz/keys）。 */
export function OptionPicker({ choices, picked, onPick }: { choices: Choice[]; picked: string[]; onPick: (label: string) => void }) {
  return (
    <div className="options">
      {choices.map((c) => (
        <button key={c.label} type="button" data-option aria-pressed={picked.includes(c.label)} onClick={() => onPick(c.label)}>
          <span className="letter">{c.label}</span>
          <span>{c.body}</span>
        </button>
      ))}
    </div>
  );
}

/**
 * 选项，揭晓之后：每项下面写它自己的点评。对错既有颜色也有字，⛔ 不只靠颜色。
 * answer 没有 = 这题判不了对错；picked 没有 = 只是在看这道题，没作答。
 */
export function OptionReview({ choices, answer, picked = "" }: { choices: Choice[]; answer?: string; picked?: string }) {
  const t = useTranslations("quiz");
  return (
    <div>
      {choices.some((c) => c.explanation && !c.explanation.localized) && <p className="mb-3 text-[0.84rem] text-muted">{t("notesFallback")}</p>}
      {choices.map((c) => {
        const mine = picked.includes(c.label);
        const right = answer?.includes(c.label) ?? false;
        const wrong = answer != null && mine && !right;
        const tag = right ? t(mine ? "tagRightPicked" : "tagRight") : mine ? t("tagPicked") : null;
        return (
          <section key={c.label} className={`option-review ${right ? "right" : wrong ? "wrong" : ""}`}>
            <span className="letter">{c.label}</span>
            <div className="min-w-0">
              <h3>{c.body}{tag && <em>{tag}</em>}</h3>
              {c.explanation && <p>{c.explanation.body}</p>}
            </div>
          </section>
        );
      })}
    </div>
  );
}
