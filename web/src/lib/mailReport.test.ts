import { describe, expect, it } from "vitest";
import ja from "@/messages/ja.json";
import zh from "@/messages/zh.json";
import { causeKey, letterKey } from "./mailReport";

describe("寄信报告的说法", () => {
  const said = (key: string) => [zh, ja].map((m) => key.split(".").reduce<unknown>((at, part) => (at as Record<string, unknown>)[part], m.admin.mail));

  it("每一种信、每一个原因，中日都有话说；不认识的说笼统的一句", () => {
    for (const letter of ["code:register", "code:change_password", "notice:setup_issued", "notice:added_later", "constructor"]) {
      for (const text of said(letterKey(letter))) expect(text, letter).toBeTypeOf("string");
    }
    for (const cause of ["unreachable", "insecure", "auth", "refused", "timeout", "other", "added_later", "constructor"]) {
      for (const text of said(causeKey(cause))) expect(text, cause).toBeTypeOf("string");
    }
    expect(letterKey("notice:added_later")).toBe("letters.other");
    expect(letterKey("code:register")).toBe("letters.register");
    expect(causeKey("added_later")).toBe("causes.other");
  });
});
