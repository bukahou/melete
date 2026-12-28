import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("next/server", () => ({ connection: async () => {} }));
vi.mock("next/headers", () => ({ cookies: async () => new Map(), headers: async () => new Headers() }));

const OPTIONS = { registrationOpen: true, mailAvailable: false };

describe("用户名 + 密码的账号开没开", () => {
  const api = vi.fn<typeof fetch>();
  /** 每个用例一份新的模块：它记着上一次问到的 */
  const load = async () => { vi.resetModules(); return (await import("./accountOptions")).getAccountAvailability; };
  beforeEach(() => { vi.stubGlobal("fetch", api); vi.spyOn(console, "log").mockImplementation(() => {}); });
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); api.mockReset(); });

  it("接口说了算：给规则 = 开着，404 = 没开；每次都问", async () => {
    const ask = await load();
    api.mockResolvedValueOnce(Response.json(OPTIONS));
    expect(await ask()).toEqual({ state: "on", options: OPTIONS });
    api.mockResolvedValueOnce(new Response(null, { status: 404 }));
    expect(await ask()).toEqual({ state: "off" });
    expect(api).toHaveBeenCalledTimes(2);
  });

  it("从没问到过是 unknown；问到过的，抖一下时用上一次的", async () => {
    const ask = await load();
    api.mockRejectedValue(new Error("down"));
    expect(await ask()).toEqual({ state: "unknown" });
    api.mockResolvedValue(new Response(null, { status: 401 })); // 旧版接口不认识这个地址
    expect(await ask()).toEqual({ state: "unknown" });
    api.mockResolvedValueOnce(Response.json(OPTIONS));
    await ask();
    api.mockRejectedValue(new Error("down"));
    expect(await ask()).toEqual({ state: "on", options: OPTIONS });
  });
});
