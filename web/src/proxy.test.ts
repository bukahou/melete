import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { config, proxy } from "./proxy";

const SITE = "https://web.example.test";
/** 一张 exp 在 inS 秒之后的访问令牌（proxy 只读 exp，不验签） */
const accessFor = (inS: number, tag = "a") => `h.${btoa(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + inS, tag }))}.s`;
let id = 0;

describe("proxy", () => {
  const api = vi.fn<typeof fetch>();
  const renews = () => api.mock.calls.map(([, init]) => (JSON.parse(String(init?.body)) as { refreshToken: string }).refreshToken);
  const answer = (status: number, body: unknown = {}) => api.mockImplementation(async () => new Response(JSON.stringify(body), { status }));
  const visit = (path: string, { access, refresh, method = "GET", accept = "text/html", headers = {} }: {
    access?: string; refresh?: string; method?: string; accept?: string; headers?: Record<string, string>;
  } = {}) => {
    const cookie = [access && `melete_at=${access}`, refresh && `melete_rt=${refresh}`].filter(Boolean).join("; ");
    return proxy(new NextRequest(SITE + path, { method, headers: { accept, ...(cookie ? { cookie } : {}), ...headers } }));
  };
  const to = (res: Response) => res.headers.get("location")?.replace(SITE, "");
  const written = (res: Response) => Object.fromEntries(res.headers.getSetCookie().map((c) => [c.split("=")[0], /max-age=0|expires=thu, 01 jan 1970/i.test(c) ? "清掉" : c.split(";")[0].split("=")[1]]));
  const passed = (res: Response) => res.headers.get("x-middleware-next") === "1";

  beforeEach(() => {
    vi.stubEnv("MELETE_WEB_ORIGIN", SITE);
    vi.stubGlobal("fetch", api);
    vi.spyOn(console, "log").mockImplementation(() => {});
    id++;
  });
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    api.mockReset();
  });

  describe("挡跨站提交", () => {
    const WRITES = ["/auth/password", "/auth/register/code", "/auth/recovery/complete", "/auth/setup/complete", "/auth/account/email", "/me/sessions", "/admin/tier",
      "/settings/bank", "/settings/language", "/settings/theme-form", "/api/attempts", "/some/route/added/later"];

    it.each(WRITES)("%s：别的网站提交的一律 403，登录着也一样；本站的照常", async (path) => {
      const access = accessFor(600);
      const refused = await visit(path, { method: "POST", access, headers: { "sec-fetch-site": "cross-site", origin: "https://evil.example" } });
      expect([refused.status, refused.headers.get("location")]).toEqual([403, null]);
      expect(passed(await visit(path, { method: "POST", access, headers: { "sec-fetch-site": "same-origin", origin: SITE } }))).toBe(true);
    });

    it("要经过这里才挡得住：除了静态资源与图标，所有地址都在 matcher 里", () => {
      const matches = (path: string) => config.matcher.some((m) => new RegExp(`^${m}$`).test(path));
      for (const path of [...WRITES, "/", "/auth/login", "/auth/logout", "/banks/aws/practice/pick/list"]) expect([path, matches(path)]).toEqual([path, true]);
      for (const path of ["/_next/static/chunks/a.js", "/icon.png", "/apple-icon.png"]) expect([path, matches(path)]).toEqual([path, false]);
    });

    it("别的网站的链接打得开", async () => {
      expect(passed(await visit("/auth/recovery", { headers: { "sec-fetch-site": "cross-site" } }))).toBe(true);
    });
  });

  describe("登录墙", () => {
    it("没登录去登录页，带着回来的地址；登录这一族页面与换语言不设墙", async () => {
      expect(to(await visit("/me?change=password"))).toBe("/auth/login?return=%2Fme%3Fchange%3Dpassword");
      for (const path of ["/auth/recovery", "/auth/setup", "/auth/callback", "/settings/language"]) expect([path, passed(await visit(path))]).toEqual([path, true]);
      expect(to(await visit("/settings/languages"))).toMatch(/^\/auth\/login/); // 只放行写明的那两条
    });

    it("快过期：续期、写新 cookie、回到同一个地址；预取不续期", async () => {
      answer(200, { accessToken: "new-a", refreshToken: `new-r${id}`, expiresIn: 900 });
      const res = await visit("/me", { access: accessFor(30), refresh: `r${id}` });
      expect([to(res), written(res)]).toEqual(["/me", { melete_at: "new-a", melete_rt: `new-r${id}` }]);
      expect(renews()).toEqual([`r${id}`]);
      expect(to(await visit("/me", { refresh: `x${id}`, accept: "text/x-component" }))).toBe("/me");
      expect(api).toHaveBeenCalledOnce();
    });

    it("几个标签页同时续期，只换一次", async () => {
      answer(200, { accessToken: "new-a", refreshToken: `new-r${id}`, expiresIn: 900 });
      const all = await Promise.all(["/", "/me", "/history"].map((path) => visit(path, { refresh: `r${id}` })));
      expect(renews()).toEqual([`r${id}`]);
      for (const res of all) expect(written(res).melete_rt).toBe(`new-r${id}`);
    });

    it("续不上：去登录页，⛔ 不在这里清 cookie —— 另一个标签页可能刚换上了新的", async () => {
      answer(401);
      const res = await visit("/me", { refresh: `r${id}` });
      expect([to(res), written(res)]).toEqual(["/auth/login?return=%2Fme", {}]);
    });
  });

  describe("只给没登录的人看的页面", () => {
    const PAGES = ["/auth/login", "/auth/login/password", "/auth/register"];

    it.each(PAGES)("%s：登录着的直接送走，回到要去的地方；外站的地址丢掉", async (path) => {
      expect(to(await visit(`${path}?return=%2Fme`, { access: accessFor(600) }))).toBe("/me");
      expect(to(await visit(`${path}?return=%2F%2Fevil.example`, { access: accessFor(600) }))).toBe("/");
      expect(passed(await visit(path))).toBe(true);
    });

    it("访问令牌过期、还续得上的也算登录着；另一个标签页刚换好的，在这里认出来", async () => {
      answer(200, { accessToken: "new-a", refreshToken: `new-r${id}`, expiresIn: 900 });
      const res = await visit("/auth/login?return=%2Fme", { refresh: `r${id}` });
      expect([to(res), written(res)]).toEqual(["/me", { melete_at: "new-a", melete_rt: `new-r${id}` }]);
    });

    it("登录真的失效了：显示页面，这时才清掉 cookie", async () => {
      answer(401);
      const res = await visit("/auth/login?return=%2Fme", { refresh: `r${id}` });
      expect([passed(res), written(res)]).toEqual([true, { melete_at: "清掉", melete_rt: "清掉", melete_renew: "清掉" }]);
    });

    it("没问成（断线、接口出错）的不清：接口好了还能接着用", async () => {
      api.mockRejectedValue(new Error("down"));
      const down = await visit("/auth/login", { refresh: `r${id}` });
      answer(503);
      const broken = await visit("/auth/login", { refresh: `r${id}` });
      for (const res of [down, broken]) expect([passed(res), written(res)]).toEqual([true, {}]);
    });

    it("找回、设定密码两页登录着也打得开", async () => {
      for (const path of ["/auth/recovery", "/auth/setup"]) expect(passed(await visit(path, { access: accessFor(600), refresh: `r${id}` }))).toBe(true);
      expect(api).not.toHaveBeenCalled();
    });
  });
});
