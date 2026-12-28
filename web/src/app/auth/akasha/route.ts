import { randomBytes } from "node:crypto";
import { NextResponse } from "next/server";
import { oidc } from "@/lib/auth";
import { commitTripCookie, decodeAccountId, readAccessToken, readTripCookie, safeReturnPath } from "@/lib/session";
import { withTrip } from "@/lib/signInTrip";

/**
 * 发起第三方登录：直接把浏览器送去 api 的 /auth/oidc/start。
 * 与上游之间的 state / nonce / PKCE 全在 api 侧；这里只记「这趟是从这个浏览器开始的」，回来时核对（lib/signInTrip.ts）。
 *
 * ?return= 登录好回到哪；?confirm=1 登录着的人再确认一次本人（管理员做要紧的事之前）：回来的还是同一个账号才回到那里。
 */
export async function GET(req: Request) {
  const asked = new URL(req.url).searchParams;
  const confirming = asked.has("confirm") ? decodeAccountId(await readAccessToken()) : null;
  const key = randomBytes(24).toString("base64url");
  const start = new URL(`${oidc.apiPublicBase}/auth/oidc/start`);
  start.searchParams.set("next", `/auth/callback?attempt=${key}`);
  const out = NextResponse.redirect(start, { headers: { "cache-control": "no-store" } });
  commitTripCookie(out, withTrip(await readTripCookie(), { key, returnTo: safeReturnPath(asked.get("return")), ...(confirming ? { confirming } : {}) }));
  return out;
}
