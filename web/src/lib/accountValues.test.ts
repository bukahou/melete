import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import ja from "@/messages/ja.json";
import zh from "@/messages/zh.json";
import { MESSAGES, messageWhenSignedOut } from "@/components/account/signInMessage";
import { ACCOUNT_FLOWS } from "./accountFailure";
import { readReauthMethod, readSignInMethod, setupCodeBlockKey } from "./accountValues";

/** 契约里列着的取值（与接口同一份文件）。 */
const contract = readFileSync(new URL("../../../backend/api/openapi/melete.yaml", import.meta.url), "utf8");
function listed(schema: string): string[] {
  const block = contract.split(`\n    ${schema}:\n`)[1].split(/^ {4}\w+:$/m)[0].split("      x-enum-varnames:")[0];
  return block.slice(block.indexOf("      enum:") + 11).match(/[a-z_]+/g) ?? [];
}

describe("接口给的、页面要按值判断的几样", () => {
  it("契约列着的每一个都认识", () => {
    for (const [schema, read] of [["ReauthMethod", readReauthMethod], ["SignInMethod", readSignInMethod], ["SetupCodeBlock", setupCodeBlockKey]] as const) {
      const values = listed(schema);
      expect(values.length, schema).toBeGreaterThan(1); // 对照：真的从契约里读到了
      for (const value of values) expect(read(value), `${schema} ${value}`).toBe(value);
    }
  });

  it("没见过的不当成别的哪一种", () => {
    for (const value of ["added_later", "constructor", "", undefined]) {
      expect(readReauthMethod(value)).toBeNull();
      expect(readSignInMethod(value)).toBeNull();
    }
    expect(setupCodeBlockKey("added_later")).toBe("other");
  });

  it("发不了设定码的每一种原因，中日都有话说，包括没见过的", () => {
    for (const messages of [zh, ja]) expect(Object.keys(messages.admin.user.blocked).sort()).toEqual([...listed("SetupCodeBlock"), "other"].sort());
  });
});

describe("做到一半接口说登录已经失效", () => {
  it("改密码、验证邮箱上一次没等到回答的，说可能已经做成了；别的照常说登录失效", () => {
    expect(messageWhenSignedOut("changePassword", true)).toBe("passwordMaybeChanged");
    expect(messageWhenSignedOut("changeEmail", true)).toBe("emailMaybeChanged");
    for (const flow of ACCOUNT_FLOWS) {
      expect(messageWhenSignedOut(flow, false), flow).toBe("signedOut");
      if (flow !== "changePassword" && flow !== "changeEmail") expect(messageWhenSignedOut(flow, true), flow).toBe("signedOut");
    }
  });

  it("每一句中日都有", () => {
    for (const messages of [zh, ja]) expect(Object.keys(messages.account.signInMessage).sort()).toEqual([...MESSAGES].sort());
  });
});
