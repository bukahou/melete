import Link from "next/link";

type Kind = "solid" | "outline" | "danger";
type Size = "block" | "small";

/**
 * 登录这一族页面、「我的」里账号那一段与管理页的按钮。solid = 这一屏最该点的那一个（⛔ 最多一个），其余 outline；
 * danger = 会让别人马上用不了的（作废密码、退出设备）。
 * 触摸目标：整行的 46px，小的 38px。
 */
function look(kind: Kind, size: Size): string {
  const base = "inline-flex items-center justify-center gap-2 text-center font-semibold transition-opacity disabled:cursor-default disabled:opacity-55";
  const sizes = { block: "min-h-[46px] w-full rounded-[9px] px-4 py-2 text-[0.91rem]", small: "min-h-[38px] rounded-[9px] px-4 py-1.5 text-[0.85rem]" };
  const kinds = {
    solid: "bg-accent text-accent-fg enabled:hover:opacity-90 [a&]:hover:opacity-90",
    danger: "border border-warn bg-tile text-warn enabled:hover:bg-[color-mix(in_oklab,var(--color-warn)_8%,transparent)]",
    outline: "border border-line bg-tile text-ink enabled:hover:bg-accent-soft [a&]:hover:bg-accent-soft",
  };
  return `${base} ${sizes[size]} ${kinds[kind]}`;
}

export function Button({ kind = "solid", size = "block", ...props }: { kind?: Kind; size?: Size } & Omit<React.ComponentProps<"button">, "className">) {
  return <button type="button" {...props} className={look(kind, size)} />;
}

/**
 * hard：整页重新打开。登录状态刚变过时要用它 —— 应用外壳（侧栏、头像）由最外层的 layout 按登录状态画，页内跳转不会重画它。
 */
export function ButtonLink({ href, kind = "solid", size = "block", hard = false, children }: {
  href: string; kind?: Kind; size?: Size; hard?: boolean; children: React.ReactNode;
}) {
  const className = look(kind, size);
  return hard ? <a href={href} className={className}>{children}</a> : <Link href={href} className={className}>{children}</Link>;
}

/** 行里的文字链接式按钮。 */
export function TextButton(props: Omit<React.ComponentProps<"button">, "className">) {
  return <button type="button" {...props} className="shrink-0 text-accent-ink underline-offset-2 hover:underline disabled:opacity-55" />;
}
