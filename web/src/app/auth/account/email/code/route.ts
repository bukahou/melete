import { callAsMember, memberAnswer, textFields } from "@/lib/accountRelay";

/** 换邮箱第一步：往新地址寄验证码。登录有一段时间了的，接口会要求先确认本人（reauth_required）。 */
export async function POST(req: Request) {
  const { email } = await textFields(req, "email");
  return memberAnswer(await callAsMember(req.headers, "/auth/email/code", { newEmail: email }));
}
