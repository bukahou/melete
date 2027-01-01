import { callAsMember, memberAnswer, textFields } from "@/lib/accountRelay";

/** 管理员给一个账号发设定码（重置密码）。suspected=yes：怀疑密码被别人知道了，现在的密码马上作废、全部设备退出。handOver=send：寄到本人的邮箱，不交回来。 */
export async function POST(req: Request) {
  const { userId, suspected, handOver } = await textFields(req, "userId", "suspected", "handOver");
  return memberAnswer(await callAsMember(req.headers, `/admin/users/${encodeURIComponent(userId)}/setup-code`, {
    suspectedCompromise: suspected === "yes", sendByEmail: handOver === "send",
  }), (body) => body);
}
