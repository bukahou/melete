import { describe, expect, it } from "vitest";
import { THEMES, THEME_COOKIE, themeCookieString, themeFromCookie } from "./theme";

describe("外观", () => {
  it("没选过的人跟随系统；认不出的值也当没选过", () => {
    expect(themeFromCookie(undefined)).toBe("system");
    expect(themeFromCookie("")).toBe("system");
    expect(themeFromCookie("sepia")).toBe("system");
  });

  it("选过的人还是原来选的那个", () => {
    for (const chosen of THEMES) expect(themeFromCookie(chosen)).toBe(chosen);
  });

  it("浏览器里存的那份带全属性：整个站都看得到、关了浏览器还在；网站走 https 时只走 https", () => {
    expect(themeCookieString("dark", true)).toBe(`${THEME_COOKIE}=dark; Path=/; Max-Age=31536000; SameSite=lax; Secure`);
    expect(themeCookieString("light", false)).not.toContain("Secure");
  });
});
