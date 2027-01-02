import { getTranslations } from "next-intl/server";
import { SIDE_NAV } from "./frame/navigation";

/**
 * 未登录时垫在登录弹窗背后的画：侧栏 + 首页的骨架，只有线框，没有任何数字。
 *
 * 整块 inert + aria-hidden：点不动、键盘进不去、读屏跳过。
 * ⛔ 不取任何数据：登录前不碰接口，也就不存在「没登录看到了什么」的问题。
 */
export async function GuestShell() {
  const nav = await getTranslations("nav");
  return (
    <div className="frame pointer-events-none select-none" aria-hidden inert>
      <aside className="side">
        <span className="brand">Melete</span>
        <span className="side-nav mt-9">
          {SIDE_NAV.map(({ key, icon: Icon }) => <a key={key}><Icon size={18} strokeWidth={1.8} /><span>{nav(key)}</span></a>)}
        </span>
      </aside>
      <div className="frame-main grid content-end gap-5">
        <div className="h-[34vh]" />
        <div className="grid grid-cols-2 gap-5"><i className="panel h-44" /><i className="panel h-44" /></div>
        <div className="flex gap-5 overflow-hidden">
          {Array.from({ length: 8 }, (_, i) => <i key={i} className="aspect-[2/3] w-40 shrink-0 rounded-xl border border-rule" />)}
        </div>
      </div>
    </div>
  );
}
