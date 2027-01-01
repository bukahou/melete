import Image from "next/image";
import Link from "next/link";
import { useTranslations } from "next-intl";
import logo from "@/app/icon.svg";

/** 做题页的顶栏：回首页、做到第几题、右边的操作（收藏）与退出。exit 是退出去哪 —— 从题目列表进来的回那张列表。 */
export function QuizBar({ exit, progress, children }: {
  exit: string; progress?: { at: number; of: number; label: string }; children?: React.ReactNode;
}) {
  const t = useTranslations("quiz");
  return (
    <header className="quiz-bar">
      <Link href="/" aria-label={t("home")} className="grid size-11 place-items-center"><Image src={logo} alt="" width={34} height={34} priority unoptimized /></Link>
      {progress ? (
        <div className="quiz-progress">
          <b>{progress.at} <span>/ {progress.of}</span></b>
          <span role="progressbar" aria-label={progress.label} aria-valuemin={0} aria-valuenow={progress.at} aria-valuemax={progress.of}>
            <span style={{ width: `${Math.min(100, (progress.at / Math.max(progress.of, 1)) * 100)}%` }} />
          </span>
        </div>
      ) : <span />}
      <div className="quiz-bar-actions">
        {children}
        <Link href={exit}>{t("exit")}</Link>
      </div>
    </header>
  );
}
