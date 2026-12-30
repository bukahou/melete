import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

/** 浏览器带来的 cookie。 */
const jar = vi.hoisted(() => new Map<string, string>());
vi.mock("next/headers", () => ({
  cookies: async () => ({ get: (name: string) => (jar.has(name) ? { name, value: jar.get(name) } : undefined) }),
  headers: async () => new Headers(),
}));

import { GET as logout } from "../logout/route";
import { POST } from "./route";

const SITE = "https://web.example.test";
const TOKENS = { accessToken: "acc", refreshToken: "ref", expiresIn: 900, accountId: "id", display: "我" };
const FIELDS = { email: "me@example.test", password: "pw", return: "/banks" };

/** 没有脚本时：浏览器直接提交表单 */
const submit = (fields: Record<string, string> = {}, headers: Record<string, string> = {}) =>
  POST(new Request(`${SITE}/auth/password`, { method: "POST", body: new URLSearchParams({ ...FIELDS, ...fields }), headers }));
/** 页面上的脚本 */
const send = (headers: Record<string, string> = {}) =>
  POST(new Request(`${SITE}/auth/password`, { method: "POST", body: JSON.stringify(FIELDS), headers: { "content-type": "application/json", ...headers } }));

describe("用密码登录", () => {
  const api = vi.fn<typeof fetch>();
  const answer = (status: number, body?: unknown) => api.mockImplementation(async () => new Response(body === undefined ? null : JSON.stringify(body), { status }));
  const sentBody = (n = 0) => JSON.parse(String(api.mock.calls[n][1]?.body)) as Record<string, unknown>;

  beforeEach(() => {
    vi.stubEnv("MELETE_WEB_ORIGIN", SITE);
    vi.stubGlobal("fetch", api);
    vi.spyOn(console, "log").mockImplementation(() => {});
  });
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    api.mockReset();
    jar.clear();
  });

  it("登录成功：写好 cookie，设备凭据那个只有本站经 https 能写、脚本读不到、留得比登录久", async () => {
    answer(200, { ...TOKENS, device: { credential: "device-1", expiresIn: 15552000 } });
    const res = await submit();
    expect([res.status, res.headers.get("location")]).toEqual([303, `${SITE}/banks`]);
    const cookies = res.headers.getSetCookie();
    expect(cookies.map((c) => c.split("=")[0]).sort()).toEqual(["__Host-melete_device", "melete_at", "melete_renew", "melete_rt"]);
    expect(cookies.find((c) => c.startsWith("melete_renew="))).toMatch(/1970/); // 「刚续过期」的标记是之前那个登录的
    const device = cookies.find((c) => c.startsWith("__Host-"))!;
    expect(device).toContain("__Host-melete_device=device-1");
    for (const attribute of [/; HttpOnly/i, /; Secure/i, /; SameSite=lax/i, /; Path=\/(;|$)/i, /; Max-Age=15552000/i]) expect(device).toMatch(attribute);
    expect(device).not.toMatch(/domain/i);
  });

  it("脚本交的：回 JSON，令牌只在 cookie 里，⛔ 不交给页面", async () => {
    answer(200, { ...TOKENS, device: { credential: "device-1", expiresIn: 60 } });
    const res = await send();
    expect([res.status, await res.json(), res.headers.get("cache-control")]).toEqual([200, {}, "no-store"]);
    expect(res.headers.getSetCookie().map((c) => c.split(";")[0])).toEqual(expect.arrayContaining(["melete_at=acc", "melete_rt=ref"]));
  });

  it("把存着的设备凭据与访客地址带给接口；没有时不带", async () => {
    answer(200, TOKENS);
    jar.set("__Host-melete_device", "device-0");
    const res = await submit({}, { "cf-connecting-ip": "203.0.113.7", "user-agent": "UA" });
    expect(sentBody()).toEqual({ email: "me@example.test", password: "pw", deviceInfo: "UA", deviceCredential: "device-0" });
    expect(new Headers(api.mock.calls[0][1]?.headers).get("cf-connecting-ip")).toBe("203.0.113.7");
    // 接口没给新的，就不动原来的
    expect(res.headers.getSetCookie().some((c) => c.includes("device"))).toBe(false);

    jar.clear();
    await submit();
    expect(sentBody(1)).not.toHaveProperty("deviceCredential");
  });

  it("本机用 http 开发时换一个不带前缀的名字", async () => {
    vi.stubEnv("MELETE_WEB_ORIGIN", "http://localhost:3000");
    answer(200, { ...TOKENS, device: { credential: "device-1", expiresIn: 60 } });
    const device = (await submit()).headers.getSetCookie().find((c) => c.includes("device"))!;
    expect(device).toMatch(/^melete_device=device-1/);
    expect(device).not.toMatch(/secure/i);
  });

  it("登出时不删设备凭据", async () => {
    answer(204);
    jar.set("melete_rt", "ref").set("__Host-melete_device", "device-0");
    const cleared = (await logout(new Request(`${SITE}/auth/logout`))).headers.getSetCookie();
    expect(cleared.some((c) => c.startsWith("melete_rt="))).toBe(true);
    expect(cleared.some((c) => c.includes("device"))).toBe(false);
  });

  it.each([
    [401, { reason: "invalid_credentials" }, "error=invalid_credentials"],
    [403, { reason: "account_disabled" }, "error=account_disabled"],
    [429, { reason: "throttled", retryAfter: 301 }, "error=throttled&wait=301"],
    [503, {}, "error=failed"],
    [400, { reason: "<b>伪造的</b>" }, "error=failed"],
  ])("没成功（%i %o）：回登录页带原因码，⛔ 不带接口的文字与填过的东西；脚本交的拿到原因码", async (status, body, query) => {
    answer(status, { message: "接口的文字", ...body });
    const res = await submit();
    expect([res.status, res.headers.get("location")]).toEqual([303, `${SITE}/auth/login/password?return=%2Fbanks&${query}`]);
    expect(res.headers.getSetCookie()).toEqual([]);
    const scripted = await send();
    expect([scripted.status, await scripted.json()]).toEqual([status, body]);
  });

  it("接口没开是 404；没等到回答不当成失败的密码；外站的 return 丢掉", async () => {
    answer(404);
    expect([(await submit()).status, (await send()).status]).toEqual([404, 404]);
    api.mockRejectedValue(new Error("down"));
    const lost = await send();
    expect([lost.status, await lost.json()]).toEqual([504, {}]);
    answer(200, TOKENS);
    expect((await submit({ return: "https://evil.example" })).headers.get("location")).toBe(`${SITE}/`);
  });
});
