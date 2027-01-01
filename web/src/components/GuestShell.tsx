import type { CSSProperties } from "react";
import { getTranslations } from "next-intl/server";
import { squarify } from "@/lib/treemap";
import { SIDE_NAV } from "./frame/navigation";
import { ExamRuler } from "./home/ExamRuler";

/** 画里那张地图的格子大小：只求有大有小，与任何题库无关。 */
const BLOCKS = squarify([14, 9, 8, 6, 6, 5, 4, 4, 3, 3, 2, 2, 2, 1, 1, 1], { x: 0, y: 0, w: 100, h: 100 });

/**
 * 未登录时垫在登录弹窗背后的画：侧栏 + 首页的骨架，没有任何数字。
 *
 * 整块 inert + aria-hidden：点不动、键盘进不去、读屏跳过。
 * ⛔ 不取任何数据：登录前不碰接口，也就不存在「没登录看到了什么」的问题。
 */
export async function GuestShell() {
  const [t, nav] = await Promise.all([getTranslations("home"), getTranslations("nav")]);
  return (
    <div className="frame pointer-events-none select-none" aria-hidden inert>
      <aside className="side">
        <span className="brand">Melete</span>
        <span className="side-nav mt-9">
          {SIDE_NAV.map(({ key, icon: Icon }) => <a key={key}><Icon size={18} strokeWidth={1.7} />{nav(key)}</a>)}
        </span>
      </aside>
      <div className="frame-main">
        <div className="mobile-bar"><span className="brand">Melete</span></div>
        <div className="h-[86px]" />
        <ExamRuler t={t} />
        <h2 className="section-title mb-3">{t("map")}</h2>
        <div className="relative h-[570px]">
          {BLOCKS.map((b, i) => (
            <i key={i} className="level-0 absolute rounded-sm"
               style={{ left: `${b.x}%`, top: `${b.y}%`, width: `calc(${b.w}% - 2px)`, height: `calc(${b.h}% - 2px)` } as CSSProperties} />
          ))}
        </div>
      </div>
    </div>
  );
}
