import "server-only";

import { notFound, unstable_rethrow } from "next/navigation";
import { ApiError } from "./api";

/** 页面要的数据；题库不存在或这个账号看不到（接口都是 404）就是「找不到这一页」。 */
export async function orNotFound<T>(load: Promise<T>): Promise<T> {
  try {
    return await load;
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) notFound();
    throw e;
  }
}

/** 地址里的编号。不是正整数的没有对应的东西，就是「找不到这一页」，⛔ 不拿去问接口（接口会当成请求写错了）。 */
export function idFromPath(raw: string): number {
  const id = Number(raw);
  if (!/^\d+$/.test(raw) || id === 0 || !Number.isSafeInteger(id)) notFound();
  return id;
}

/** 取不到也能照常画的数据：接口给不了就当没有。会话过期的重定向照样放行。 */
export async function optional<T>(load: Promise<T>): Promise<T | undefined> {
  try {
    return await load;
  } catch (e) {
    unstable_rethrow(e);
    if (e instanceof ApiError) return undefined;
    throw e;
  }
}
