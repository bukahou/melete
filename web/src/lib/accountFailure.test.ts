import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import ja from "@/messages/ja.json";
import zh from "@/messages/zh.json";
import { ACCOUNT_FLOWS, PASSWORD_MISMATCH, explainFailure, failureFromQuery, isKnownReason, passwordsDiffer, readEmailCode, waitValues, type Explanation } from "./accountFailure";

/** 契约里列着的取值（与接口同一份文件）。 */
const contract = readFileSync(new URL("../../../backend/api/openapi/melete.yaml", import.meta.url), "utf8");
function listed(schema: string): string[] {
  const block = contract.split(`\n    ${schema}:\n`)[1].split(/^ {4}\w+:$/m)[0];
  return block.slice(block.indexOf("      enum:") + 11).match(/[a-z_]+/g) ?? [];
}
const REASONS = listed("AuthFailureReason");
const PROBLEMS = listed("PasswordProblemKind");

const textOf = (messages: object, key: string) => key.split(".").reduce<unknown>((at, part) => (at as Record<string, unknown> | undefined)?.[part], messages);
function expectSaid({ lines, detail }: Explanation, label: string) {
  expect(lines.length, label).toBeGreaterThan(0);
  for (const { key } of [...lines, ...(detail ? [detail] : [])]) {
    for (const [locale, messages] of Object.entries({ zh, ja })) expect(textOf(messages.account, key), `${label}：${locale} 没有 ${key}`).toBeTypeOf("string");
  }
}

describe("没做成时说什么", () => {
  it("契约里的每个原因码，在每一步里都有话说，中日都有；除了服务出错的几种，⛔ 不是通用的那句", () => {
    expect(REASONS.length).toBeGreaterThan(20); // 对照：真的从契约里读到了
    const vague = new Set(["invalid_request", "flow_expired", "second_factor_required", "challenge_failed", "user_not_found", "username_taken", "invalid_username"]);
    for (const reason of REASONS) {
      expect(isKnownReason(reason), reason).toBe(true);
      for (const flow of ACCOUNT_FLOWS) {
        const said = explainFailure({ reason, retryAfter: 90 }, flow);
        expectSaid(said, `${flow} ${reason}`);
        if (!vague.has(reason) && reason !== "password_rejected") expect(said.lines[0].key, `${flow} ${reason}`).not.toBe("failures.generic");
      }
    }
  });

  it("新密码的每一种问题都逐条说；带位数的要说得出几位", () => {
    expect(PROBLEMS.length).toBeGreaterThan(5);
    const said = explainFailure({ reason: "password_rejected", problems: PROBLEMS.map((problem) => ({ problem, limit: 8 })) }, "register");
    expectSaid(said, "口令问题");
    expect(said.field).toBe("password");
    expect(said.lines.map((l) => l.key)).toEqual(PROBLEMS.map((p) => `problems.${p}`));
    expect(said.lines.find((l) => l.key === "problems.too_short")?.values).toEqual({ limit: 8 });
    // 没给位数、接口以后新加的：说通用的一句，⛔ 不说出「至少 位」
    for (const problems of [[{ problem: "too_short" }], [{ problem: "added_later" }], [{ problem: "constructor" }], []]) {
      expect(explainFailure({ reason: "password_rejected", problems }, "register").lines).toEqual([{ key: "problems.unknown" }]);
    }
  });

  it("不认识的原因、没有原因、没等到回答各说各的", () => {
    for (const reason of ["added_later", "constructor", undefined]) expect(explainFailure({ reason }, "signIn").lines).toEqual([{ key: "failures.generic" }]);
    expect(explainFailure({ unanswered: true }, "signIn").lines).toEqual([{ key: "failures.unanswered" }]);
  });

  it("同一个原因在不同的步骤里说在不同的地方", () => {
    expect(explainFailure({ reason: "invalid_code" }, "register")).toMatchObject({ field: "code", lines: [{ key: "failures.code" }] });
    expect(explainFailure({ reason: "invalid_code" }, "setup")).toMatchObject({ field: undefined, lines: [{ key: "failures.setupCode" }], detail: { key: "failures.setupCodeDetail" } });
    // 登录时不说是哪一格错：说了就能试出谁有账号；确认本人时只有密码这一格
    expect(explainFailure({ reason: "invalid_credentials" }, "signIn").field).toBeUndefined();
    expect(explainFailure({ reason: "invalid_credentials" }, "reauth").field).toBe("password");
    for (const flow of ["registerCode", "register", "rename", "createAccount"] as const) {
      expect(explainFailure({ reason: "invalid_request" }, flow), flow).toMatchObject({ field: "name", lines: [{ key: "failures.name" }] });
    }
  });

  it("上一次没等到回答、再交一次失败：说可能已经做成了", () => {
    for (const [flow, reason, key] of [
      ["createAccount", "email_taken", "failures.maybeCreated"], ["register", "invalid_code", "failures.maybeRegistered"],
      ["recovery", "invalid_code", "failures.maybeSet"], ["recoveryLink", "invalid_code", "failures.maybeSet"], ["setup", "invalid_code", "failures.maybeSet"],
      ["changeEmail", "invalid_code", "failures.maybeEmailChanged"],
    ] as const) {
      const said = explainFailure({ reason }, flow, true);
      expect(said.lines, `${flow} ${reason}`).toEqual([{ key }]);
      expectSaid(said, flow);
      expect(explainFailure({ reason }, flow, false).lines, `对照：${flow} 第一次就失败`).not.toEqual([{ key }]);
    }
    // 别的原因照常说：没做成就是没做成
    expect(explainFailure({ reason: "password_rejected", problems: [{ problem: "common" }] }, "register", true).lines).toEqual([{ key: "problems.common" }]);
  });

  it("还要等多久：往上取整，不到一分钟说秒", () => {
    expect([undefined, 0, 1, 59, 60, 61, 300, 3541, 3600, 7201].map(waitValues)).toEqual([
      { n: 0, unit: "unknown" }, { n: 0, unit: "unknown" }, { n: 1, unit: "seconds" }, { n: 59, unit: "seconds" }, { n: 1, unit: "minutes" },
      { n: 2, unit: "minutes" }, { n: 5, unit: "minutes" }, { n: 1, unit: "hours" }, { n: 1, unit: "hours" }, { n: 3, unit: "hours" },
    ]);
    expect(explainFailure({ reason: "throttled", retryAfter: 300 }, "signIn")).toMatchObject({ lines: [{ values: { n: 5, unit: "minutes" } }], detail: { key: "failures.throttledDetail" } });
  });

  it("网址里带来的原因只用来查表，⛔ 不回显；秒数不像样的不要", () => {
    expect(failureFromQuery(undefined, "5")).toBeNull();
    const forged = failureFromQuery("<b>联系我们</b>", "99999999");
    expect(forged && explainFailure(forged, "signIn")).toEqual({ lines: [{ key: "failures.generic" }] });
    expect(failureFromQuery("throttled", "300")).toEqual({ reason: "throttled", retryAfter: 300 });
    expect(failureFromQuery("throttled", "-5")?.retryAfter).toBeUndefined();
  });

  it("新密码两次输的不一样：差一个空格、差大小写都算；第二格还没填的不算；说在第二格下面", () => {
    expect([["abc", "abc"], ["abc", ""], ["", ""]].map(([a, b]) => passwordsDiffer(a, b))).toEqual([false, false, false]);
    expect([["abc", "abd"], ["abc", "abc "], ["abc", "ABC"], ["", "abc"]].map(([a, b]) => passwordsDiffer(a, b))).toEqual([true, true, true, true]);
    expect(PASSWORD_MISMATCH.field).toBe("passwordAgain");
    expectSaid(PASSWORD_MISMATCH, "两次不一样");
  });

  it("验证码只留数字：空格、连字符、全角都认", () => {
    expect(["482 913", " 482-913 ", "４８２９１３", "abc"].map(readEmailCode)).toEqual(["482913", "482913", "482913", ""]);
  });
});
