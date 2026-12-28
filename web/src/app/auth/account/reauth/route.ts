import { callAsMember, deviceCredentialOnly, memberAnswer, textFields } from "@/lib/accountRelay";

/** 确认是本人：再核对一次密码。接口当场换一套新的令牌，旧的作废。 */
export async function POST(req: Request) {
  const { password } = await textFields(req, "password");
  return memberAnswer(await callAsMember(req.headers, "/auth/reauth", { password, ...(await deviceCredentialOnly()) }));
}
