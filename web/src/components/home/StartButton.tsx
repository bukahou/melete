import Link from "next/link";
import { ArrowRight } from "lucide-react";
import type { DrillCursor, Progress } from "@/lib/claims";
import { drillHref } from "@/lib/drillSpec";
import type { StudyGroup } from "@/lib/studyGroups";
import type { HomeT } from "./Headline";

/**
 * 首页唯一的实底按钮：接着上次做；还没有记录时从第一组开始。
 * 接到哪一组、第几题由接口定（GET /me/resume 的 cursor），⛔ 这里不推算。
 */
export function StartButton({ t, slug, cursor, progress, first, firstLabel }: {
  t: HomeT;
  slug: string;
  cursor?: DrillCursor;
  progress: Progress;
  first?: StudyGroup;
  firstLabel?: string;
}) {
  if (cursor) {
    return (
      <Go href={drillHref(slug, cursor.context, { i: cursor.offset, via: "home" })} title={t("resume")}
          sub={cursor.finished ? t("resumeFinished") : t("resumeProgress", { seen: progress.seenCount, unseen: progress.unseenCount })} />
    );
  }
  if (!first) return null;
  return <Go href={drillHref(slug, first.ctx, { via: "home" })} title={t("start")} sub={t("startFrom", { group: firstLabel ?? "" })} />;
}

function Go({ href, title, sub }: { href: string; title: string; sub: string }) {
  return (
    <Link href={href} className="go">
      <span><strong>{title}</strong><small>{sub}</small></span>
      <ArrowRight size={20} strokeWidth={1.7} className="shrink-0" aria-hidden />
    </Link>
  );
}
