import type { DrillContext } from "./claims";
import { parseDrillMode } from "./claims";
import { pickQuery } from "./pickForm";

/**
 * 出题入口的唯一翻译层（P9 第 4 步）：URL ⇄ DrillContext ⇄ 出题条件。
 *
 * ⭐ DrillContext 就是「一个题目集合」本身 —— 它随作答落库，首页「继续」再从它重建入口
 *   （P9 #13：不存游标表）。所以刷题页、首页、各入口页都只经过这里：
 *   · contextFromSearch  URL → 出处（刷题页）
 *   · drillHref          出处 → URL（入口页 / 继续 / 翻页）
 *   · setHref            出处 → 题目列表页 URL（历年 / 分组、按考纲域点进来的那一页）
 *   · backHref           从做题页、题目列表页返回时去哪
 *   · listParams         出处 → 取题参数（与后端 drillQueryFromContext 是同一张表）
 * ⛔ 任何一处自己拼 URL，「继续」就可能回到别的集合上，而且不报错。
 *
 * 这个文件不 import 服务端模块 —— 客户端组件也要用它。
 */

/** URL 上的短键。⚠️ i / done 是位置、via 是从哪来的，都不属于集合 —— 不进 DrillContext。 */
type Search = Record<string, string | string[] | undefined>;

const one = (v: string | string[] | undefined) => (Array.isArray(v) ? v[0] : v);
const int = (v: string | string[] | undefined) => {
  const n = Number(one(v));
  return Number.isInteger(n) && n > 0 ? n : undefined;
};
const ids = (v: string | string[] | undefined) =>
  (Array.isArray(v) ? v : v ? [v] : [])
    .flatMap((s) => s.split(","))
    .map(Number)
    .filter((n) => Number.isInteger(n) && n > 0);

const STATUSES = ["all", "wrong", "unseen", "bookmarked", "contested"] as const;
type Status = (typeof STATUSES)[number];

/**
 * URL → 出处。认不出的组合一律回到 `{mode:"all"}`（整个题库按题号），⛔ 不报错。
 * 旧链接（`mode=` / `tag=` / `contested=true`）照常解析 —— 学习台还在用它们。
 */
export function contextFromSearch(sp: Search): DrillContext {
  const m = one(sp.m);
  const session = one(sp.s);
  const noFrom = int(sp.from);
  const noTo = int(sp.to);
  const range = {
    ...(session != null ? { session } : {}),
    ...(noFrom ? { noFrom } : {}),
    ...(noTo ? { noTo } : {}),
  };
  const tagIds = ids(sp.t);
  const termId = int(sp.term);
  const withinTagIds = ids(sp.d);

  switch (m) {
    case "year":
      if (Object.keys(range).length > 0) return { mode: "year", ...range };
      break;
    case "domain":
      if (tagIds.length > 0 || termId) return { mode: "domain", tagIds, ...(termId ? { termId } : {}) };
      break;
    case "pick": {
      const st = one(sp.st);
      const status: Status = (STATUSES as readonly string[]).includes(st ?? "") ? (st as Status) : "all";
      const seed = Number(one(sp.seed));
      return {
        mode: "pick", status, ...(tagIds.length ? { tagIds } : {}), ...(withinTagIds.length ? { withinTagIds } : {}), ...range,
        ...(one(sp.seed) != null && Number.isInteger(seed) && seed >= 0 ? { seed } : {}),
      };
    }
    case "random": {
      const seed = Number(one(sp.seed));
      const count = int(sp.n);
      if (Number.isInteger(seed) && seed >= 0 && count) return { mode: "random", seed, count };
      break;
    }
  }
  // ---- 旧链接 ----
  const legacy = parseDrillMode(one(sp.mode));
  if (legacy) return { mode: legacy };
  const tag = ids(sp.tag)[0];
  if (tag) return { mode: "tag", tagId: tag };
  if (one(sp.contested) === "true") return { mode: "contested" };
  return { mode: "all" };
}

/** 出处 → URL 查询串（集合本身，不含位置）。刷题页与题目列表页共用 —— 两页对同一个集合必须写出同一串。 */
function contextQuery(c: DrillContext): URLSearchParams {
  const q = new URLSearchParams();
  switch (c.mode) {
    case "year":
    case "domain":
    case "pick":
    case "random":
      q.set("m", c.mode);
      if (c.session != null) q.set("s", c.session);
      if (c.noFrom) q.set("from", String(c.noFrom));
      if (c.noTo) q.set("to", String(c.noTo));
      if (c.tagIds?.length) q.set("t", c.tagIds.join(","));
      if (c.withinTagIds?.length) q.set("d", c.withinTagIds.join(","));
      if (c.termId) q.set("term", String(c.termId));
      if (c.mode === "pick" && c.status && c.status !== "all") q.set("st", c.status);
      if (c.seed != null) q.set("seed", String(c.seed));
      if (c.count) q.set("n", String(c.count));
      break;
    case "tag":
      if (c.tagId != null) q.set("tag", String(c.tagId));
      break;
    case "contested":
      q.set("contested", "true");
      break;
    case "all":
      break;
    default:
      q.set("mode", c.mode);
  }
  return q;
}

/** 出处 → 刷题页 URL。pos 是位置（i = offset，done = 会缩短的集合里已做几题）与从哪一页来的。 */
export function drillHref(slug: string, c: DrillContext, pos: { i?: number; done?: number; via?: Via } = {}): string {
  const q = contextQuery(c);
  if (pos.i) q.set("i", String(pos.i));
  if (pos.done) q.set("done", String(pos.done));
  if (pos.via) q.set("via", pos.via);
  const qs = q.toString();
  return `/banks/${slug}/drill${qs ? `?${qs}` : ""}`;
}

/**
 * 出处 → 题目列表页 URL：先看这一组有哪些题、各自做得怎样，点哪题从哪题开始。
 * 只给「历年 / 分组」「按考纲域」两种入口 —— 列表第 i 行 = 刷题页 offset i（同一个出处、同一个 listParams）。
 */
export function setHref(slug: string, c: DrillContext, via?: Origin): string {
  const q = contextQuery(c);
  if (via) q.set("via", via);
  const qs = q.toString();
  return `/banks/${slug}/practice/set${qs ? `?${qs}` : ""}`;
}

/** 一个考点（或一类考点）的去处：现在是它的题目列表。各处的考点卡片、地图格子、题目上的考点都只经过这里。 */
export const topicHref = (slug: string, tagIds: number[], via?: Origin) => setHref(slug, { mode: "domain", tagIds }, via);
/** 「全部考点」的去处。 */
export const allTopicsHref = (slug: string) => practiceHref(slug, "domain");

/** 自选条件页 URL，条件照出处摆好。 */
export function pickHref(slug: string, c: DrillContext): string {
  const qs = pickQuery(c).toString();
  return `/banks/${slug}/practice/pick${qs ? `?${qs}` : ""}`;
}

/** 用语集里的一个术语。 */
export const termHref = (slug: string, termId: number) => `/banks/${slug}/glossary/${termId}`;

/**
 * 从哪一页来的，写在地址里（via=），返回时回到那里。
 * 只认这几个名字，⛔ 不收地址 —— 不然别人给的链接能把「退出」指到任何地方去。
 * 没写的时候按出处推得出来：见 backHref。set:… 是从题目列表页来的，后半截是那张列表自己从哪来的。
 */
const ORIGINS = ["home", "history", "year", "bookmarks"] as const;
export type Origin = (typeof ORIGINS)[number];
export type Via = Origin | `set:${Origin}`;

const isOrigin = (v: string | undefined): v is Origin => (ORIGINS as readonly string[]).includes(v ?? "");

export function parseOrigin(v: string | string[] | undefined): Origin | undefined {
  const raw = one(v);
  return isOrigin(raw) ? raw : undefined;
}

export function parseVia(v: string | string[] | undefined): Via | undefined {
  const raw = one(v);
  if (!raw?.startsWith("set:")) return parseOrigin(raw);
  const from = parseOrigin(raw.slice(4));
  return from && `set:${from}`;
}

/** 练题四种练法里的一种。 */
export const practiceHref = (slug: string, way: "year" | "domain" | "pick" | "random") => `/banks/${slug}/practice/${way}`;

function originHref(slug: string, origin: Origin): string {
  switch (origin) {
    case "home": return "/";
    case "history": return `/banks/${slug}`;
    case "year": return practiceHref(slug, "year");
    case "bookmarks": return "/bookmarks";
  }
}

/** 做题页退出去哪：写了从哪来就回哪；没写的，照这批题是从哪个入口出的推。 */
export function backHref(slug: string, c: DrillContext, via?: Via): string {
  if (isOrigin(via)) return originHref(slug, via);
  const listFrom = parseOrigin(via?.slice(4));
  switch (c.mode) {
    case "year":
      return setHref(slug, c, listFrom);
    case "domain":
      return c.termId ? termHref(slug, c.termId) : setHref(slug, c, listFrom);
    case "pick":
      return pickHref(slug, c);
    case "random":
      return practiceHref(slug, "random");
    default:
      return "/";
  }
}

/** 题目列表页返回去哪。 */
export const setBackHref = (slug: string, c: DrillContext, origin?: Origin) =>
  origin ? originHref(slug, origin) : practiceHref(slug, c.mode === "year" ? "year" : "domain");

/** 出处 → 取题参数。⚠️ 与后端 httpapi/drill.go 的 drillQueryFromContext 是同一张表，两边一起改。 */
export type ListParams = {
  tags?: number[];
  anyTag?: number[];
  withinTag?: number[];
  term?: number;
  contested?: boolean;
  bookmarked?: boolean;
  mode?: "wrong" | "unsure" | "unseen" | "due";
  session?: string;
  noFrom?: number;
  noTo?: number;
  seed?: number;
  take?: number;
};

export function listParams(c: DrillContext): ListParams {
  const range = { session: c.session ?? undefined, noFrom: c.noFrom ?? undefined, noTo: c.noTo ?? undefined };
  switch (c.mode) {
    case "year":
      return range;
    case "domain":
      // 按术语练：tagIds 是留给不认得 termId 的客户端的，⛔ 不一起用
      return c.termId ? { term: c.termId } : { anyTag: c.tagIds ?? [] };
    case "pick": {
      const p: ListParams = { ...range, anyTag: c.tagIds?.length ? c.tagIds : undefined,
        withinTag: c.withinTagIds?.length ? c.withinTagIds : undefined, seed: c.seed ?? undefined };
      if (c.status === "wrong" || c.status === "unseen") p.mode = c.status;
      if (c.status === "bookmarked") p.bookmarked = true;
      if (c.status === "contested") p.contested = true;
      return p;
    }
    case "random":
      return { seed: c.seed ?? undefined, take: c.count ?? undefined };
    case "tag":
      return { tags: c.tagId != null ? [c.tagId] : [] };
    case "contested":
      return { contested: true };
    case "wrong":
    case "unsure":
    case "unseen":
    case "due":
      return { mode: c.mode };
    default:
      return {};
  }
}

/**
 * 会缩短的集合：做完的题离开集合，答完之后回 offset 0。
 * 其余集合（按题号 / 按种子）是「一轮」：做到最后给本轮小结。
 */
export function isShrinking(c: DrillContext): boolean {
  const m = listParams(c).mode;
  return m != null;
}
