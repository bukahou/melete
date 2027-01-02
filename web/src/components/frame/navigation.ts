import { Bookmark, BookOpen, ChartColumn, House, NotebookPen, UserRound } from "lucide-react";
import { allTopicsHref } from "@/lib/drillSpec";

/**
 * 主导航：有哪几项、去哪、在哪些页面算「当前」。侧栏与手机底栏共用。
 *
 * 「练题」指到正在学的题库，所以地址要等知道是哪个题库才拼得出来；还没选题库时去选。
 */
export type NavKey = "home" | "practice" | "history" | "glossary" | "bookmarks" | "mine";

type NavItem = {
  key: NavKey;
  icon: typeof House;
  href: (bank?: string) => string;
  current: (path: string) => boolean;
};

const PRACTICE = /^\/banks\/[^/]+\/(practice|topics)(\/|$)/;

const ITEMS: Record<NavKey, NavItem> = {
  home: { key: "home", icon: House, href: () => "/", current: (p) => p === "/" },
  // 几种练法、考点页、题目列表，和从那里点进来的单题页
  practice: { key: "practice", icon: NotebookPen, href: (b) => (b ? allTopicsHref(b) : "/settings#bank"), current: (p) => PRACTICE.test(p) || p.startsWith("/questions/") },
  history: { key: "history", icon: ChartColumn, href: () => "/history", current: (p) => p.startsWith("/history") || /^\/banks\/[^/]+$/.test(p) },
  glossary: { key: "glossary", icon: BookOpen, href: () => "/glossary", current: (p) => p.startsWith("/glossary") || /^\/banks\/[^/]+\/glossary(\/|$)/.test(p) },
  bookmarks: { key: "bookmarks", icon: Bookmark, href: () => "/bookmarks", current: (p) => p.startsWith("/bookmarks") },
  mine: { key: "mine", icon: UserRound, href: () => "/me", current: (p) => p.startsWith("/me") || p.startsWith("/settings") || p.startsWith("/admin") },
};

export const SIDE_NAV: NavItem[] = [ITEMS.home, ITEMS.practice, ITEMS.history, ITEMS.glossary, ITEMS.bookmarks];
/** 手机底栏放得下四个；用语集与书签从「我的」进。 */
export const TAB_NAV: NavItem[] = [ITEMS.home, ITEMS.practice, ITEMS.history, ITEMS.mine];
export const MINE: NavItem = ITEMS.mine;
/** 手机标签栏旁边那个圆按钮去的地方。 */
export const GLOSSARY: NavItem = ITEMS.glossary;

/** 这个路径属于哪一项；哪一项都不是时没有。 */
export const currentNav = (path: string) => Object.values(ITEMS).find((item) => item.current(path));

/** 做题页自带顶栏与底部操作条，不显示侧栏与底部标签栏。 */
export const isQuizPath = (path: string) => /^\/banks\/[^/]+\/drill$/.test(path);
