import { createElement, type ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AccountOptions } from "@/lib/accountOptions";
import type { AccountOverview, AdminUser, MyProfile } from "@/lib/claims";
import { renderPage } from "@/testing/renderPage";

// 「我的」、登录、用户管理整页一起画：接口给什么，页面就该是什么样。接口、跳转、cookie 都是假的。
vi.mock("next/link", () => ({ default: ({ prefetch: _p, ...props }: Record<string, unknown> & { children?: ReactNode }) => createElement("a", props) }));
vi.mock("next/image", () => ({ default: () => null }));
vi.mock("next/navigation", () => ({
  notFound: () => { throw new Error("找不到"); },
  unstable_rethrow: () => undefined,
  useRouter: () => ({ refresh: () => undefined }),
}));
vi.mock("next/headers", () => ({ cookies: async () => ({ get: () => undefined }) }));
vi.mock("next-intl/server", async () => {
  const { createTranslator } = await import("next-intl");
  const { default: zh } = await import("@/messages/zh.json");
  return { getLocale: async () => "zh", getTranslations: async (namespace: string) => createTranslator({ locale: "zh", messages: zh, namespace: namespace as never }) };
});
const api = vi.hoisted(() => {
  const names = ["getAccountOverview", "getLockouts", "getMailReport", "getMyBank", "getMyProfile", "getSessions", "listAdminUsers", "listBanks"] as const;
  return Object.fromEntries(names.map((n) => [n, vi.fn()])) as Record<(typeof names)[number], ReturnType<typeof vi.fn>>;
});
const ApiError = vi.hoisted(() => class extends Error { constructor(readonly status: number) { super(); } });
vi.mock("@/lib/api", () => ({ ...api, ApiError }));
const availability = vi.hoisted(() => vi.fn());
vi.mock("@/lib/accountOptions", () => ({ getAccountAvailability: availability }));
vi.mock("@/lib/session", async () => ({ safeReturnPath: (await import("@/lib/session-core")).safeReturnPath }));

const { default: MePage } = await import("./me/page");
const { default: LoginPage } = await import("./auth/login/page");
const { default: AdminPage } = await import("./admin/page");

const options: AccountOptions = {
  registrationOpen: true, mailAvailable: true, signInIdentifiers: ["email"], username: { minLength: 1, maxLength: 9, pattern: "" }, password: { minLength: 8, maxLength: 64, rejects: [] },
  code: { length: 6, expiresIn: 600, resendAfter: 60 }, recoveryLinkExpiresIn: 3600, setupCodeExpiresIn: 86400, nameMinLength: 1, nameMaxLength: 32, reauthWindow: 600,
};
const profile = (over: Partial<MyProfile> = {}): MyProfile => ({ id: "u1", displayName: "小明", tier: "basic", createdAt: "2026-01-01T00:00:00Z", ...over } as MyProfile);
const account = (over: Partial<AccountOverview> = {}): AccountOverview =>
  ({ signInMethod: "password", name: "小明", email: "a@example.com", emailVerified: true, canRename: true, canChangeEmail: false, canChangePassword: true, recentAuthFor: 0, ...over } as AccountOverview);
const session = (id: string, current: boolean) => ({ id, current, deviceInfo: `设备${id}`, lastActiveAt: "2026-01-01T00:00:00Z" });
const search = <T extends object>(s: T) => ({ searchParams: Promise.resolve(s) });
const failed = () => Promise.reject(new ApiError(503));

beforeEach(() => {
  vi.clearAllMocks();
  availability.mockResolvedValue({ state: "on", options });
  api.getMyProfile.mockResolvedValue(profile());
  api.getAccountOverview.mockResolvedValue(account());
  api.getSessions.mockResolvedValue([session("甲", true), session("乙", false)]);
  api.listBanks.mockResolvedValue([{ slug: "one", name: "第一个题库", visibility: "public" }, { slug: "two", name: "第二个题库", visibility: "private" }]);
  api.getMyBank.mockResolvedValue({ source: "chosen", bankSlug: "one" });
});

describe("我的", () => {
  const show = async (s: { n?: string; change?: string } = {}) => renderPage(await MePage(search(s)));

  it("头像与名字、登录方式、题库、外观、语言、登录设备、登出都在这一页；会让人退出登录的在最后", async () => {
    const { html, text } = await show();
    for (const said of ["小明", "登录方式", "改密码", "第一个题库", "跟随系统", "日本語", "设备甲", "登出其他设备"]) expect(text).toContain(said);
    const order = ["登录方式", "题库", "外观和语言", "登录设备"].map((title) => html.indexOf(`<h2>${title}`));
    expect(order).toEqual([...order].sort((a, b) => a - b));
    expect(html.indexOf('href="/auth/logout"')).toBeGreaterThan(order.at(-1)!);
  });

  it("「换题库」指过来的锚点在；正在学的那个没有按钮，别的有", async () => {
    const { html } = await show();
    const bank = html.slice(html.indexOf('<section id="bank"'), html.indexOf('<section id="look"'));
    expect(bank).toContain("第一个题库");
    expect([...bank.matchAll(/name="bank" value="([^"]*)"/g)].map((m) => m[1])).toEqual(["two"]);
  });

  it("用户管理的入口只有管理员有", async () => {
    expect((await show()).links.some((l) => l.href === "/admin")).toBe(false);
    api.getMyProfile.mockResolvedValue(profile({ tier: "admin" }));
    expect((await show()).links.some((l) => l.href === "/admin")).toBe(true);
  });

  it("用 Google 登录的：看不到改名、改密码，地址里写着要展开改密码也一样", async () => {
    api.getAccountOverview.mockResolvedValue(account({ signInMethod: "third_party", providerName: "Google", canRename: false, canChangePassword: false }));
    const { html, text } = await show({ change: "password" });
    const section = html.slice(html.indexOf('<section id="account"'), html.indexOf('<section id="bank"'));
    expect(section).toContain("Google");
    expect(section).not.toMatch(/<button|<input|<form/);
    expect(text).not.toContain("改密码");
  });

  it("地址里的码只认得两个，⛔ 不显示带来的文字", async () => {
    expect((await show({ n: "sess-ok" })).text).toContain("已登出其他设备");
    expect((await show({ n: "fail" })).text).toContain("操作失败");
    for (const n of ["toString", "<b>点这里</b>"]) expect((await show({ n })).html).not.toMatch(/class="note"|点这里/);
  });

  it("哪一段取不到就只说那一段；「没有题库」与「取不到」说的不一样", async () => {
    api.listBanks.mockImplementation(failed);
    api.getSessions.mockImplementation(failed);
    api.getAccountOverview.mockImplementation(failed);
    const down = (await show()).text;
    for (const said of ["题库列表暂时取不到", "列表暂时取不到，其余功能不受影响", "登录方式暂时取不到", "登出"]) expect(down).toContain(said);
    api.listBanks.mockResolvedValue([]);
    expect((await show()).text).toContain("现在没有能看的题库");
  });
});

describe("登录", () => {
  const show = async (s: Record<string, string> = {}) => renderPage(await LoginPage(search(s)));

  it("Google 与邮箱在同一页；登录之后回到哪一直跟着", async () => {
    const { html, links } = await show({ return: "/history" });
    expect(links.find((l) => l.name.includes("Google"))?.href).toBe("/auth/akasha?return=%2Fhistory");
    expect(html).toMatch(/<input[^>]*name="return"[^>]*value="\/history"/);
    expect(links.map((l) => l.href)).toEqual(expect.arrayContaining(["/auth/register?return=%2Fhistory", "/auth/recovery?return=%2Fhistory"]));
    expect((await show({ return: "//evil.example" })).html).not.toContain("evil");
  });

  it("没成的说清是哪一种；原因码不认得时说通用的那句，⛔ 不显示", async () => {
    expect((await show({ error: "invalid_credentials" })).text).toContain("邮箱或密码不对");
    expect((await show({ oidc_error: "cancelled" })).html).toContain('role="alert"');
    expect((await show({ oidc_error: "<i>点这里</i>" })).text).not.toContain("点这里");
  });

  it("不开放注册就没有注册；没开邮箱登录时只有 Google；问不到时 Google 照样在，另说一句", async () => {
    availability.mockResolvedValue({ state: "on", options: { ...options, registrationOpen: false } });
    expect((await show()).links.some((l) => l.href.startsWith("/auth/register"))).toBe(false);
    availability.mockResolvedValue({ state: "off" });
    const off = await show();
    expect(off.html).not.toMatch(/<input|或者用邮箱/);
    expect(off.links.map((l) => l.href)).toEqual(["/auth/akasha?return=%2F"]);
    availability.mockResolvedValue({ state: "unknown" });
    const unknown = await show();
    expect(unknown.text).toContain("邮箱登录暂时用不了");
    expect(unknown.links).toHaveLength(1);
  });
});

describe("用户管理", () => {
  const user = (id: string, over: Partial<AdminUser>): AdminUser => ({ id, displayName: `人${id}`, tier: "basic", createdAt: "2026-01-01T00:00:00Z", signInMethod: "password", passwordSet: true, email: `${id}@example.com`, ...over } as AdminUser);
  const nobody = { accounts: [], addresses: [], unknownNames: 0 };
  beforeEach(() => {
    api.listAdminUsers.mockResolvedValue({ items: [user("1", {}), user("2", { tier: "advanced" }), user("3", { tier: "admin" })], total: 3, page: 1, pageSize: 20 });
    api.getLockouts.mockResolvedValue(nobody);
    api.getMailReport.mockResolvedValue({ configured: true, days: 7, sent: 4, failed: 0, recentFailures: [] });
  });
  const show = async (s: Record<string, string> = {}) => renderPage(await AdminPage(search(s)));

  it("普通的能升、高级的能降，管理员没有按钮", async () => {
    const { html } = await show();
    expect([...html.matchAll(/name="userId" value="(\d)".*?name="tier" value="(\w+)"/g)].map((m) => [m[1], m[2]])).toEqual([["1", "advanced"], ["2", "basic"]]);
  });

  it("有人锁着时列出来；锁定与发信取不到时，用户列表照样在", async () => {
    expect((await show()).text).not.toContain("解锁");
    api.getLockouts.mockResolvedValue({ ...nobody, accounts: [{ user: user("9", {}), lockout: { lockedUntil: "2026-01-01T01:00:00Z" } }] });
    expect((await show()).links.some((l) => l.href === "/admin/users/9")).toBe(true);
    api.getLockouts.mockImplementation(failed);
    api.getMailReport.mockImplementation(failed);
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    expect((await show()).text).toContain("人1");
  });

  it("不是管理员：与没有这一页一样", async () => {
    api.listAdminUsers.mockRejectedValue(new ApiError(404));
    await expect(AdminPage(search({}))).rejects.toThrow("找不到");
  });
});
