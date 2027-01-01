import { callAsMember, memberAnswer, textFields } from "@/lib/accountRelay";

/**
 * 管理员新建账号。回答里有一次性的设定码：只经这一次交给页面，⛔ 不记日志、不放进网址、不存。
 * setupCodeSent = 码寄到本人的邮箱了；两样都没有 = 账号建好了，只是码没发出来。
 *
 * handOver：send 寄过去；return 交给管理员转交，选它就是确认过这是本人的邮箱。别的一律当 send：⛔ 不能替管理员确认。
 */
export async function POST(req: Request) {
  const { name, email, handOver } = await textFields(req, "name", "email", "handOver");
  const byHand = handOver === "return";
  return memberAnswer(await callAsMember(req.headers, "/admin/users", {
    name, email, emailVerified: byHand, sendByEmail: !byHand,
  }), (body) => body);
}
