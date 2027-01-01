import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const jar = vi.hoisted(() => new Map<string, string>());
vi.mock("next/headers", () => ({ cookies: async () => ({ get: (name: string) => (jar.has(name) ? { name, value: jar.get(name) } : undefined) }) }));

import { renewSession } from "@/lib/session";
import { GET as leave } from "../akasha/route";
import { GET as arrive } from "./route";

const WEB = "https://web.example.test";
const TRIP = "__Host-melete_trip";
const tokenOf = (account: string, tag: string) => `h.${btoa(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + 900, sub: account, tag }))}.s`;

/** 把回答里的 Set-Cookie 收进浏览器 */
function accept(res: Response) {
  for (const line of res.headers.getSetCookie()) {
    const [pair, ...attributes] = line.split("; ");
    const [name, value] = [pair.slice(0, pair.indexOf("=")), decodeURIComponent(pair.slice(pair.indexOf("=") + 1))];
    if (attributes.some((a) => a === "Max-Age=0" || /1970/.test(a))) jar.delete(name);
    else jar.set(name, value);
  }
}

describe("第三方登录：从哪个浏览器出发，就回哪个浏览器", () => {
  let sent: { path: string; refreshToken: string }[] = [];
  let id = 0;
  /** 票换得到谁的登录；没有的换不到 */
  let tickets: Record<string, string> = {};

  /** 出发：返回回来时地址里会带的那一段 */
  async function depart(query = "") {
    const res = await leave(new Request(`${WEB}/auth/akasha${query}`));
    accept(res);
    const start = new URL(res.headers.get("location")!);
    expect(start.origin + start.pathname).toBe("https://api.example.test/api/v1/auth/oidc/start");
    const next = start.searchParams.get("next")!;
    expect(next).toMatch(/^\/auth\/callback\?attempt=[\w-]{32}$/);
    // 别的子域名塞不进来的名字，脚本读不到，登录走完差不多就过期
    expect(res.headers.getSetCookie()).toEqual([expect.stringMatching(new RegExp(`^${TRIP}=.*Max-Age=900.*Secure.*HttpOnly.*SameSite=lax$`))]);
    return next.split("?")[1];
  }
  async function comeBack(query: string) {
    const res = await arrive(new Request(`${WEB}/auth/callback?${query}`));
    accept(res);
    return res.headers.get("location")!.replace(WEB, "");
  }
  const ticketFor = (account: string) => {
    const ticket = `ticket-${++id}`;
    tickets[ticket] = account;
    return ticket;
  };
  const signedInAs = (account: string) => jar.set("melete_at", tokenOf(account, "old")).set("melete_rt", `old-${account}-${++id}`);

  beforeEach(() => {
    [sent, tickets] = [[], {}];
    vi.stubEnv("MELETE_WEB_ORIGIN", WEB);
    vi.stubEnv("MELETE_API_PUBLIC_BASE", "https://api.example.test/api/v1");
    vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
      const path = url.split("/api/v1")[1];
      const { refreshToken } = JSON.parse(String(init.body)) as { refreshToken: string };
      sent.push({ path, refreshToken });
      if (path === "/auth/logout") return new Response(null, { status: 204 });
      const account = tickets[refreshToken];
      if (!account) return new Response("{}", { status: 401 });
      delete tickets[refreshToken];
      return Response.json({ accessToken: tokenOf(account, "new"), refreshToken: `new-${refreshToken}`, expiresIn: 900, accountId: account, display: "我" });
    });
    vi.spyOn(console, "log").mockImplementation(() => {});
  });
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    jar.clear();
  });

  it("对得上：登录好，回到出发时要去的地方；这一趟只认一次", async () => {
    const back = await depart("?return=%2Fbanks%2Fx%3Ftab%3D1");
    const ticket = ticketFor("u1");
    expect(await comeBack(`${back}&ticket=${ticket}`)).toBe("/banks/x?tab=1");
    expect(jar.get("melete_rt")).toBe(`new-${ticket}`);
    expect(jar.has(TRIP)).toBe(false);
    expect(await comeBack(`${back}&ticket=${ticketFor("u2")}`)).toBe("/auth/login?oidc_error=browser");
    expect(jar.get("melete_rt")).toBe(`new-${ticket}`);
  });

  it("登录好之后，网址里那张票就没用了：换成谁的 cookie 拿它来，都由接口去判", async () => {
    const ticket = ticketFor("u1");
    await comeBack(`${await depart()}&ticket=${ticket}`);
    sent = [];
    const replayed = await renewSession(ticket, new Headers());
    expect(replayed.pair).toBeFalsy();
    expect(sent).toEqual([{ path: "/auth/refresh", refreshToken: ticket }]); // 问到了接口，重放检测才起作用
  });

  it("对不上：不登录、说清楚，票当场作废；登录着的还是原来的人", async () => {
    signedInAs("me");
    const mine = jar.get("melete_rt");
    const real = await depart();
    const others = `attempt=${"x".repeat(32)}`;
    for (const query of ["", "attempt=", others]) {
      const ticket = ticketFor("someone-else");
      expect(await comeBack(`${query}&ticket=${ticket}`)).toBe("/auth/login?oidc_error=browser");
      expect(sent).toEqual([{ path: "/auth/logout", refreshToken: ticket }]);
      sent = [];
    }
    expect(jar.get("melete_rt")).toBe(mine);
    expect(await comeBack(`${real}&ticket=${ticketFor("me")}`)).toBe("/"); // 自己正在走的那一趟不受影响
  });

  it("回去的地址只能是本站的", async () => {
    const back = await depart("?return=https%3A%2F%2Fevil.example%2F");
    expect(await comeBack(`${back}&ticket=${ticketFor("u1")}`)).toBe("/");
  });

  it("没登录成的回登录页，带着原因与要去的地方；票换不到也一样", async () => {
    expect(await comeBack(`${await depart("?return=%2Fme")}&oidc_error=cancelled`)).toBe("/auth/login?oidc_error=cancelled&return=%2Fme");
    expect(await comeBack(`${await depart()}&ticket=stale`)).toBe("/auth/login?oidc_error=upstream");
    expect(jar.has("melete_rt")).toBe(false);
  });

  describe("登录着的人再确认一次本人", () => {
    it("还是同一个账号：回到原来的地方，原来的登录退掉", async () => {
      signedInAs("boss");
      const old = jar.get("melete_rt")!;
      const back = await depart("?confirm=1&return=%2Fadmin%2Fusers%2Fnew");
      const ticket = ticketFor("boss");
      expect(await comeBack(`${back}&ticket=${ticket}`)).toBe("/admin/users/new");
      expect(jar.get("melete_rt")).toBe(`new-${ticket}`);
      expect(sent).toEqual([{ path: "/auth/refresh", refreshToken: ticket }, { path: "/auth/logout", refreshToken: old }]);
    });

    it("选了另一个账号：换成那个人登录，⛔ 不回到原来那件事", async () => {
      signedInAs("boss");
      const back = await depart("?confirm=1&return=%2Fadmin%2Fusers%2Fnew");
      expect(await comeBack(`${back}&ticket=${ticketFor("other")}`)).toBe("/");
      expect(jar.get("melete_rt")).toMatch(/^new-/);
    });

    it("没确认成：登录还在，回到原来的地方说清楚", async () => {
      signedInAs("boss");
      const old = jar.get("melete_rt");
      const back = await depart("?confirm=1&return=%2Fadmin%2Fusers%2Fu1");
      expect(await comeBack(`${back}&oidc_error=cancelled`)).toBe("/admin/users/u1?confirm=cancelled");
      expect(jar.get("melete_rt")).toBe(old);
    });
  });
});
