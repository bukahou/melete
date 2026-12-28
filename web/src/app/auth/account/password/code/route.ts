import { callAsMember, deviceCredentialOnly, memberAnswer } from "@/lib/accountRelay";

/** 改密码第一步：往自己验证过的邮箱寄验证码。寄到哪由接口定，⛔ 不收页面给的地址。 */
export async function POST(req: Request) {
  return memberAnswer(await callAsMember(req.headers, "/auth/password/code", await deviceCredentialOnly()));
}
