import { describe, expect, it } from "vitest";
import ja from "@/messages/ja.json";
import zh from "@/messages/zh.json";
import { passwordLoginMessage, waitMinutes } from "./passwordLoginError";

describe("密码登录没成功时显示哪一句", () => {
  it("按原因查表；没见过的、手改的都按「用户名或密码错误」", () => {
    expect(passwordLoginMessage("credentials")).toEqual({ key: "badCredentials" });
    expect(passwordLoginMessage("disabled")).toEqual({ key: "oidcBanned" });
    for (const odd of ["constructor", "__proto__", "toString", "<b>", "x"]) {
      expect(passwordLoginMessage(odd)).toEqual({ key: "badCredentials" });
    }
  });

  it("被限时说得出还要等几分钟；网址里的数字不像话就只说过几分钟", () => {
    expect(passwordLoginMessage("rate", "5")).toEqual({ key: "rateLimitedFor", minutes: 5 });
    for (const odd of [undefined, "", "0", "-5", "999", "5分", "1e1", "1.5", "0x10", " 5", "<b>"]) {
      expect(passwordLoginMessage("rate", odd)).toEqual({ key: "rateLimited" });
    }
    expect(passwordLoginMessage("credentials", "5")).toEqual({ key: "badCredentials" });
  });

  it("秒换成分钟，进一", () => {
    expect([1, 60, 61, 3300].map(waitMinutes)).toEqual([1, 1, 2, 55]);
    expect([0, -1, "60", null, undefined].map(waitMinutes)).toEqual([null, null, null, null, null]);
  });

  it("两种语言都写了这几句", () => {
    for (const messages of [zh, ja]) {
      for (const key of ["badCredentials", "rateLimited", "rateLimitedFor", "oidcBanned"] as const) {
        expect(messages.login[key]).toBeTruthy();
      }
      expect(messages.login.rateLimitedFor).toContain("{minutes}");
    }
  });
});
