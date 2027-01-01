"use client";

import Image from "next/image";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import logo from "@/app/icon.svg";
import { UserAvatar } from "@/components/UserAvatar";
import { BankSwitch, type FrameBank } from "./BankSwitch";
import { MINE, SIDE_NAV, TAB_NAV, isQuizPath } from "./navigation";
import { TermSearch } from "./TermSearch";

export type FrameUser = { name: string; avatarUrl?: string | null };

/**
 * 登录之后的外框：电脑是左侧栏，手机是顶上一条 + 底部标签栏；内容放在 children。
 *
 * 客户端组件：当前项与「要不要画外框」都看路径，而页内跳转时最外层的 layout 不会重画，路径只有这里拿得到。
 */
export function AppFrame({ banks, bank, user, children }: {
  /** 看得到的题库 */
  banks: FrameBank[];
  /** 正在学的那个；还没选过时没有 */
  bank?: string;
  /** 取不到资料时没有：只少一个名字，⛔ 不影响页面 */
  user?: FrameUser;
  children: React.ReactNode;
}) {
  const t = useTranslations("nav");
  const path = usePathname() ?? "/";
  if (isQuizPath(path)) return <main>{children}</main>;

  const mine = user?.name ?? t("mine");
  return (
    <div className="frame">
      <aside className="side">
        <Brand size={36} />
        <BankSwitch banks={banks} current={bank} />
        {bank && <TermSearch bank={bank} />}
        <nav className="side-nav" aria-label={t("main")}>
          {SIDE_NAV.map(({ key, icon: Icon, href, current }) => (
            <Link key={key} href={href(bank)} aria-current={current(path) ? "page" : undefined}>
              <Icon size={18} strokeWidth={1.7} aria-hidden />{t(key)}
            </Link>
          ))}
        </nav>
        <Link href={MINE.href()} className="side-me" aria-current={MINE.current(path) ? "page" : undefined}>
          <UserAvatar name={mine} url={user?.avatarUrl} size={30} />
          <span className="min-w-0 truncate">{mine}</span>
        </Link>
      </aside>

      <main className="frame-main">
        <div className="mobile-bar">
          <Brand size={30} />
          <BankSwitch banks={banks} current={bank} />
        </div>
        {children}
      </main>

      <nav className="tabs" aria-label={t("main")}>
        {TAB_NAV.map(({ key, icon: Icon, href, current }) => (
          <Link key={key} href={href(bank)} aria-current={current(path) ? "page" : undefined}>
            <Icon size={20} strokeWidth={1.7} aria-hidden />{key === "history" ? t("historyShort") : t(key)}
          </Link>
        ))}
      </nav>
    </div>
  );
}

function Brand({ size }: { size: number }) {
  return (
    <Link href="/" className="brand">
      <Image src={logo} alt="" width={size} height={size} priority unoptimized />Melete
    </Link>
  );
}
