import Image from "next/image";
import { useTranslations } from "next-intl";
import logo from "@/app/icon.svg";
import type { Locale } from "@/i18n/locales";
import { LanguageChoice } from "../LanguageChoice";
import { CoverArt } from "../cover/CoverArt";
import { GATE_COVERS } from "./gateCovers";

/**
 * 登录、注册、找回、设密码的外框：背后一面斜着的封面墙，字在墙淡出去的那一边。电脑上字在左边，手机上在下面。
 *
 * 墙只是装饰：读屏跳过，没有脚本时是一格格同色的底。
 * returnTo：眼下的地址。没有脚本时换语言要整页提交，换完回到这里。
 */
export function Gate({ locale, returnTo, children }: { locale: Locale; returnTo: string; children: React.ReactNode }) {
  const t = useTranslations("account");
  return (
    <div className="gate">
      <div className="gate-wall" aria-hidden>
        <div>{GATE_COVERS.map((cover) => <span key={cover.seed} className="poster"><CoverArt cover={cover} framing="poster" /></span>)}</div>
      </div>
      <div className="gate-column">
        <header className="gate-top">
          <span className="brand"><Image src={logo} alt="" width={30} height={30} priority unoptimized />Melete</span>
          <LanguageChoice current={locale} returnTo={returnTo} label={t("language")} />
        </header>
        <main>{children}</main>
      </div>
    </div>
  );
}
