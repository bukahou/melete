import { callAsMember, memberAnswer, textFields } from "@/lib/accountRelay";

/** 管理员提前解开一个账号的登录锁定。 */
export async function POST(req: Request) {
  const { userId } = await textFields(req, "userId");
  return memberAnswer(await callAsMember(req.headers, `/admin/users/${encodeURIComponent(userId)}/unlock`, {}), (body) => body);
}
