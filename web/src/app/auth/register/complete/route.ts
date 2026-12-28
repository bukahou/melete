import { callAsGuest, passwordSet, textFields, thisDevice } from "@/lib/accountRelay";

/** 注册第二步：验证码对得上就建号，并登录这台设备。 */
export async function POST(req: Request) {
  const fields = await textFields(req, "username", "email", "code", "password");
  return passwordSet(await callAsGuest(req.headers, "/auth/register", { ...fields, ...(await thisDevice(req.headers)) }));
}
