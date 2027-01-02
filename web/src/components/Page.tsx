/**
 * 没有封面的页面的版面：大标题（右侧可放操作）+ 内容，直接放在页面底上，宽度收在读得舒服的范围里。
 * ⛔ 不带返回：从哪儿都能进来的页写死一个去处，就是在冒充「浏览器后退」。
 */
export function Page({ title, actions, children }: { title: React.ReactNode; actions?: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="max-w-[1000px]">
      <header className="mb-5 flex items-center gap-2 md:mb-6">
        <h1 className="min-w-0 flex-1 text-[1.875rem] font-black leading-[1.2] tracking-[-.02em] md:text-[2.5rem]">{title}</h1>
        {actions}
      </header>
      {children}
    </div>
  );
}

/** 页面里的一节：标题（旁边可放小字）+ 内容。 */
export function Section({ title, side, children }: { title: React.ReactNode; side?: React.ReactNode; children: React.ReactNode }) {
  return (
    <section className="home-section">
      <div className="section-head"><h2>{title}</h2>{side && <small className="num">{side}</small>}</div>
      {children}
    </section>
  );
}
