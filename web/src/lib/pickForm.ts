import type { DrillContext } from "./claims";

/**
 * 自选条件页的地址 ⇄ 出处。
 *   st   状态单选
 *   t    标签，可重复；一个分组的值是逗号串 ⇒ 全部拍平成并集
 *   d    另一组标签，写法同 t：两组之间取交集。只选了考点或只选了考纲域时只有 t
 *   r    范围："" 全部 / "s:<session>" 一套卷子 / "n:<from>-<to>" 一段题号
 *   seed 打乱顺序（可选）
 *   f    1 = 只要精选的。页面按账号现在的选择给，⛔ 不写进自选条件页的地址
 *
 * 列表（list 路由）、页面初始状态、从做题页返回都用这一处 ——
 *   各解析一份的话，列表里看到的与点进去做的就可能是两个集合，而且不报错。
 */
const STATUSES = new Set(["all", "wrong", "unseen", "bookmarked", "contested"]);

const idsOf = (q: URLSearchParams, key: string) =>
  [...new Set(q.getAll(key).flatMap((v) => v.split(",")).map(Number).filter((n) => Number.isInteger(n) && n > 0))];

export function pickContextFromForm(q: URLSearchParams): DrillContext {
  const st = q.get("st") ?? "all";
  const ctx: DrillContext = { mode: "pick", status: (STATUSES.has(st) ? st : "all") as DrillContext["status"] };
  const tagIds = idsOf(q, "t"), withinTagIds = idsOf(q, "d");
  if (tagIds.length) ctx.tagIds = tagIds;
  if (withinTagIds.length) ctx.withinTagIds = withinTagIds;
  const r = q.get("r") ?? "";
  if (r.startsWith("s:")) ctx.session = r.slice(2);
  const m = /^n:(\d+)-(\d+)$/.exec(r);
  if (m) Object.assign(ctx, { session: "", noFrom: Number(m[1]), noTo: Number(m[2]) });
  const seed = Number(q.get("seed"));
  if (q.get("seed") && Number.isInteger(seed) && seed >= 0) ctx.seed = seed;
  if (q.get("f") === "1") ctx.featuredOnly = true;
  return ctx;
}

/** 反过来：出处 → 自选条件页的查询串。 */
export function pickQuery(c: DrillContext): URLSearchParams {
  const q = new URLSearchParams();
  if (c.status && c.status !== "all") q.set("st", c.status);
  c.tagIds?.forEach((id) => q.append("t", String(id)));
  c.withinTagIds?.forEach((id) => q.append("d", String(id)));
  const r = rangeValue(c);
  if (r) q.set("r", r);
  if (c.seed != null) q.set("seed", String(c.seed));
  return q;
}

/** 一段范围（一套卷子或一段题号）在 r 里怎么写。 */
export function rangeValue(c: Pick<DrillContext, "session" | "noFrom" | "noTo">): string {
  if (c.noFrom && c.noTo) return `n:${c.noFrom}-${c.noTo}`;
  return c.session ? `s:${c.session}` : "";
}

/**
 * 页面上选了哪些：考点一组、考纲域一组。考纲域那一组里的值是一个考纲域的 id，或者一个分组（它下面几个考点的 id，逗号连着）。
 * 同一组里选几个是「或」，两组之间是「且」。
 */
export type PickSelection = { topics: string[]; domains: string[] };

export function selectionQuery({ topics, domains }: PickSelection): URLSearchParams {
  const q = new URLSearchParams();
  const [first, second] = topics.length > 0 ? [topics, domains] : [domains, []];
  first.forEach((v) => q.append("t", v));
  second.forEach((v) => q.append("d", v));
  return q;
}

/** 地址里的标签 → 页面上哪几项是选中的。tree 是考纲域那一组里可选的值。 */
export function selectionOf(c: DrillContext, tree: readonly string[]): PickSelection {
  const text = (ids: readonly number[] | null | undefined) => (ids ?? []).map(String);
  if (c.withinTagIds?.length) return { topics: text(c.tagIds), domains: treeValues(text(c.withinTagIds), tree).found };
  const { found, rest } = treeValues(text(c.tagIds), tree);
  return { topics: rest, domains: found };
}

function treeValues(ids: string[], tree: readonly string[]) {
  const found = tree.filter((v) => v.split(",").every((id) => ids.includes(id)));
  const used = new Set(found.flatMap((v) => v.split(",")));
  return { found, rest: ids.filter((id) => !used.has(id)) };
}
