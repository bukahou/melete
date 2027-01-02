"use client";

import Image from "next/image";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { Search } from "lucide-react";
import { useTranslations } from "next-intl";
import logo from "@/app/icon.svg";
import { UserAvatar } from "@/components/UserAvatar";
import type { Theme } from "@/lib/theme";
import { BankSwitch, type FrameBank } from "./BankSwitch";
import { GLOSSARY, MINE, SIDE_NAV, TAB_NAV, currentNav, isQuizPath } from "./navigation";
import { TermSearch } from "./TermSearch";
import { ThemeSwitch } from "./ThemeSwitch";

export type FrameUser = { name: string; avatarUrl?: string | null };

/**
 * 登录之后的外框：电脑是左侧栏 + 顶栏，手机是顶栏 + 底部悬浮的标签栏；内容放在 children。
 *
 * 客户端组件：当前项与「要不要画外框」都看路径，而页内跳转时最外层的 layout 不会重画，路径只有这里拿得到。
 */
export function AppFrame({ banks, bank, user, theme, children }: {
  /** 看得到的题库 */
  banks: FrameBank[];
  /** 正在学的那个；还没选过时没有 */
  bank?: string;
  /** 取不到资料时没有：只少一个名字，⛔ 不影响页面 */
  user?: FrameUser;
  theme: Theme;
  children: React.ReactNode;
}) {
  const t = useTranslations("nav");
  const path = usePathname() ?? "/";
  const scrolled = useScrolled();
  if (isQuizPath(path)) return <main>{children}</main>;

  const mine = user?.name ?? t("mine");
  const here = currentNav(path);
  const avatar = <UserAvatar name={mine} url={user?.avatarUrl} size={32} />;
  return (
    <div className="frame">
      <aside className="side">
        <Link href="/" className="brand"><Image src={logo} alt="" width={30} height={30} priority unoptimized /><span>Melete</span></Link>
        <BankSwitch banks={banks} current={bank} />
        <nav className="side-nav" aria-label={t("main")}>
          {SIDE_NAV.map(({ key, icon: Icon, href, current }) => (
            <Link key={key} href={href(bank)} title={t(key)} aria-current={current(path) ? "page" : undefined}>
              <Icon size={18} strokeWidth={1.8} aria-hidden /><span>{t(key)}</span>
            </Link>
          ))}
        </nav>
        <div className="side-foot">
          <ThemeSwitch theme={theme} />
          <Link href={MINE.href()} className="side-me" title={t("mineSub")} aria-current={MINE.current(path) ? "page" : undefined}>
            {avatar}<span className="min-w-0"><span className="block truncate">{mine}</span><small>{t("mineSub")}</small></span>
          </Link>
        </div>
      </aside>

      <header className="topbar" data-scrolled={scrolled || undefined}>
        {/* 只是提示在哪一块，页面自己有标题 */}
        <span className="topbar-title" aria-hidden>{here && t(here.key)}</span>
        {bank && <TermSearch bank={bank} />}
        <BankSwitch banks={banks} current={bank} />
      </header>

      <main className="frame-main">{children}</main>

      <nav className="tabs" aria-label={t("main")}>
        <div>
          {TAB_NAV.map(({ key, icon: Icon, href, current }) => (
            <Link key={key} href={href(bank)} aria-current={current(path) ? "page" : undefined}>
              <Icon size={22} strokeWidth={1.8} aria-hidden />{key === "history" ? t("historyShort") : t(key)}
            </Link>
          ))}
        </div>
        <Link href={GLOSSARY.href(bank)} aria-label={t("findTerm")}><Search size={22} strokeWidth={1.8} aria-hidden /></Link>
      </nav>
    </div>
  );
}

/** 页面离开顶端没有：离开了顶栏才要一层底，不然会和滚过来的字叠在一起。 */
function useScrolled(): boolean {
  const [scrolled, setScrolled] = useState(false);
  useEffect(() => {
    const read = () => setScrolled(window.scrollY > 24);
    read();
    window.addEventListener("scroll", read, { passive: true });
    return () => window.removeEventListener("scroll", read);
  }, []);
  return scrolled;
}
