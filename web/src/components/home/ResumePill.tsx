import Link from "next/link";
import { Play } from "lucide-react";
import type { DrillCursor } from "@/lib/claims";
import { drillHref } from "@/lib/drillSpec";
import type { HomeT } from "./PassEstimate";

/**
 * 「继续上次」：悬浮在右下角的胶囊，⛔ 没有作答记录就不出现（由调用方决定）。
 *
 * 它和四个入口不是一类东西：那四个是「按什么条件出题」的并列选择，它是「回到正在做的那一组」，
 * 而且有时根本不存在，不该长期占着版面。整页唯一的强调色实底就在这里。
 */
export function ResumePill({ t, slug, cursor }: { t: HomeT; slug: string; cursor: DrillCursor }) {
  return (
    <Link href={drillHref(slug, cursor.context, { i: cursor.offset })}
          className="pointer-events-auto flex items-center gap-2.5 rounded-full bg-accent px-4 py-2.5 leading-snug text-accent-fg shadow-[0_4px_12px_rgb(0_0_0/0.18)] transition hover:brightness-110">
      <Play size={14} fill="currentColor" className="shrink-0" aria-hidden />
      <span>
        <span className="block text-[0.88rem] font-semibold">{t("drillContinue")}</span>
        <span className="block text-[0.7rem] opacity-85 tabular-nums">
          {cursor.finished ? t("continueFinished") : t("continueAt", { no: cursor.offset + 1, total: cursor.total })}
        </span>
      </span>
    </Link>
  );
}
