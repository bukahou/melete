import { callAsMember, memberAnswer, textFields } from "@/lib/accountRelay";

/** 改名字。 */
export async function POST(req: Request) {
  return memberAnswer(await callAsMember(req.headers, "/auth/account", await textFields(req, "name"), "PATCH"));
}
