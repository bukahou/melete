import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { useTranslations } from "next-intl";

export type Crumb = { href?: string; label: string };

/**
 * 普通页面的版面：大标题（可带返回与右侧的操作）+ 内容，直接放在页面底上。
 * 首页与做题页有自己的版面，不用它；外面的侧栏与留白由 AppFrame 画。
 *
 * back：返回箭头去哪。缺省取面包屑里最后一个能点的（父页）；侧栏直达的顶级页没有面包屑，也就没有返回。
 *   false = 不要返回箭头 —— 从哪儿都能进来的页写死一个去处，就是在冒充「浏览器后退」。
 * width：内容列多宽 —— read = 阅读宽度（表单）；wide = 宽（题目）；full = 占满（一行一题的列表）。
 * 手机上面包屑收起，返回箭头就够了。
 */
export function Page({ title, crumbs, back, sub, actions, width = "read", children }: {
  title: React.ReactNode;
  crumbs?: Crumb[];
  back?: string | false;
  sub?: React.ReactNode;
  actions?: React.ReactNode;
  width?: "read" | "wide" | "full";
  children: React.ReactNode;
}) {
  const t = useTranslations("common");
  const backHref = back === false ? undefined : back ?? crumbs?.filter((c) => c.href).at(-1)?.href;
  return (
    <div className={{ read: "max-w-3xl", wide: "max-w-[1000px]", full: undefined }[width]}>
      {crumbs && <Crumbs items={crumbs} />}
      <header className="mb-5 flex items-center gap-2 md:mb-6">
        {backHref && (
          <Link href={backHref} aria-label={t("back")}
                className="-ml-2.5 grid size-11 shrink-0 place-items-center rounded-full text-muted transition-colors hover:bg-sel hover:text-ink">
            <ArrowLeft size={20} />
          </Link>
        )}
        <h1 className="min-w-0 flex-1 text-[1.875rem] font-black leading-[1.2] tracking-[-.02em] md:text-[2.5rem]">{title}</h1>
        {actions}
      </header>
      {sub && <p className="-mt-3 mb-6 text-muted">{sub}</p>}
      {children}
    </div>
  );
}

function Crumbs({ items }: { items: Crumb[] }) {
  return (
    <nav className="mb-3 hidden items-center gap-2 text-[0.84rem] text-muted md:flex">
      {items.map((c, i) => (
        <span key={i} className="flex items-center gap-2">
          {i > 0 && <span className="opacity-50" aria-hidden>›</span>}
          {c.href ? <Link href={c.href} className="hover:text-ink">{c.label}</Link> : <span>{c.label}</span>}
        </span>
      ))}
    </nav>
  );
}

/**
 * 页面里的一节：白底一条标题（右侧可放小字或操作）+ 内容。
 * 相邻的两节之间自动留白；节内的行用细线分开（与 EntryRow 同一套）。
 */
export function Section({ id, title, side, icon, children }: {
  id?: string; title: React.ReactNode; side?: React.ReactNode; icon?: React.ReactNode; children: React.ReactNode;
}) {
  return (
    <section id={id} className="scroll-mt-6 [&+&]:mt-8">
      <div className="band flex items-center gap-2.5">
        {icon && <span className="shrink-0 text-muted">{icon}</span>}
        <h2 className="min-w-0 flex-1 truncate">{title}</h2>
        {side && <span className="shrink-0 text-[0.75rem] font-normal text-muted">{side}</span>}
      </div>
      {children}
    </section>
  );
}
