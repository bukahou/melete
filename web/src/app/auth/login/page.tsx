import Image from "next/image";
import logo from "../../icon.png";
import { KeyRound } from "lucide-react";
import { getTranslations } from "next-intl/server";
import { ButtonLink } from "@/components/account/buttons";
import { FreshOnReturn } from "@/components/account/FreshOnReturn";
import { GoogleMark } from "@/components/account/GoogleMark";
import { getAccountAvailability } from "@/lib/accountOptions";
import { authPages } from "@/lib/authPages";
import { loginErrorKey } from "@/lib/loginError";
import { safeReturnPath } from "@/lib/session";

/**
 * 登录弹窗：先选用什么登录。
 *
 * ⭐ 按钮写明会去哪一家（Google）：点之前就该知道会被带去哪。⚠️ 加了别的上游，这里的字要跟着改。
 *   ⛔ 界面上不写「Akasha」：那是登录中转的内部名字，用户不认识。
 * ⭐ Google 是这一页唯一的实底按钮；用密码的在它下面，点了去下一页 —— 一屏只做一件事。
 * ⭐ 有没有「用密码」以接口为准；没开、或从没问到过时，只有 Google，⛔ 不能因为问不到而让人登不进来。
 * 登录着的人到不了这一页（proxy 直接送走）。
 */
export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ oidc_error?: string; return?: string }>;
}) {
  const sp = await searchParams;
  const t = await getTranslations("login");
  const returnTo = safeReturnPath(sp.return);
  const account = await getAccountAvailability();
  const password = account.state === "on" ? { label: t(account.options.registrationOpen ? "withPasswordOrRegister" : "withPassword") } : null;
  const oidcMessage = sp.oidc_error ? t(loginErrorKey(sp.oidc_error)) : null;

  return (
    // 弹窗：背后的应用外壳由 layout 垫（GuestShell）。⛔ 没有关闭按钮 —— 登录仍是必须的（用户裁定）
    <section role="dialog" aria-modal="true" aria-labelledby="login-title"
             className="w-full max-w-[440px] rounded-2xl bg-raise px-7 pb-7 pt-6 shadow-[0_24px_60px_-20px_rgba(0,0,0,0.35)]">
      <h1 id="login-title" className="text-[1.15rem] font-semibold">{t("modalTitle")}</h1>

      <div className="mt-6 flex items-center gap-3">
        <Image src={logo} alt="" width={40} height={40} priority />
        <div>
          <p className="display text-[1.15rem] leading-tight">Melete</p>
          <p className="text-[0.72rem] text-muted">{t("tagline")}</p>
        </div>
      </div>

      {/* 产品理念只在这里出现：登录后的人不需要每天读一遍 */}
      <p className="mt-4 text-[0.82rem] leading-[1.85] text-muted">
        {t.rich("creed", { em: (c) => <em className="mark-em text-ink">{c}</em> })}
      </p>

      {oidcMessage && (
        <p className="mt-5 text-xs" style={{ color: "var(--color-warn)" }}>{oidcMessage}</p>
      )}
      {/* ⛔ 不用 <Link>：它一出现就会预取，而这个地址一访问就开始一次第三方登录、占一次频率额度，还会跳到别的源被浏览器拦下 */}
      <a
        href={`/auth/akasha?return=${encodeURIComponent(returnTo)}`}
        className="mt-6 inline-flex w-full items-center justify-center gap-2 rounded-lg py-3 text-[0.92rem] font-semibold transition-opacity hover:opacity-90"
        style={{ background: "var(--color-accent)", color: "var(--color-accent-fg)" }}
      >
        {password ? <GoogleMark /> : <KeyRound size={15} />}
        {t("thirdParty")}
      </a>
      {password && <div className="mt-3"><ButtonLink href={authPages.password(returnTo)} kind="outline">{password.label}</ButtonLink></div>}
      <p className="mt-3 text-center text-[0.74rem] text-muted">{t("autoRegister")}</p>

      <p className="mt-6 border-t border-line pt-4 text-center text-[0.72rem] leading-relaxed text-muted">
        {t("copyright")}
      </p>
      <FreshOnReturn />
    </section>
  );
}
