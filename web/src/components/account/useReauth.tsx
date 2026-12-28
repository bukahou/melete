"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { AccountRequestError } from "@/lib/accountClient";
import { AccountForm, SubmitOrCancel } from "./AccountForm";
import { AccountHint, PasswordField } from "./fields";
import { useAccountForm } from "./useAccountForm";

/**
 * 做要紧的事之前「先确认是你本人」。
 *
 * ⭐ 要不要确认由接口说了算（reauth_required），⛔ 不靠前端计时：guard 先照常做，接口说要确认才弹小窗，
 *   输对了接着把原来那件事再做一次，页面上填过的不动。
 *
 * @returns guard 做一件可能要先确认的事，false = 取消了、没有做；dialog 小窗，放在页面里任何地方
 */
export function useReauth({ username, windowSeconds }: { username: string; windowSeconds: number }) {
  const [answer, setAnswer] = useState<{ resolve: (confirmed: boolean) => void } | null>(null);
  const ask = () => new Promise<boolean>((resolve) => setAnswer({ resolve }));
  const guard = async (work: () => Promise<unknown>): Promise<boolean> => {
    for (;;) {
      try {
        await work();
        return true;
      } catch (error) {
        const facts = error instanceof AccountRequestError ? error.facts : {};
        // 别的确认办法（再走一次第三方登录）这里用不到：要先确认的只有换邮箱，而它只给用户名 + 密码的账号
        if (facts.reason !== "reauth_required" || facts.reauthMethod !== "password") throw error;
        if (!(await ask())) return false;
      }
    }
  };
  const close = (confirmed: boolean) => {
    answer?.resolve(confirmed);
    setAnswer(null);
  };
  return { guard, dialog: answer && <ReauthDialog username={username} minutes={Math.round(windowSeconds / 60)} onClose={close} /> };
}

function ReauthDialog({ username, minutes, onClose }: { username: string; minutes: number; onClose: (confirmed: boolean) => void }) {
  const t = useTranslations("account");
  const dialog = useRef<HTMLDialogElement>(null);
  // showModal：焦点关在小窗里、Esc 能关、后面的内容点不到，都由浏览器管
  useEffect(() => {
    dialog.current?.showModal();
  }, []);
  const form = useAccountForm();
  const { busy, submit, post, errorsOf } = form;
  const confirm = submit("reauth", ["password"], async ({ password }) => {
    await post("/auth/account/reauth", { password });
    dialog.current?.close(); // 先关再走：焦点回到打开它的地方
    onClose(true);
    return true;
  });
  return (
    <dialog ref={dialog} aria-labelledby="reauth-title" onCancel={(e) => { e.preventDefault(); if (!busy) onClose(false); }}
            className="m-auto w-[calc(100%-2rem)] max-w-[400px] rounded-2xl bg-raise p-6 text-ink shadow-[0_24px_60px_-20px_rgba(0,0,0,0.35)] backdrop:bg-black/35">
      <h2 id="reauth-title" className="text-[1.1rem] font-semibold">{t("reauth.title")}</h2>
      <p className="mt-3 text-[0.88rem] leading-relaxed">{t("reauth.body", { minutes })}</p>
      <div className="mt-3.5">
        <AccountForm of={form} onSubmit={confirm}>
          <AccountHint username={username} />
          <PasswordField name="password" label={t("password")} kind="current" errors={errorsOf("password")} />
          <SubmitOrCancel busy={busy} submit={t("reauth.confirm")} onCancel={() => onClose(false)} />
        </AccountForm>
      </div>
    </dialog>
  );
}
