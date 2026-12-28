import "server-only";
import { connection } from "next/server";
import type { components } from "./api.gen";
import { logAuth } from "./session";

/** 注册、设密码的页面要的规则与开关，全部由接口给，⛔ 网页这边不另写一份。 */
export type AccountOptions = components["schemas"]["AccountOptions"];

/**
 * 用户名 + 密码的账号在这个环境里开不开。
 *   on       开着
 *   off      没开（接口回 404）
 *   unknown  问不到，也从来没问到过
 */
export type AccountAvailability = { state: "on"; options: AccountOptions } | { state: "off" | "unknown" };

const BASE = process.env.MELETE_API_BASE ?? "http://localhost:8899/api/v1";
/** 登录页要等它，⛔ 不能等久：接口卡住时，用 Google 登录的人照样要能马上看到按钮 */
const TIMEOUT_MS = 2_000;

let lastAnswer: AccountAvailability | null = null;

/**
 * 每次都问，不缓存：开关与规则跟着接口的部署走，而这一问不碰数据库。
 * 问不到时用上一次问到的，好让偶尔的一次抖动不改变页面；从没问到过才是 unknown，登录页按「没开」画 —— Google 登录不受影响。
 */
export async function getAccountAvailability(): Promise<AccountAvailability> {
  await connection(); // ⛔ 不能在构建时问一次就定死
  try {
    const res = await fetch(`${BASE}/auth/options`, { cache: "no-store", signal: AbortSignal.timeout(TIMEOUT_MS) });
    if (res.status === 404) return (lastAnswer = { state: "off" });
    if (res.ok) return (lastAnswer = { state: "on", options: (await res.json()) as AccountOptions });
    logAuth("options.failed", { status: res.status });
  } catch {
    logAuth("options.failed", { status: null });
  }
  return lastAnswer ?? { state: "unknown" };
}
