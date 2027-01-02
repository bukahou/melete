import type { TopicCatalog, TopicMapGroup, TopicMapTopic } from "./claims";
import { allTopicsHref } from "./drillSpec";

/** 全部考点能挑着看的几种。每个考点是哪一种由接口定（standing），这里只挑。 */
export const SHOWS = ["all", "unseen", "weak", "steady"] as const;
export type Show = (typeof SHOWS)[number];

/** 地址里的 show；不认识的当没写。 */
export const parseShow = (v: string | string[] | undefined): Show => SHOWS.find((s) => s === v) ?? "all";
export const showHref = (slug: string, show: Show) => `${allTopicsHref(slug)}${show === "all" ? "" : `?show=${show}`}`;

/** 一个大类和它要列出来的考点。 */
export type WallGroup = { group: TopicMapGroup; topics: TopicMapTopic[] };
/** 挑出来的考点仍按大类分；一个都不剩的大类不出现。 */
export const wallGroups = ({ groups }: TopicCatalog, show: Show): WallGroup[] =>
  groups
    .map((group) => ({ group, topics: show === "all" ? group.topics : group.topics.filter((x) => x.standing === show) }))
    .filter((g) => g.topics.length > 0);
