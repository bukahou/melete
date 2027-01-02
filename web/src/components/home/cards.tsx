import Link from "next/link";
import { CoverArt } from "@/components/cover/CoverArt";
import type { OpenSet, TopicMapGroup } from "@/lib/claims";
import { drillHref, isShrinking, sectionHref } from "@/lib/drillSpec";
import { setProgress } from "./heroSlides";
import type { HomeT } from "./text";

/** ⛔ 卡片都不预取：一屏几十张，预取就是几十个请求。 */

/** 接着做的一组：封面在右边，下面一条到哪了。会缩短的集合没有「到哪了」，只有还剩几题。 */
export function OpenSetCard({ t, slug, set, label }: { t: HomeT; slug: string; set: OpenSet; label: string }) {
  const { context, offset, total } = set;
  return (
    <Link href={drillHref(slug, context, { i: offset, via: "home" })} prefetch={false} className="wide-card">
      <CoverArt cover={set.cover} framing="wide" />
      <span>
        <strong>{label}</strong>
        <small className="num">{setProgress(t, context, offset, total)}</small>
        {!isShrinking(context) && <span className="bar bar-progress"><span style={{ width: `${(offset / total) * 100}%` }} /></span>}
      </span>
    </Link>
  );
}

/** 一个大类：有几个考点、做过几题。 */
export function GroupCard({ t, slug, group }: { t: HomeT; slug: string; group: TopicMapGroup }) {
  return (
    <Link href={sectionHref(slug, group.sectionId)} prefetch={false} className="wide-card group-card">
      <CoverArt cover={group.cover} framing="wide" />
      <span>
        <strong>{group.name}</strong>
        {/* 分两截，窄的时候从中间折行 */}
        <small className="num"><span>{t("groupTopics", { n: group.topicCount ?? 0 })}</span> <span>{t("seenOf", { seen: group.seenCount ?? 0, count: group.questionCount ?? 0 })}</span></small>
      </span>
    </Link>
  );
}
