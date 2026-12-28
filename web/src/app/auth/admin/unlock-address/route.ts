import { callAsMember, memberAnswer, textFields } from "@/lib/accountRelay";

/** 管理员提前解开一个来源的登录锁定。 */
export async function POST(req: Request) {
  return memberAnswer(await callAsMember(req.headers, "/admin/lockouts/addresses/unlock", await textFields(req, "address")), (body) => body);
}
