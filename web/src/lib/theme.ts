/**
 * 外观（深浅色）：跟随系统、浅色、深色。没选过的人跟随系统。
 *
 * 存 cookie，服务端渲染时直接写进 <html data-theme>，第一屏就是对的。
 * ⛔ 不在客户端读 localStorage：那样会先闪一下另一种颜色。
 */
export const THEME_COOKIE = "melete_theme";
export const THEMES = ["system", "light", "dark"] as const;
export type Theme = (typeof THEMES)[number];
export const DEFAULT_THEME: Theme = "system";
const YEAR_SECONDS = 60 * 60 * 24 * 365;

export function isTheme(v: unknown): v is Theme {
  return typeof v === "string" && (THEMES as readonly string[]).includes(v);
}

/** cookie 里存的选择；没有或认不出时用缺省。 */
export const themeFromCookie = (raw: string | undefined): Theme => (isTheme(raw) ? raw : DEFAULT_THEME);

/** 存这个选择用的 cookie 属性：设置页（服务端）与外框的开关（浏览器里）存的是同一份。 */
export const themeCookieOptions = (secure: boolean) => ({ path: "/", maxAge: YEAR_SECONDS, sameSite: "lax", secure }) as const;

/** 同一份 cookie 写成 document.cookie 收的样子。 */
export function themeCookieString(theme: Theme, secure: boolean): string {
  const o = themeCookieOptions(secure);
  return `${THEME_COOKIE}=${theme}; Path=${o.path}; Max-Age=${o.maxAge}; SameSite=${o.sameSite}${o.secure ? "; Secure" : ""}`;
}

const DARK_QUERY = "(prefers-color-scheme: dark)";

/** 眼下画面是不是深色。画布自己上色，要知道结果而不是选择。 */
export function isDarkNow(): boolean {
  const chosen = document.documentElement.dataset.theme;
  return chosen === "dark" || (chosen !== "light" && matchMedia(DARK_QUERY).matches);
}

/** 深浅可能变了（点了开关、系统切了）就通知；返回值用来停掉。 */
export function watchDark(onChange: () => void): () => void {
  const system = matchMedia(DARK_QUERY);
  const chosen = new MutationObserver(onChange);
  system.addEventListener("change", onChange);
  chosen.observe(document.documentElement, { attributeFilter: ["data-theme"] });
  return () => {
    system.removeEventListener("change", onChange);
    chosen.disconnect();
  };
}
