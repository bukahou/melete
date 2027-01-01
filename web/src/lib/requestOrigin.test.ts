import { describe, expect, it } from "vitest";
import { isForeignVisit, isForeignWrite } from "./requestOrigin";

const SITE = "https://web.example.test";
const foreign = (method: string, headers: Record<string, string>) => isForeignWrite(method, new Headers(headers), SITE);

describe("挡跨站提交", () => {
  it.each([
    ["本站页面", { "sec-fetch-site": "same-origin" }, false],
    ["人自己发起的（地址栏、刷新）", { "sec-fetch-site": "none" }, false],
    ["别的网站", { "sec-fetch-site": "cross-site" }, true],
    ["同一个上级域名下的别的应用", { "sec-fetch-site": "same-site" }, true],
    ["有 Sec-Fetch-Site 时以它为准，⛔ 不被 Origin 说服", { "sec-fetch-site": "cross-site", origin: SITE }, true],
    ["没有 Sec-Fetch-Site：Origin 是本站", { origin: SITE }, false],
    ["没有 Sec-Fetch-Site：Origin 是别的网站", { origin: "https://evil.example" }, true],
    ["以本站开头的别的域名", { origin: `${SITE}.evil.example` }, true],
    ["同域名但不是 https", { origin: "http://web.example.test" }, true],
    ["说不出来源的（沙盒里的页面）", { origin: "null" }, true],
    ["两个头都没有：不是浏览器", {}, false],
  ])("%s", (_, headers, want) => {
    for (const method of ["POST", "PUT", "PATCH", "DELETE", "post"]) expect([method, foreign(method, headers as Record<string, string>)]).toEqual([method, want]);
  });

  it("只看不改的方法一律放行：别的网站链接过来要打得开", () => {
    for (const method of ["GET", "HEAD", "OPTIONS"]) expect(foreign(method, { "sec-fetch-site": "cross-site", origin: "https://evil.example" })).toBe(false);
  });
});

describe("是不是别的网站领来的", () => {
  it.each([
    ["本站的链接", { "sec-fetch-site": "same-origin" }, false],
    ["地址栏手输、书签", { "sec-fetch-site": "none" }, false],
    ["别的网站的链接", { "sec-fetch-site": "cross-site" }, true],
    ["同一个上级域名下的别的应用", { "sec-fetch-site": "same-site" }, true],
    ["有 Sec-Fetch-Site 时以它为准", { "sec-fetch-site": "cross-site", referer: `${SITE}/me` }, true],
    ["旧浏览器：从本站来", { referer: `${SITE}/me` }, false],
    ["旧浏览器：从别的网站来", { referer: "https://evil.example/" }, true],
    ["以本站开头的别的域名", { referer: `${SITE}.evil.example/` }, true],
    ["来处不成样子", { referer: "about:client" }, true],
    ["旧浏览器：没有来处，当作手输的", {}, false],
  ])("%s", (_, headers, want) => {
    expect(isForeignVisit(new Headers(headers as Record<string, string>), SITE)).toBe(want);
  });
});
