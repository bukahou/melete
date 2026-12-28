import { callAsGuest, passwordSet, textFields, thisDevice } from "@/lib/accountRelay";

/** 找回第二步：凭验证码，或凭信里链接上的随机串，设新密码并登录这台设备。两种只交一种。 */
export async function POST(req: Request) {
  const { link, email, code, password } = await textFields(req, "link", "email", "code", "password");
  const proof = link ? { link } : { email, code };
  return passwordSet(await callAsGuest(req.headers, "/auth/recovery/complete", { ...proof, newPassword: password, ...(await thisDevice(req.headers)) }));
}
