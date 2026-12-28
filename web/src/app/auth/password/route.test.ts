import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

/** 浏览器带来的 cookie。 */
const jar = vi.hoisted(() => new Map<string, string>());
vi.mock("next/headers", () => ({
  cookies: async () => ({ get: (name: string) => (jar.has(name) ? { name, value: jar.get(name) } : undefined) }),
}));

import { GET as logout } from "../logout/route";
import { POST } from "./route";

const SITE = "https://web.example.test";
const TOKENS = { accessToken: "acc", refreshToken: "ref", expiresIn: 900, accountId: "id", display: "我" };

function submit(fields: Record<string, string> = {}, headers: Record<string, string> = {}) {
  const body = new URLSearchParams({ username: "me", password: "pw", return: "/banks", ...fields });
  return POST(new Request(`${SITE}/auth/password`, { method: "POST", body, headers }));
}

describe("密码登录", () => {
  const api = vi.fn<typeof fetch>();
  const answer = (status: number, body?: unknown) => api.mockImplementation(async () => new Response(body === undefined ? null : JSON.stringify(body), { status }));

  beforeEach(() => {
    vi.stubEnv("MELETE_WEB_ORIGIN", SITE);
    vi.stubEnv("MELETE_WEB_PASSWORD_LOGIN", "on");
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

  it("登录成功：写三个 cookie，设备凭据那个只有本站经 https 能写、脚本读不到、留得比登录久", async () => {
    answer(200, { ...TOKENS, device: { credential: "device-1", expiresIn: 15552000 } });
    const res = await submit();
    expect([res.status, res.headers.get("location")]).toEqual([303, `${SITE}/banks`]);
    const cookies = res.headers.getSetCookie();
    expect(cookies.map((c) => c.split("=")[0]).sort()).toEqual(["__Host-melete_device", "melete_at", "melete_rt"]);
    const device = cookies.find((c) => c.startsWith("__Host-"))!;
    expect(device).toContain("__Host-melete_device=device-1");
    for (const attribute of [/; HttpOnly/i, /; Secure/i, /; SameSite=lax/i, /; Path=\/(;|$)/i, /; Max-Age=15552000/i]) expect(device).toMatch(attribute);
    expect(device).not.toMatch(/domain/i);
  });

  it("把存着的设备凭据与访客地址带给接口；没有时不带", async () => {
    answer(200, TOKENS);
    jar.set("__Host-melete_device", "device-0");
    const res = await submit({}, { "cf-connecting-ip": "203.0.113.7", "user-agent": "UA" });
    const [, init] = api.mock.calls[0];
    expect(JSON.parse(String(init?.body))).toEqual({ username: "me", password: "pw", deviceInfo: "UA", deviceCredential: "device-0" });
    expect(new Headers(init?.headers).get("cf-connecting-ip")).toBe("203.0.113.7");
    // 接口没给新的，就不动原来的
    expect(res.headers.getSetCookie().some((c) => c.includes("device"))).toBe(false);

    jar.clear();
    await submit();
    expect(JSON.parse(String(api.mock.calls[1][1]?.body))).not.toHaveProperty("deviceCredential");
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
    [401, { reason: "invalid_credentials" }, "error=credentials"],
    [403, { reason: "account_disabled" }, "error=disabled"],
    [429, { reason: "throttled", retryAfter: 301 }, "error=rate&wait=6"],
    [429, { reason: "throttled" }, "error=rate"],
  ])("没成功（%i %o）：回登录页说明原因，⛔ 不带接口的文字", async (status, body, query) => {
    answer(status, { message: "接口的文字", ...body });
    const res = await submit();
    expect([res.status, res.headers.get("location")]).toEqual([303, `${SITE}/auth/login/password?return=%2Fbanks&${query}`]);
    expect(res.headers.getSetCookie()).toEqual([]);
  });

  it("接口没开、本层没开都是 404；接口出错是 502；外站的 return 丢掉", async () => {
    answer(404);
    expect((await submit()).status).toBe(404);
    vi.spyOn(console, "error").mockImplementation(() => {});
    answer(503, {});
    expect((await submit()).status).toBe(502);
    answer(200, TOKENS);
    expect((await submit({ return: "https://evil.example" })).headers.get("location")).toBe(`${SITE}/`);
    vi.stubEnv("MELETE_WEB_PASSWORD_LOGIN", "");
    expect((await submit()).status).toBe(404);
  });
});
