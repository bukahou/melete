import type { CSSProperties, ReactNode } from "react";
import Link from "next/link";
import { X } from "lucide-react";
import { useTranslations } from "next-intl";
import { PLAIN_COVER } from "@/lib/cover/paintCover";

/**
 * 做题时整页只有题目：顶上一个退出、这一步相关的东西，和从上面透下来的一点颜色。
 * exit 是退出去哪 —— 从题目列表进来的回那张列表；hue 是封面的色相。
 */
export function QuizFrame({ exit, hue = PLAIN_COVER.hue, top, children }: { exit: string; hue?: number; top?: ReactNode; children: ReactNode }) {
  const t = useTranslations("quiz");
  return (
    <div className="quiz-frame" style={{ "--hue": hue } as CSSProperties}>
      <header className="quiz-top">
        <Link href={exit} className="round-button" aria-label={t("exit")} title={t("exit")}><X size={19} aria-hidden /></Link>
        {top}
      </header>
      {children}
    </div>
  );
}
