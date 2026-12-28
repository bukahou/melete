import { NextResponse } from "next/server";
import { oidc } from "@/lib/auth";
import { postAuth } from "@/lib/authApi";
import {
  commitSignIn, commitTripCookie, logAuth, readRefreshToken, readTripCookie, redeemTicket, replaceSession,
} from "@/lib/session";
import { takeTrip } from "@/lib/signInTrip";

/**
 * 第三方登录走完往返后，api 把浏览器送回这里：成功时带一张一次性票据（refresh token），没成时带原因码。
 *
 * 为什么不直接把 token 对写进 URL：web 的 token 存 httpOnly cookie，浏览器脚本
 * 读不到 fragment；而 query 会进日志。所以只走一个 refresh token，并**立刻拿它去
 * /auth/refresh 换新的一对** —— refresh 轮换让 URL 里那个用一次即废，
 * 日志里留下的是张作废的票。整个过程在服务端 route handler 里完成。
 *
 * ⭐ 先核对这趟是不是从这个浏览器开始的（lib/signInTrip.ts），对不上的票不用，当场作废。
 */
export async function GET(req: Request) {
  const asked = new URL(req.url).searchParams;
  const ticket = asked.get("ticket");
  const { trip, rest } = takeTrip(await readTripCookie(), asked.get("attempt"));
  // ⚠️ 基址取 oidc.origin，⛔ 不用 req.url —— standalone 模式下它是 0.0.0.0
  const goTo = (path: string, query: Record<string, string> = {}) => {
    const to = new URL(path, oidc.origin);
    for (const [name, value] of Object.entries(query)) to.searchParams.set(name, value);
    const out = NextResponse.redirect(to, { status: 303, headers: { "cache-control": "no-store" } });
    if (trip) commitTripCookie(out, rest); // 对得上的只认一次；对不上的不动，别的几趟还在走
    return out;
  };

  if (!trip) {
    logAuth("login.unknown-trip", { ticket: Boolean(ticket) });
    if (ticket) await postAuth("/auth/logout", { refreshToken: ticket }, req.headers).catch(() => null);
    return goTo("/auth/login", { oidc_error: "browser" });
  }
  // 没成：再确认本人的回到原来的地方（登录还在），登录的回登录页
  const failed = (reason: string) =>
    trip.confirming ? goTo(trip.returnTo, { confirm: reason }) : goTo("/auth/login", { oidc_error: reason, ...(trip.returnTo === "/" ? {} : { return: trip.returnTo }) });
  if (!ticket) return failed(asked.get("oidc_error") ?? "state");

  const { pair } = await redeemTicket(ticket, req.headers);
  if (!pair) {
    logAuth("login.ticket-failed");
    return failed("upstream");
  }
  // 确认本人时选了另一个账号回来的，就是换了一个人登录：⛔ 不回到原来那件事
  const switched = trip.confirming !== undefined && trip.confirming !== pair.accountId;
  const before = await readRefreshToken();
  if (before && before !== ticket) await replaceSession(before, pair, !switched, req.headers);
  const out = goTo(switched ? "/" : trip.returnTo);
  commitSignIn(out, pair);
  logAuth("login.oidc", { confirming: trip.confirming !== undefined, switched });
  return out;
}
