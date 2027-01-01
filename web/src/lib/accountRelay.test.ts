import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const jar = vi.hoisted(() => new Map<string, string>());
vi.mock("next/headers", () => ({
  cookies: async () => ({ get: (name: string) => (jar.has(name) ? { name, value: jar.get(name) } : undefined) }),
  headers: async () => new Headers(),
}));

import { POST as createAccount } from "@/app/auth/admin/accounts/route";
import { POST as issueCode } from "@/app/auth/admin/setup-code/route";
import { POST as unlockUser } from "@/app/auth/admin/unlock/route";
import { POST as unlockAddress } from "@/app/auth/admin/unlock-address/route";
import { POST as changeEmail } from "@/app/auth/account/email/route";
import { POST as mailEmailCode } from "@/app/auth/account/email/code/route";
import { POST as rename } from "@/app/auth/account/name/route";
import { POST as changePassword } from "@/app/auth/account/password/route";
import { POST as reauth } from "@/app/auth/account/reauth/route";
import { POST as recover } from "@/app/auth/recovery/complete/route";
import { POST as mailRecovery } from "@/app/auth/recovery/code/route";
import { POST as register } from "@/app/auth/register/complete/route";
import { POST as setUp } from "@/app/auth/setup/complete/route";
import { renewSession } from "./session";

const accessFor = (inS: number, tag: string) => `h.${btoa(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + inS, tag }))}.s`;
const pairOf = (n: string) => ({ accessToken: accessFor(900, n), refreshToken: `refresh-${n}`, expiresIn: 900, accountId: "id", display: "我", device: { credential: `device-${n}`, expiresIn: 60 } });

type Sent = { path: string; method: string; body: Record<string, unknown>; headers: Headers };
let id = 0;

describe("账号的操作：浏览器 → 网页 → 接口", () => {
  let sent: Sent[] = [];
  /** 接口怎么回；没写的地址是 500 */
  let replies: Record<string, (request: Sent) => [number, unknown?] | Promise<[number, unknown?]>> = {};
  const ask = (route: (req: Request) => Promise<Response>, body: Record<string, unknown> = {}, headers: Record<string, string> = {}) =>
    route(new Request("https://web.example.test/x", { method: "POST", body: JSON.stringify(body), headers: { "content-type": "application/json", ...headers } }));
  const written = (res: Response) => Object.fromEntries(res.headers.getSetCookie().map((c) => [c.split("=")[0], /1970/.test(c) ? "清掉" : c.slice(c.indexOf("=") + 1).split(";")[0]]));
  const signIn = (accessInS = 600) => {
    jar.set("melete_at", accessFor(accessInS, `old-${++id}`)).set("melete_rt", `refresh-old-${id}`).set("__Host-melete_device", "device-0");
  };

  beforeEach(() => {
    [sent, replies] = [[], {}];
    vi.stubEnv("MELETE_WEB_ORIGIN", "https://web.example.test");
    vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
      const request = { path: url.split("/api/v1")[1], method: init.method ?? "GET", body: JSON.parse(String(init.body)), headers: new Headers(init.headers) };
      sent.push(request);
      const [status, body] = await (replies[request.path]?.(request) ?? [500]);
      return new Response(body === undefined ? null : JSON.stringify(body), { status });
    });
    vi.spyOn(console, "log").mockImplementation(() => {});
  });
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    jar.clear();
  });

  describe("管理员的", () => {
    it("建号：勾了才说确认过；设定码交给页面，不许缓存、不进日志", async () => {
      signIn();
      replies = { "/admin/users": () => [201, { user: { id: "u1" }, setupCode: { code: "SECRET-CODE" } }] };
      const res = await ask(createAccount, { name: "葵", email: "aoi@example.test", handOver: "return", tier: "admin" });
      expect(res.status).toBe(200);
      expect(res.headers.get("cache-control")).toBe("no-store");
      expect(await res.json()).toEqual({ user: { id: "u1" }, setupCode: { code: "SECRET-CODE" } });
      expect(sent[0].body).toEqual({ name: "葵", email: "aoi@example.test", emailVerified: true, sendByEmail: false });
      expect(sent[0].headers.get("authorization")).toMatch(/^Bearer /);
      expect(JSON.stringify(vi.mocked(console.log).mock.calls)).not.toContain("SECRET-CODE");
      // 没说怎么交、说得不成样子的都寄过去：⛔ 不能替管理员确认这是本人的邮箱
      for (const handOver of ["send", "", "RETURN"]) {
        await ask(createAccount, { name: "葵", email: "aoi@example.test", handOver });
        expect(sent.at(-1)!.body, handOver).toEqual({ name: "葵", email: "aoi@example.test", emailVerified: false, sendByEmail: true });
      }
    });

    it("要先确认本人的，把怎么确认带给页面", async () => {
      signIn();
      replies = { "/admin/users": () => [403, { message: "x", reason: "reauth_required", reauthMethod: "third_party" }] };
      const res = await ask(createAccount, { name: "葵", email: "aoi@example.test" });
      expect([res.status, await res.json()]).toEqual([403, { reason: "reauth_required", reauthMethod: "third_party" }]);
    });

    it("发设定码、解锁各到各的地址；编号当成一段，拐不到别处", async () => {
      signIn();
      replies = {
        "/admin/users/u1/setup-code": () => [200, { setupCode: {} }], "/admin/users/u1/unlock": () => [200, { unlocked: true }],
        "/admin/lockouts/addresses/unlock": () => [200, { unlocked: true }],
      };
      for (const [suspected, handOver] of [["yes", "return"], ["", "send"], ["", ""]]) expect((await ask(issueCode, { userId: "u1", suspected, handOver })).status).toBe(200);
      expect((await ask(unlockUser, { userId: "u1" })).status).toBe(200);
      expect((await ask(unlockAddress, { address: "203.0.113.7" })).status).toBe(200);
      expect(sent.map((s) => s.body)).toEqual([
        { suspectedCompromise: true, sendByEmail: false }, { suspectedCompromise: false, sendByEmail: true }, { suspectedCompromise: false, sendByEmail: false }, {}, { address: "203.0.113.7" },
      ]);
      await ask(unlockUser, { userId: "u1/../../x?y=1" });
      expect(sent.at(-1)?.path).toBe("/admin/users/u1%2F..%2F..%2Fx%3Fy%3D1/unlock");
    });
  });

  describe("不用登录的", () => {
    it("设好密码：写好 cookie，页面只知道登录了没有、密码泄露过没有", async () => {
      jar.set("__Host-melete_device", "device-0");
      replies = {
        "/auth/register": () => [200, { session: pairOf("r"), passwordBreached: true }],
        "/auth/setup-password": () => [200, { passwordBreached: false }],
      };
      const done = await ask(register, { name: "名", email: "e", code: "c", password: " p ", isAdmin: true }, { "user-agent": "UA" });
      expect([done.status, await done.json(), done.headers.get("cache-control")]).toEqual([200, { signedIn: true, passwordBreached: true }, "no-store"]);
      expect(written(done)).toMatchObject({ melete_rt: "refresh-r", "__Host-melete_device": "device-r" });
      // 只转要的那几格，密码前后的空格原样
      expect(sent[0].body).toEqual({ displayName: "名", email: "e", code: "c", password: " p ", deviceInfo: "UA", deviceCredential: "device-0" });

      const notSignedIn = await ask(setUp, { email: "e", code: "K7", password: "p" });
      expect([await notSignedIn.json(), written(notSignedIn)]).toEqual([{ signedIn: false, passwordBreached: false }, {}]);
      expect(sent[1].body).toMatchObject({ identifier: "e", code: "K7", newPassword: "p" });
    });

    it("找回只交一种凭据：有链接就不带验证码", async () => {
      replies = { "/auth/recovery/complete": () => [200, { passwordBreached: false }] };
      await ask(recover, { link: "L", email: "e", code: "c", password: "p" });
      await ask(recover, { email: "e", code: "c", password: "p" });
      expect(sent.map(({ body }) => [body.link, body.email, body.code, body.newPassword])).toEqual([["L", undefined, undefined, "p"], [undefined, "e", "c", "p"]]);
    });

    it("没做成的只转原因码与数，⛔ 不转接口的文字", async () => {
      replies = { "/auth/register": () => [400, { message: "内部的话", reason: "password_rejected", problems: [{ problem: "too_short", limit: 8 }], debug: "x" }] };
      const res = await ask(register);
      expect([res.status, await res.json()]).toEqual([400, { reason: "password_rejected", problems: [{ problem: "too_short", limit: 8 }] }]);
    });

    it("信的语言用页面说的那种，压过 cookie 里的；访客的地址原样带上，别的头一概不转", async () => {
      replies = { "/auth/recovery/code": () => [204] };
      jar.set("melete_locale", "zh");
      expect((await ask(mailRecovery, { email: "e" }, { "accept-language": "ja", "cf-connecting-ip": "203.0.113.7", "x-forwarded-for": "203.0.113.9", cookie: "melete_rt=secret" })).status).toBe(200);
      expect(Object.fromEntries(sent[0].headers)).toEqual({ "content-type": "application/json", "accept-language": "ja", "cf-connecting-ip": "203.0.113.7" });
      await ask(mailRecovery, { email: "e" });
      expect(sent[1].headers.get("accept-language")).toBe("zh");
    });
  });

  describe("登录着的", () => {
    it("访问令牌还有效：直接调", async () => {
      signIn();
      replies = { "/auth/account": () => [200, { name: "新名字" }] };
      const res = await ask(rename, { name: "新名字" });
      expect([res.status, await res.json(), written(res)]).toEqual([200, {}, {}]);
      expect(sent.map((s) => [s.path, s.method, s.headers.get("authorization")])).toEqual([["/auth/account", "PATCH", `Bearer ${jar.get("melete_at")}`]]);
    });

    it("快过期、或接口说不算数：先续期再做，换来的写进 cookie", async () => {
      for (const [accessInS, firstReply] of [[10, null], [600, 401]] as const) {
        signIn(accessInS);
        const next = pairOf(`next-${id}`);
        sent = [];
        replies = {
          "/auth/refresh": () => [200, next],
          "/auth/email/code": ({ headers }) => (headers.get("authorization") === `Bearer ${next.accessToken}` ? [204] : [firstReply ?? 500]),
        };
        const res = await ask(mailEmailCode, { email: "new" });
        expect([res.status, written(res).melete_rt]).toEqual([200, next.refreshToken]);
        expect(sent.filter((s) => s.path === "/auth/refresh")).toHaveLength(1);
      }
    });

    it("登录真的失效：401，只清那张不算数的访问令牌；没登录、续完还是 401 也一样", async () => {
      signIn();
      replies = { "/auth/email/code": () => [401], "/auth/refresh": () => [401] };
      const gone = await ask(mailEmailCode);
      expect([gone.status, await gone.json(), written(gone)]).toEqual([401, { signedOut: true }, { melete_at: "清掉" }]);

      signIn();
      replies = { "/auth/email/code": () => [401], "/auth/refresh": () => [200, pairOf(`again-${id}`)] };
      expect((await ask(mailEmailCode)).status).toBe(401);

      jar.clear();
      sent = [];
      expect((await ask(mailEmailCode)).status).toBe(401);
      expect(sent).toEqual([]);
    });

    it("续期没问成、没等到回答：504，⛔ 不当成登录失效", async () => {
      signIn(10);
      replies = { "/auth/refresh": () => [503] };
      expect((await ask(mailEmailCode)).status).toBe(504);
      signIn();
      replies = { "/auth/email/code": () => { throw new Error("断线"); } };
      const lost = await ask(mailEmailCode);
      expect([lost.status, await lost.json(), written(lost)]).toEqual([504, {}, {}]);
    });

    it("密码不对、要先确认本人：原样说原因，不当成登录失效", async () => {
      signIn();
      replies = { "/auth/reauth": () => [403, { message: "密码不对", reason: "invalid_credentials" }], "/auth/email/code": () => [403, { message: "x", reason: "reauth_required", reauthMethod: "password" }] };
      const wrong = await ask(reauth, { password: "x" });
      expect([wrong.status, await wrong.json(), written(wrong)]).toEqual([403, { reason: "invalid_credentials" }, {}]);
      expect(await (await ask(mailEmailCode)).json()).toEqual({ reason: "reauth_required", reauthMethod: "password" });
    });

    it("确认本人换了令牌：写进 cookie；同时来续期的别的标签页等它做完，拿到同一对，⛔ 不拿旧的去问接口", async () => {
      signIn();
      const old = jar.get("melete_rt")!;
      const confirmed = pairOf(`confirmed-${id}`);
      let finish = () => {};
      const slow = new Promise<void>((r) => { finish = r; });
      replies = { "/auth/reauth": async () => { await slow; return [200, { session: confirmed, recentAuthFor: 600 }]; }, "/auth/refresh": () => [401] };
      const confirming = ask(reauth, { password: "p" });
      await vi.waitFor(() => expect(sent).toHaveLength(1)); // 已经在确认了，另一个标签页这时才来
      const renewal = renewSession(old, new Headers());
      setTimeout(finish, 5);
      const res = await confirming;
      expect([res.status, await res.json(), written(res).melete_rt, written(res).melete_renew]).toEqual([200, {}, confirmed.refreshToken, "清掉"]);
      expect((await renewal).pair).toEqual(confirmed);
      expect(sent.map((s) => s.path)).toEqual(["/auth/reauth"]);
    });

    it("验证邮箱：留着这台的登录；接口没给新令牌的，说清要重新登录", async () => {
      signIn();
      replies = { "/auth/email/confirm": () => [200, { email: "new@example.test", session: pairOf(`moved-${id}`) }] };
      const kept = await ask(changeEmail, { code: "c" });
      expect([await kept.json(), written(kept).melete_rt]).toEqual([{ email: "new@example.test", signedIn: true }, `refresh-moved-${id}`]);
      signIn();
      replies = { "/auth/email/confirm": () => [200, { email: "new@example.test" }] };
      const lost = await ask(changeEmail, { code: "c" });
      expect([await lost.json(), written(lost)]).toEqual([{ email: "new@example.test", signedIn: false }, { melete_at: "清掉", melete_rt: "清掉", melete_renew: "清掉" }]);
    });

    it("改密码：这台也退出，换上新的设备凭据；没改成的什么都不动", async () => {
      signIn();
      replies = { "/auth/password/change": () => [200, { passwordBreached: true, device: { credential: "device-2", expiresIn: 60 } }] };
      const done = await ask(changePassword, { code: "c", password: "p" });
      expect([await done.json(), written(done)]).toEqual([{ passwordBreached: true }, { melete_at: "清掉", melete_rt: "清掉", melete_renew: "清掉", "__Host-melete_device": "device-2" }]);
      expect(sent[0].body).toEqual({ code: "c", newPassword: "p", deviceCredential: "device-0" });
      replies = { "/auth/password/change": () => [400, { reason: "invalid_code" }] };
      expect(written(await ask(changePassword))).toEqual({});
    });
  });
});
