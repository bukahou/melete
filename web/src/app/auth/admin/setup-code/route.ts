import { callAsMember, memberAnswer, textFields } from "@/lib/accountRelay";

/** 管理员给一个账号发设定码（重置密码）。suspected=yes：怀疑密码被别人知道了，现在的密码马上作废、全部设备退出。 */
export async function POST(req: Request) {
  const { userId, suspected } = await textFields(req, "userId", "suspected");
  return memberAnswer(await callAsMember(req.headers, `/admin/users/${encodeURIComponent(userId)}/setup-code`, { suspectedCompromise: suspected === "yes" }), (body) => body);
}
