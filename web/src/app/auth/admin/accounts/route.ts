import { callAsMember, memberAnswer, textFields } from "@/lib/accountRelay";

/**
 * 管理员新建账号。回答里有一次性的设定码：只经这一次交给页面，⛔ 不记日志、不放进网址、不存。
 * 没有 setupCode = 账号建好了，只是码没发出来。
 */
export async function POST(req: Request) {
  const { username, name, email, emailVerified } = await textFields(req, "username", "name", "email", "emailVerified");
  return memberAnswer(await callAsMember(req.headers, "/admin/users", {
    username, emailVerified: emailVerified === "yes", ...(name && { name }), ...(email && { email }),
  }), (body) => body);
}
