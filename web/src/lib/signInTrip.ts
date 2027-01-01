/**
 * 从这个浏览器出发去第三方登录的一趟：出发时在浏览器里记一把随机的钥匙，同一把跟着往返走，回来时核对对得上才登录 ——
 * 登进来的就是在这个浏览器里点登录的那个人。一趟只认一次；同时开着几个登录页时各记各的。
 *
 * 纯逻辑，cookie 的读写在 session.ts。
 */
export interface SignInTrip {
  key: string;
  /** 登录好之后回到哪（已经过 safeReturnPath） */
  returnTo: string;
  /** 这趟是登录着的人去再确认一次本人：出发时登录着的账号编号 */
  confirming?: string;
}

/** 与接口那边的往返状态（10 分钟）差不多长，多留一点给它送回来的路上 */
export const TRIP_TTL_S = 15 * 60;
const MAX_TRIPS = 5;
/** 浏览器一个 cookie 最多 4096 字节，连名字与属性 */
const MAX_BYTES = 3_500;

function readTrips(cookie: string | null | undefined): SignInTrip[] {
  try {
    const kept = JSON.parse(cookie || "[]") as unknown;
    return Array.isArray(kept) ? kept.filter((t): t is SignInTrip => typeof t?.key === "string" && t.key !== "" && typeof t.returnTo === "string") : [];
  } catch {
    return [];
  }
}

const bytesOf = (trips: SignInTrip[]) => encodeURIComponent(JSON.stringify(trips)).length;

/** 加上一趟，返回新的 cookie 内容；太多、太长时丢掉最早的。回去的地址长到一趟都放不下的，回首页。 */
export function withTrip(cookie: string | null | undefined, trip: SignInTrip): string {
  if (bytesOf([trip]) > MAX_BYTES) trip = { ...trip, returnTo: "/" };
  const trips = [...readTrips(cookie), trip].slice(-MAX_TRIPS);
  while (trips.length > 1 && bytesOf(trips) > MAX_BYTES) trips.shift();
  return JSON.stringify(trips);
}

/** 取走一趟；对不上的是 null。rest 是取走之后的 cookie 内容，null = 没有别的了。 */
export function takeTrip(cookie: string | null | undefined, key: string | null): { trip: SignInTrip | null; rest: string | null } {
  const trips = readTrips(cookie);
  const trip = trips.find((t) => t.key === key) ?? null;
  const others = trips.filter((t) => t !== trip);
  return { trip, rest: others.length > 0 ? JSON.stringify(others) : null };
}
