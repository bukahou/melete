import { callAsMember, memberAnswer, textFields } from "@/lib/accountRelay";

/** 验证邮箱第一步：往那个地址寄验证码。验证过的不能再换，由接口拒绝（email_unchangeable）。登录有一段时间了的，接口会要求先确认本人（reauth_required）。 */
export async function POST(req: Request) {
  const { email } = await textFields(req, "email");
  return memberAnswer(await callAsMember(req.headers, "/auth/email/code", { newEmail: email }));
}
