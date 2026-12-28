import { NextResponse } from "next/server";
import { oidc } from "@/lib/auth";
import { callAsGuest, refused, succeeded, thisDevice, textFields, type ApiAnswer } from "@/lib/accountRelay";
import { isKnownReason } from "@/lib/accountFailure";
import { commitSignIn, logAuth, safeReturnPath, type TokenPair } from "@/lib/session";

/**
 * 用密码登录：转发给 API 换 token，再把 token 落进 httpOnly cookie。
 *
 * 两种交法，做的是同一件事：
 *   · 页面上的脚本交 JSON，回 JSON —— 没成时填过的都还在；
 *   · 脚本没跑起来时，浏览器直接提交表单，回 303。
 * 这个环境没开密码登录时，API 回 404，这里也是 404。
 */
export async function POST(req: Request) {
  const scripted = req.headers.get("content-type")?.includes("json") ?? false;
  const fields = scripted ? await textFields(req, "username", "password") : null;
  const form = fields ? null : await req.formData();
  const username = fields?.username ?? String(form?.get("username") ?? "");
  const password = fields?.password ?? String(form?.get("password") ?? "");
  const answer = await callAsGuest(req.headers, "/auth/password", { username, password, ...(await thisDevice(req.headers)) });
  if (answer.status === 404) return new NextResponse(null, { status: 404 });

  const signedIn = answer.status === 200;
  const out = form ? redirectTo(signedIn, answer, safeReturnPath(String(form.get("return") ?? ""))) : signedIn ? succeeded() : refused(answer);
  if (signedIn) {
    commitSignIn(out, answer.body as unknown as TokenPair);
    logAuth("login.password");
  }
  return out;
}

/** 没成的回登录页。网址里只有原因码与还要等多少秒，⛔ 不带填过的东西，也不带接口的文字。 */
function redirectTo(signedIn: boolean, { body }: ApiAnswer, returnTo: string): NextResponse {
  const to = new URL(signedIn ? returnTo : "/auth/login/password", oidc.origin);
  if (!signedIn) {
    to.searchParams.set("return", returnTo);
    to.searchParams.set("error", isKnownReason(body?.reason) ? body.reason : "failed");
    if (typeof body?.retryAfter === "number") to.searchParams.set("wait", String(body.retryAfter));
  }
  return NextResponse.redirect(to, 303); // 303：把 POST 变 GET，刷新时不重复提交
}
