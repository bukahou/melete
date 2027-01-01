import { callAsMember, deviceCredentialOnly, memberAnswer, textFields } from "@/lib/accountRelay";
import { clearSession, commitDevice, logAuth, type TokenPair } from "@/lib/session";

/** 改密码第二步。做成之后全部设备都退出，包括这一台：清掉登录，换上新的设备凭据，由页面送去登录页。 */
export async function POST(req: Request) {
  const { code, password } = await textFields(req, "code", "password");
  const done = await callAsMember(req.headers, "/auth/password/change", { code, newPassword: password, ...(await deviceCredentialOnly()) });
  const out = memberAnswer(done, (body) => ({ passwordBreached: body.passwordBreached === true }));
  if (!done.signedOut && done.answer.status === 200) {
    clearSession(out);
    commitDevice(out, done.answer.body?.device as TokenPair["device"]);
    logAuth("password.changed");
  }
  return out;
}
