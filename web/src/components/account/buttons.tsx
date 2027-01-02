import Link from "next/link";

type Kind = "solid" | "outline" | "danger";
type Size = "block" | "small";

/**
 * 账号与管理这几页的按钮。solid = 这一屏最该点的那一个（⛔ 最多一个），其余 outline；
 * danger = 会让别人马上用不了的（作废密码、退出设备）。block = 占满一行，small = 放在行里。
 */
const look = (kind: Kind, size: Size) =>
  `${{ solid: "btn", outline: "btn-quiet", danger: "btn-quiet btn-danger" }[kind]} ${{ block: "btn-block", small: "btn-small" }[size]}`;

export function Button({ kind = "solid", size = "block", ...props }: { kind?: Kind; size?: Size } & Omit<React.ComponentProps<"button">, "className">) {
  return <button type="button" {...props} className={look(kind, size)} />;
}

/**
 * hard：整页重新打开。登录状态刚变过时要用它 —— 应用外壳（侧栏、头像）由最外层的 layout 按登录状态画，页内跳转不会重画它。
 * ⛔ 一访问就有动作的地址（开始一次第三方登录）也要用它：<Link> 一出现就会预取。
 */
export function ButtonLink({ href, kind = "solid", size = "block", hard = false, children }: {
  href: string; kind?: Kind; size?: Size; hard?: boolean; children: React.ReactNode;
}) {
  const className = look(kind, size);
  return hard ? <a href={href} className={className}>{children}</a> : <Link href={href} className={className}>{children}</Link>;
}

/** 行里的文字链接式按钮。 */
export function TextButton(props: Omit<React.ComponentProps<"button">, "className">) {
  return <button type="button" {...props} className="shrink-0 font-semibold text-mid underline underline-offset-4 hover:text-ink disabled:opacity-55" />;
}
