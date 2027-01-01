import { useTranslations } from "next-intl";
import type { SaveState } from "@/lib/quiz/actions";

/**
 * 没记上时说出来。记上了什么都不显示。
 * ⛔ 这两句不能省：它们是「这题没记上」的唯一信号，没有它就是刷了半天白刷、两边都不报错。
 */
export function SaveNotice({ save, retry }: { save: SaveState; retry: () => void }) {
  const t = useTranslations("quiz");
  if (save === "failed") {
    return (
      <p role="alert" className="note note-warn mb-5 flex flex-wrap items-center gap-x-4">
        <span className="flex-1">{t("saveFailed")}</span>
        <button type="button" className="text-link" onClick={retry}>{t("saveRetry")}</button>
      </p>
    );
  }
  if (save === "expired") {
    return (
      <p role="alert" className="note note-warn mb-5 flex flex-wrap items-center gap-x-4">
        <span className="flex-1"><b className="block font-semibold text-ink">{t("saveExpired")}</b>{t("saveExpiredHint")}</span>
        {/* 整页重新打开：登录状态变了，页内跳转不会重画外框 */}
        <a className="text-link" href="/auth/login">{t("goLogin")}</a>
      </p>
    );
  }
  return null;
}
