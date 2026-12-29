"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { KeyRound } from "lucide-react";
import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import { setupCodeBlockKey } from "@/lib/accountValues";
import type { AccountOverview, AdminUserDetail, SetupCode } from "@/lib/claims";
import { Section } from "@/components/Page";
import { Button } from "@/components/account/buttons";
import { Notice } from "@/components/account/Notice";
import { useAccountForm } from "@/components/account/useAccountForm";
import { useReauth } from "@/components/account/useReauth";
import { CheckField } from "./CheckField";
import { ClockTime } from "./ClockTime";
import { SetupCodeCard } from "./SetupCodeCard";

interface Issued {
  setupCode: SetupCode;
  signedOut?: { devices: number; complete: boolean };
}

/**
 * 一个人的登录：锁着的话能解开；密码能重置（给设定码，由本人自己设）。
 * 能不能重置、为什么不能由接口给（setupCodeBlocked），⛔ 这里不自己判断。
 */
export function UserSecurity({ detail, me, options }: { detail: AdminUserDetail; me: AccountOverview; options: AccountOptions }) {
  const t = useTranslations("admin.user");
  const router = useRouter();
  const { user, lockout } = detail;
  const here = `/admin/users/${user.id}`;
  const form = useAccountForm({ returnTo: here });
  const { busy, run, post } = form;
  const { guard, dialog } = useReauth({ username: me.username ?? "", windowSeconds: options.reauthWindow, toDo: "manage", returnTo: here });
  const [suspected, setSuspected] = useState(false);
  const [issued, setIssued] = useState<Issued | null>(null);
  const [unlocked, setUnlocked] = useState(false);

  const unlock = () => run("unlock", () => guard(async () => {
    await post("/auth/admin/unlock", { userId: user.id });
    setUnlocked(true);
    router.refresh();
  }).then(() => {}));
  const issue = () => run("issueSetupCode", () => guard(async () => {
    setIssued(await post<Issued>("/auth/admin/setup-code", { userId: user.id, suspected: suspected ? "yes" : "" }));
    router.refresh(); // 有没有密码、登着几台都可能变了
  }).then(() => {}));

  const blocked = detail.setupCodeBlocked;
  return (
    <>
      {form.alert && <div className="mb-4"><Notice tone="problem" title={form.alert.title}>{form.alert.detail}</Notice></div>}
      {lockout ? (
        <div className="mb-6 grid justify-items-start gap-3">
          <div className="w-full">
            <Notice tone="warn" title={t.rich("locked", { at: () => <ClockTime at={lockout.lockedUntil} /> })}>{t("lockedNote")}</Notice>
          </div>
          <Button size="small" kind="outline" disabled={busy} onClick={() => void unlock()}>{t("unlock")}</Button>
        </div>
      ) : unlocked && <div className="mb-6"><Notice tone="done" title={t("unlocked")} /></div>}

      <Section icon={<KeyRound size={15} />} title={t("password")}>
        <div className="grid max-w-[30rem] grid-cols-[minmax(0,1fr)] gap-4 px-4 pt-4">
          {blocked ? <p className="text-[0.88rem] leading-relaxed text-muted">{t(`blocked.${setupCodeBlockKey(blocked)}`, { provider: user.providerName ?? t("otherProvider") })}</p> : issued ? (
            <>
              {issued.signedOut && (issued.signedOut.complete
                ? <Notice tone="done" title={t("signedOut", { n: issued.signedOut.devices })} />
                : <Notice tone="warn" title={t("signedOutPartly")}>{t("signedOutPartlyNote")}</Notice>)}
              <p className="text-[0.88rem] leading-relaxed">{t("handOver")}</p>
              <SetupCodeCard code={issued.setupCode} />
            </>
          ) : user.passwordSet ? (
            <>
              <p className="text-[0.88rem] leading-relaxed">{t("resetNote")}{!suspected && t("oldStillWorks")}</p>
              <CheckField label={t("suspected")} tip={t("suspectedTip", { n: detail.activeSessions })} checked={suspected} disabled={busy} onChange={(e) => setSuspected(e.target.checked)} />
              <div><Button size="small" kind={suspected ? "danger" : "outline"} disabled={busy} onClick={() => void issue()}>{suspected ? t("resetNow", { n: detail.activeSessions }) : t("reset")}</Button></div>
            </>
          ) : (
            <>
              <p className="text-[0.88rem] leading-relaxed">{t("notSetNote")}</p>
              <div><Button size="small" kind="outline" disabled={busy} onClick={() => void issue()}>{t("issue")}</Button></div>
            </>
          )}
        </div>
      </Section>
      {dialog}
    </>
  );
}
