import type { DrillContext } from "./claims";
import { inPool } from "./drillSpec";

/**
 * 一批题，照账号现在的选择取。一道精选都没有的那一批照旧给全部的题 —— 与接口给出处时同一个规则。
 * load 取到的东西要带着这一批有几题。
 */
export async function loadInPool<T extends { total: number }>(context: DrillContext, pool: { featuredOnly: boolean }, load: (c: DrillContext) => Promise<T>): Promise<{ context: DrillContext; set: T }> {
  const wanted = inPool(context, pool);
  const set = await load(wanted);
  return set.total === 0 && wanted.featuredOnly ? { context, set: await load(context) } : { context: wanted, set };
}
