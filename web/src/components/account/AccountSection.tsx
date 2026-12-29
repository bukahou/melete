"use client";

import { useEffect, useId, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { KeyRound } from "lucide-react";
import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import { readSignInMethod } from "@/lib/accountValues";
import type { AccountOverview } from "@/lib/claims";
import { Section } from "@/components/Page";
import { EmailPanel } from "./EmailPanel";
import { GoogleMark } from "./GoogleMark";
import { NamePanel } from "./NamePanel";
import { Notice } from "./Notice";
import { PasswordPanel } from "./PasswordPanel";
import { leaveForSignIn } from "./signInMessage";

export type AccountPanel = "name" | "email" | "password";

/**
 * 「我的」里的登录方式。密码账号四行（用户名、名字、邮箱、密码），第三方账号一行加说明。
 *
 * ⭐ 能做什么一律照接口给的（canRename、canChangeEmail、canChangePassword），⛔ 这里不自己判断；
 *   做不了的说一句为什么。改的时候就地展开，一次只开一个。
 */
export function AccountSection({ account, thirdPartyEmail, options, initialPanel }: {
  account: AccountOverview;
  /** 第三方账号的邮箱来自资料接口 */
  thirdPartyEmail?: string | null;
  options: AccountOptions;
  /** 打开页面就展开的（从「现在换一个密码」来） */
  initialPanel?: AccountPanel;
}) {
  const t = useTranslations("account");
  const router = useRouter();
  const [open, setOpen] = useState<AccountPanel | null>(initialPanel === "password" && account.canChangePassword ? "password" : null);
  const [done, setDone] = useState<string | null>(null);
  const openers = useRef<Partial<Record<AccountPanel, HTMLButtonElement | null>>>({});
  const closed = useRef<AccountPanel | null>(null);

  // 地址里的「打开就展开」用过就去掉：刷新、登录回来时不再展开
  useEffect(() => {
    if (initialPanel) window.history.replaceState(window.history.state, "", window.location.pathname);
  }, [initialPanel]);
  // 收起之后，光标回到打开它的那个按钮
  useEffect(() => {
    if (open || !closed.current) return;
    openers.current[closed.current]?.focus();
    closed.current = null;
  }, [open]);

  const show = (panel: AccountPanel) => { setDone(null); setOpen(panel); };
  const hide = () => { closed.current = open; setOpen(null); };
  /** 做好了：说一声，重新读一遍（侧栏的头像与名字也跟着变） */
  const finish = (message: string) => { setDone(message); hide(); router.refresh(); };

  const method = readSignInMethod(account.signInMethod);
  if (method !== "password") {
    // 上游的名字由接口给；没给的（不对外的内部名字）说「第三方账号」
    const provider = account.providerName;
    return (
      <Section icon={<KeyRound size={15} />} title={t("mine.title")}>
        <ul>
          <Row label={provider ? <span className="inline-flex items-center gap-1.5">{provider === "Google" && <GoogleMark />}{provider}</span> : t(method ? "mine.thirdParty" : "mine.otherMethod")} value={thirdPartyEmail} />
        </ul>
        {method && <p className="px-4 pt-3 text-[0.74rem] leading-relaxed text-muted">{provider ? t("mine.providerNote", { provider }) : t("mine.thirdPartyNote")}</p>}
      </Section>
    );
  }

  const username = account.username ?? "";
  const email = account.email ?? "";
  const action = (panel: AccountPanel, allowed: boolean, label: string) => (allowed ? {
    label, expanded: open === panel, onClick: () => show(panel), ref: (el: HTMLButtonElement | null) => { openers.current[panel] = el; },
  } : undefined);
  const emailAction = !email ? "mine.addEmail" : account.emailVerified ? "mine.changeEmail" : "mine.verifyEmail";
  // 改不了密码与邮箱时说为什么；邮箱没验证的，去验证的按钮就在上面一行
  const blocked = !options.mailAvailable ? "mine.noMail" : !account.canChangePassword ? (email ? "mine.verifyFirst" : "mine.addFirst") : null;
  return (
    <Section icon={<KeyRound size={15} />} title={t("mine.title")}>
      <ul>
        <Row label={t("username")} value={username} />
        <Row label={t("name")} value={account.name} action={action("name", account.canRename, t("mine.rename"))} />
        <Row label={t("email")} value={email || t("mine.noEmail")} badge={email && !account.emailVerified ? t("mine.unverified") : undefined}
             action={action("email", account.canChangeEmail, t(emailAction))} />
        <Row label={t("password")} value={<span aria-hidden>••••••••</span>} action={action("password", account.canChangePassword, t("mine.changePassword"))} />
      </ul>
      {blocked && <p className="px-4 pt-3 text-[0.74rem] leading-relaxed text-muted">{t(blocked)}</p>}
      <div className="px-2 pt-3 empty:hidden">
        {done && <Notice tone="done" title={done} />}
        {open === "name" && <NamePanel name={account.name} maxLength={options.nameMaxLength} onCancel={hide} onDone={() => finish(t("mine.renamed"))} />}
        {open === "email" && (
          <EmailPanel account={account} options={options} onCancel={hide}
                      onDone={({ signedIn }) => (signedIn ? finish(t(email && !account.emailVerified ? "mine.emailVerified" : "mine.emailChanged")) : leaveForSignIn("emailChanged", "/me"))} />
        )}
        {open === "password" && <PasswordPanel username={username} email={email} options={options} onCancel={hide} />}
      </div>
    </Section>
  );
}

function Row({ label, value, badge, action }: {
  label: React.ReactNode; value: React.ReactNode; badge?: string;
  action?: { label: string; expanded: boolean; onClick: () => void; ref: React.Ref<HTMLButtonElement> };
}) {
  const id = useId();
  return (
    <li className="mx-2 flex min-h-12 items-center gap-3 border-b border-line-2 py-2 pl-3 pr-1 text-[0.88rem]">
      <span id={`${id}-label`} className="min-w-[4.5rem] shrink-0">{label}</span>
      <span className="min-w-0 flex-1 text-muted [overflow-wrap:anywhere]">
        {value}
        {badge && <span className="ml-2 inline-block rounded-full border border-caution px-2 py-px text-[0.7rem] text-caution">{badge}</span>}
      </span>
      {action && (
        // 日文的几个按钮都叫「変更」：读屏要连同这一行的名字一起念，才分得出改的是哪一项
        <button type="button" ref={action.ref} onClick={action.onClick} aria-expanded={action.expanded} id={`${id}-action`} aria-labelledby={`${id}-label ${id}-action`}
                className="shrink-0 rounded-[7px] border border-line bg-tile px-3 py-1.5 text-[0.82rem] text-accent-ink hover:bg-accent-soft">
          {action.label}
        </button>
      )}
    </li>
  );
}
