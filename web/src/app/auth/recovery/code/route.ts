import { callAsGuest, deviceCredentialOnly, refused, succeeded, textFields } from "@/lib/accountRelay";

/** 找回第一步：往邮箱寄验证码与链接。有没有账号都是同一个回答。 */
export async function POST(req: Request) {
  const { email } = await textFields(req, "email");
  const answer = await callAsGuest(req.headers, "/auth/recovery/code", { email, ...(await deviceCredentialOnly()) });
  return answer.status === 204 ? succeeded() : refused(answer);
}
