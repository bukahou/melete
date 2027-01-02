import { createElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import type { AccountOptions } from "@/lib/accountOptions";
import type { AccountOverview } from "@/lib/claims";
import { renderPage } from "@/testing/renderPage";
import { AccountSection } from "./AccountSection";
import { PasswordPanel } from "./PasswordPanel";
import { PasswordRuleList } from "./PasswordRuleList";
import { SetupForm } from "./SetupForm";

vi.mock("next/link", () => ({ default: ({ children, ...props }: { children?: ReactNode }) => createElement("a", props, children) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: () => undefined, push: () => undefined }) }));

const rules = (over: Partial<AccountOptions["password"]> = {}): AccountOptions["password"] => ({ minLength: 11, maxLength: 73, rejects: ["common", "same_as_identifier", "breached"], ...over });
const options = (over: Partial<AccountOptions> = {}): AccountOptions => ({
  registrationOpen: true, mailAvailable: true, signInIdentifiers: ["email"], username: { minLength: 1, maxLength: 9, pattern: "" }, password: rules(),
  code: { length: 6, expiresIn: 600, resendAfter: 60 }, recoveryLinkExpiresIn: 3600, setupCodeExpiresIn: 86400, nameMinLength: 1, nameMaxLength: 40, reauthWindow: 600, ...over,
});

describe("密码的规则写在输入框旁", () => {
  it("几位照接口给的写，中日都是", async () => {
    for (const locale of ["zh", "ja"] as const) {
      const { text } = await renderPage(<PasswordRuleList id="r" rules={rules()} value="" />, locale);
      expect(text).toMatch(/11.*73/);
      expect((await renderPage(<PasswordRuleList id="r" rules={rules({ minLength: 9, maxLength: 60 })} value="" />, locale)).text).toMatch(/9.*60/);
    }
  });

  it("接口说还不收哪几种，就列哪几种；没见过的不列，接口没给这一项时只说长度", async () => {
    const all = (await renderPage(<PasswordRuleList id="r" rules={rules()} value="" />)).text;
    for (const said of ["常见", "邮箱", "泄露"]) expect(all).toContain(said);
    const some = (await renderPage(<PasswordRuleList id="r" rules={rules({ rejects: ["common", "something_new"] })} value="" />)).text;
    expect(some).toContain("常见");
    expect(some).not.toMatch(/泄露|something_new/);
    const older = { minLength: 11, maxLength: 73 } as AccountOptions["password"];
    expect((await renderPage(<PasswordRuleList id="r" rules={older} value="" />)).text).toMatch(/^\D*11\D+73\D*$/);
  });

  it("边打边说还差几位、多了几位；一个字算一位，与接口的数法相同", async () => {
    const said = async (value: string) => (await renderPage(<PasswordRuleList id="r" rules={rules({ maxLength: 14 })} value={value} />)).text;
    expect(await said("")).not.toMatch(/还差|多了|够了/);
    expect(await said("abc")).toContain("还差 8 位");
    expect(await said("密码🔑")).toContain("还差 8 位");
    expect(await said("a".repeat(11))).toContain("够了");
    expect(await said("a".repeat(16))).toContain("多了 2 位");
  });

  it("设密码的表单带着规则，并挂在输入框的说明上", async () => {
    const { html, text } = await renderPage(<SetupForm options={options()} />);
    expect(text).toMatch(/至少 11 位，最多 73 位/);
    const described = /name="password"[^>]*|<input[^>]*name="password"[^>]*>/.exec(html)![0];
    const ids = /aria-describedby="([^"]*)"/.exec(html.slice(html.lastIndexOf("<input", html.indexOf('name="password"')), html.indexOf('name="password"') + described.length))![1].split(" ");
    expect(ids.some((id) => html.includes(`<ul id="${id}"`))).toBe(true);
  });

  it("「我的」里改密码，第一步只发验证码，还不问新密码", async () => {
    const { text, html } = await renderPage(<PasswordPanel email="a@example.com" options={options()} onCancel={() => undefined} />);
    expect(text).toContain("a@example.com");
    expect(html).not.toContain('name="password"');
  });
});

describe("登录方式", () => {
  const account = (over: Partial<AccountOverview>): AccountOverview => ({
    signInMethod: "password", name: "小明", email: "a@example.com", emailVerified: true, canRename: true, canChangeEmail: false, canChangePassword: true, recentAuthFor: 0, reauthMethod: "password", ...over,
  } as AccountOverview);

  it("用 Google 登录的看不到改名、改密码、验证邮箱，只说去哪里改；地址里写着要展开改密码也一样", async () => {
    for (const locale of ["zh", "ja"] as const) {
      const { html, text } = await renderPage(
        <AccountSection account={account({ signInMethod: "third_party", providerName: "Google", canRename: false, canChangePassword: false, reauthMethod: "third_party" })}
                        options={options()} thirdPartyEmail="g@example.com" initialPanel="password" />, locale);
      expect(text).toContain("Google");
      expect(text).toContain("g@example.com");
      expect(html).not.toMatch(/<button|<input|<form/);
    }
  });

  it("用密码登录的三行都在；能做什么照接口给的", async () => {
    const { html, text } = await renderPage(<AccountSection account={account({})} options={options()} />);
    expect(text).toContain("小明");
    expect(html.match(/<button/g)).toHaveLength(2); // 改名字、改密码；验证过的邮箱不能再换
    const unverified = await renderPage(<AccountSection account={account({ emailVerified: false, canChangeEmail: true, canChangePassword: false })} options={options()} />);
    expect(unverified.text).toContain("去验证");
    expect(unverified.text).not.toContain("改密码 ");
  });
});
