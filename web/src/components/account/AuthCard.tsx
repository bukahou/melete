import Link from "next/link";
import { ChevronLeft } from "lucide-react";

/**
 * 登录、注册、找回、设定密码的弹窗外框，与登录弹窗同一个（背后的应用外壳由 layout 垫）。
 * back：左上角的返回，去上一层（其他登录方式 / 登录）。concealed：只留外框，还不知道该画哪一张时用。
 */
export function AuthCard({ title, back, concealed = false, children }: {
  title: React.ReactNode;
  back?: { href: string; label: string };
  concealed?: boolean;
  children: React.ReactNode;
}) {
  return (
    <section role="dialog" aria-modal="true" aria-labelledby="auth-title"
             className={`w-full max-w-[440px] rounded-2xl bg-raise px-5 pb-7 pt-6 shadow-[0_24px_60px_-20px_rgba(0,0,0,0.35)] sm:px-7 ${concealed ? "*:invisible" : ""}`}>
      {back && (
        <Link href={back.href} className="-ml-1 mb-1.5 inline-flex min-h-6 items-center text-[0.82rem] text-mid hover:text-ink hover:underline">
          <ChevronLeft size={15} aria-hidden />{back.label}
        </Link>
      )}
      <h1 id="auth-title" className="text-[1.15rem] font-semibold leading-snug">{title}</h1>
      <div className="mt-4 grid grid-cols-[minmax(0,1fr)] gap-3.5">{children}</div>
    </section>
  );
}
