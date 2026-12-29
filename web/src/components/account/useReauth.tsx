"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { AccountRequestError } from "@/lib/accountClient";
import { readReauthMethod, type ReauthMethod } from "@/lib/accountValues";
import { AccountForm, SubmitOrCancel } from "./AccountForm";
import { Button, ButtonLink } from "./buttons";
import { AccountHint, PasswordField } from "./fields";
import { GoogleMark } from "./GoogleMark";
import { useAccountForm } from "./useAccountForm";

interface Options {
  /** 密码管理器靠它知道是哪个账号的密码；第三方账号没有 */
  username: string;
  windowSeconds: number;
  /** 确认完接着做什么，小窗里说的话不同 */
  toDo: "changeEmail" | "manage";
  /** 第三方账号要离开这一页去那边走一圈，回到哪。⚠️ 页面上填到一半的不会留着 */
  returnTo?: string;
}

/**
 * 做要紧的事之前「先确认是你本人」。
 *
 * ⭐ 要不要确认、怎么确认都由接口说了算（reauth_required 与 reauthMethod），⛔ 不靠前端计时：guard 先照常做，接口说要确认才弹小窗。
 *   用密码的：输对了接着把原来那件事再做一次，页面上填过的不动。用第三方登录的：去那边走一圈，回到 returnTo，由人接着做。
 *
 * @returns guard 做一件可能要先确认的事，false = 取消了、没有做；ask 直接问（已经知道要确认时，免得填完才问）；dialog 小窗，放在页面里任何地方
 */
export function useReauth(options: Options) {
  const [asking, setAsking] = useState<{ method: ReauthMethod; resolve: (confirmed: boolean) => void } | null>(null);
  const ask = (method: ReauthMethod) => new Promise<boolean>((resolve) => setAsking({ method, resolve }));
  const guard = async (work: () => Promise<unknown>): Promise<boolean> => {
    for (;;) {
      try {
        await work();
        return true;
      } catch (error) {
        const facts = error instanceof AccountRequestError ? error.facts : {};
        const method = readReauthMethod(facts.reauthMethod);
        if (facts.reason !== "reauth_required" || !method) throw error; // 不会的那种照没做成说
        if (!(await ask(method))) return false;
      }
    }
  };
  const close = (confirmed: boolean) => {
    asking?.resolve(confirmed);
    setAsking(null);
  };
  return { ask, guard, dialog: asking && <ReauthDialog method={asking.method} {...options} onClose={close} /> };
}

function ReauthDialog({ method, username, windowSeconds, toDo, returnTo = "/me", onClose }: Options & { method: ReauthMethod; onClose: (confirmed: boolean) => void }) {
  const t = useTranslations("account");
  const dialog = useRef<HTMLDialogElement>(null);
  // showModal：焦点关在小窗里、Esc 能关、后面的内容点不到，都由浏览器管
  useEffect(() => {
    dialog.current?.showModal();
  }, []);
  const form = useAccountForm({ returnTo });
  const { busy, submit, post, errorsOf } = form;
  const confirm = submit("reauth", ["password"], async ({ password }) => {
    await post("/auth/account/reauth", { password });
    dialog.current?.close(); // 先关再走：焦点回到打开它的地方
    onClose(true);
    return true;
  });
  const minutes = Math.round(windowSeconds / 60);
  return (
    <dialog ref={dialog} aria-labelledby="reauth-title" onCancel={(e) => { e.preventDefault(); if (!busy) onClose(false); }}
            className="m-auto w-[calc(100%-2rem)] max-w-[400px] rounded-2xl bg-raise p-6 text-ink shadow-[0_24px_60px_-20px_rgba(0,0,0,0.35)] backdrop:bg-black/35">
      <h2 id="reauth-title" className="text-[1.1rem] font-semibold">{t("reauth.title")}</h2>
      {method === "third_party" ? (
        <>
          <p className="mt-3 text-[0.88rem] leading-relaxed">{t("reauth.googleBody", { minutes })}</p>
          <div className="mt-4 grid gap-2.5">
            {/* 整页打开：这个地址会跳到别的网站 */}
            <ButtonLink hard href={`/auth/akasha?confirm=1&return=${encodeURIComponent(returnTo)}`}><GoogleMark />{t("reauth.google")}</ButtonLink>
            <Button kind="outline" onClick={() => onClose(false)}>{t("cancel")}</Button>
          </div>
        </>
      ) : (
        <>
          <p className="mt-3 text-[0.88rem] leading-relaxed">{t(toDo === "manage" ? "reauth.manageBody" : "reauth.body", { minutes })}</p>
          <div className="mt-3.5">
            <AccountForm of={form} onSubmit={confirm}>
              <AccountHint username={username} />
              <PasswordField name="password" label={t("password")} kind="current" errors={errorsOf("password")} />
              <SubmitOrCancel busy={busy} submit={t("reauth.confirm")} onCancel={() => onClose(false)} />
            </AccountForm>
          </div>
        </>
      )}
    </dialog>
  );
}
