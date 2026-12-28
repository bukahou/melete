import { describe, expect, it } from "vitest";
import ja from "../messages/ja.json";
import zh from "../messages/zh.json";
import { loginErrorKey } from "./loginError";

describe("loginErrorKey", () => {
  it("api 会给的每一种原因都有自己的说法，两种语言都写了", () => {
    const keys = ["cancelled", "state", "upstream", "banned", "application"].map(loginErrorKey);
    expect(new Set(keys).size).toBe(5);
    for (const key of keys) {
      expect(zh.login[key], `zh ${key}`).toBeTruthy();
      expect(ja.login[key], `ja ${key}`).toBeTruthy();
    }
  });

  it("没见过的、手改的都按「出了点问题」", () => {
    for (const reason of ["", "something-new", "constructor", "__proto__", "<b>x</b>"]) {
      expect(loginErrorKey(reason)).toBe("oidcApplication");
    }
  });
});
