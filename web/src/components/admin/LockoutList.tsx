"use client";

import Link from "next/link";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { Lock } from "lucide-react";
import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import type { AccountOverview, Lockouts } from "@/lib/claims";
import { Section } from "@/components/Page";
import { Notice } from "@/components/account/Notice";
import { useAccountForm } from "@/components/account/useAccountForm";
import { useReauth } from "@/components/account/useReauth";
import { ClockTime } from "./ClockTime";

/** 因为连错太多次锁着的账号与来源，都能提前解开。什么都没锁时整段不出现。 */
export function LockoutList({ lockouts, me, options }: { lockouts: Lockouts; me: AccountOverview; options: AccountOptions }) {
  const t = useTranslations("admin.locks");
  const router = useRouter();
  const form = useAccountForm({ returnTo: "/admin" });
  const { guard, dialog } = useReauth({ username: me.username ?? "", windowSeconds: options.reauthWindow, toDo: "manage", returnTo: "/admin" });
  const [done, setDone] = useState(false);
  const { accounts, addresses, unknownNames } = lockouts;
  const nothing = accounts.length + addresses.length + unknownNames === 0;
  if (nothing && !done) return null;

  const unlock = (route: "/auth/admin/unlock" | "/auth/admin/unlock-address", fields: Record<string, string>) => () =>
    void form.run("unlock", async () => {
      setDone(false);
      await guard(async () => {
        await form.post(route, fields);
        setDone(true);
        router.refresh();
      });
    });
  const row = (key: string, who: React.ReactNode, note: string, until: string, onUnlock: () => void) => (
    <li key={key} className="mx-2 flex min-h-14 items-center gap-3 border-b border-line-2 py-2.5 pl-3 pr-1">
      <span className="min-w-0 flex-1">
        <span id={`lock-${key}`} className="block truncate text-[0.92rem]">{who}</span>
        <span className="block text-[0.72rem] text-muted">{note} · {t.rich("until", { at: () => <ClockTime at={until} /> })}</span>
      </span>
      <button type="button" id={`unlock-${key}`} aria-labelledby={`unlock-${key} lock-${key}`} disabled={form.busy} onClick={onUnlock}
              className="shrink-0 rounded-[7px] border border-line bg-tile px-3 py-1.5 text-[0.82rem] text-accent-ink hover:bg-accent-soft disabled:opacity-55">
        {t("unlock")}
      </button>
    </li>
  );
  return (
    <Section icon={<Lock size={15} />} title={t("title")}>
      <div className="grid gap-3 px-2 pt-3 empty:hidden">
        {form.alert && <Notice tone="problem" title={form.alert.title} />}
        {done && <Notice tone="done" title={t("unlocked")} />}
      </div>
      <ul>
        {accounts.map(({ user, lockout }) => row(user.id, (
          <Link href={`/admin/users/${user.id}`} className="hover:underline">{user.displayName}</Link>
        ), t("account", { username: user.username }), lockout.lockedUntil, unlock("/auth/admin/unlock", { userId: user.id })))}
        {addresses.map(({ address, lockout }) => row(address, <span className="font-mono text-[0.86rem]">{address}</span>, t("address"), lockout.lockedUntil,
          unlock("/auth/admin/unlock-address", { address })))}
      </ul>
      {unknownNames > 0 && <p className="px-4 pt-3 text-[0.74rem] leading-relaxed text-muted">{t("unknown", { n: unknownNames })}</p>}
      {dialog}
    </Section>
  );
}
