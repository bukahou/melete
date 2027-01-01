import type { components } from "./api.gen";

/**
 * 寄信报告里的「哪种信」「为什么没寄出去」→ messages 里 admin.mail 下的键。
 * 契约加了新的，这里不写就编译不过；接口先加了、网页还不认识的，说笼统的一句。
 */
const LETTERS: Record<components["schemas"]["MailLetter"], string> = {
  "code:register": "register",
  "code:recover_password": "recovery",
  "code:change_password": "passwordCode",
  "code:change_email": "emailCode",
  "code:setup_password": "setupCode",
  "notice:existing_account": "existingAccount",
  "notice:password_changed": "passwordChanged",
  "notice:recovery_completed": "recovered",
  "notice:password_set": "passwordSet",
  "notice:setup_issued": "resetStarted",
  "notice:email_changed": "emailChanged",
};
const CAUSES: Record<components["schemas"]["MailFailureCause"], true> = {
  unreachable: true, insecure: true, auth: true, refused: true, timeout: true, other: true,
};

export const letterKey = (letter: string): string => `letters.${Object.hasOwn(LETTERS, letter) ? LETTERS[letter as keyof typeof LETTERS] : "other"}`;
export const causeKey = (cause: string): string => `causes.${Object.hasOwn(CAUSES, cause) ? cause : "other"}`;
