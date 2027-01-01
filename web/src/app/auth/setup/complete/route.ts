import { callAsGuest, passwordSet, textFields, thisDevice } from "@/lib/accountRelay";

/** 凭管理员给的设定码设密码，并登录这台设备。 */
export async function POST(req: Request) {
  const { email, code, password } = await textFields(req, "email", "code", "password");
  return passwordSet(await callAsGuest(req.headers, "/auth/setup-password", {
    identifier: email, code, newPassword: password, ...(await thisDevice(req.headers)),
  }));
}
