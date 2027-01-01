import Link from "next/link";

/** 贴在底部的一条：左边说有几题，右边开始做。手机上让开底部标签栏。 */
export function StartDock({ href, label, children }: { href: string; label: string; children: React.ReactNode }) {
  return (
    <div className="start-dock">
      <span>{children}</span>
      <Link href={href} className="btn">{label}</Link>
    </div>
  );
}
