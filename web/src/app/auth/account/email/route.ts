import { callAsMember, memberAnswer, sessionIn, textFields } from "@/lib/accountRelay";
import { clearSession } from "@/lib/session";

/**
 * 验证邮箱第二步。做成之后其它设备都退出，这台换上新的令牌。
 * signedIn 为 false = 邮箱验证好了，只是这台没换上新令牌，要重新登录。
 */
export async function POST(req: Request) {
  const done = await callAsMember(req.headers, "/auth/email/confirm", await textFields(req, "code"));
  const kept = !done.signedOut && sessionIn(done.answer) !== null;
  const out = memberAnswer(done, (body) => ({ email: body.email, signedIn: kept }));
  if (!done.signedOut && done.answer.status === 200 && !kept) clearSession(out);
  return out;
}
