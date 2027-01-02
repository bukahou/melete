import Link from "next/link";
import { ChevronLeft } from "lucide-react";

/**
 * 登录、注册、找回、设定密码共用的一块：返回、大标题、一句话、内容。背后的封面墙由 layout 画（Gate）。
 * back：去上一层（登录）。concealed：只占着位置，还不知道该画哪一张时用。
 */
export function AuthCard({ title, sub, back, concealed = false, children }: {
  title: React.ReactNode;
  sub?: React.ReactNode;
  back?: { href: string; label: string };
  concealed?: boolean;
  children: React.ReactNode;
}) {
  return (
    <section aria-labelledby="auth-title" className={`gate-card ${concealed ? "*:invisible" : ""}`}>
      {back && <Link href={back.href} className="scene-back"><ChevronLeft size={16} aria-hidden />{back.label}</Link>}
      <h1 id="auth-title">{title}</h1>
      {sub && <p className="gate-sub">{sub}</p>}
      <div className="gate-body">{children}</div>
    </section>
  );
}
