import { callAsGuest, refused, succeeded, textFields } from "@/lib/accountRelay";

/** 注册第一步：往邮箱寄验证码。地址已有账号时也照样说寄了，只有本人从信里知道。 */
export async function POST(req: Request) {
  const { name, email } = await textFields(req, "name", "email");
  const answer = await callAsGuest(req.headers, "/auth/register/code", { displayName: name, email });
  return answer.status === 204 ? succeeded() : refused(answer);
}
