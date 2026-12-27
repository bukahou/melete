import Link from "next/link";
import { CalendarRange, ChevronRight, Layers, Shuffle, SlidersHorizontal } from "lucide-react";
import type { HomeT } from "./PassEstimate";

/**
 * 首页的骨架部件。首页（app/page.tsx）与登录页背后的外壳（GuestShell）用的是同一套 ——
 * 尺寸、断点只写在这里，⛔ 不在两边各写一份。
 *
 * 断点看【内容区】的宽度（容器查询），不看窗口：侧栏占掉 84px，按窗口算会在中间宽度上挤成一团。
 */

/** 首页外框：浅青底上直接放卡片，⛔ 不用 Page 的顶栏 + 纸。floating 是悬浮在右下角的东西（继续上次）。 */
export function HomeFrame({ children, floating }: { children: React.ReactNode; floating?: React.ReactNode }) {
  return (
    <div className="flex flex-1 flex-col px-4 pb-24 pt-6 md:px-8 md:pb-7 md:pt-[38px]">
      <div className="@container mx-auto w-full max-w-[1176px]">
        <div className="grid gap-3.5">{children}</div>
      </div>
      {floating && (
        // ⭐ sticky 而不是 fixed：滚动时一直停在右下角，滚到底就落在最后一张卡的下方，不压住它的内容；
        //   右边缘也自然与卡片对齐，不用知道侧栏多宽。手机上停在底部标签栏上方。
        <div className="pointer-events-none sticky bottom-[calc(env(safe-area-inset-bottom)+4.9rem)] z-10 mx-auto mt-auto flex w-full max-w-[1176px] justify-end pt-3.5 md:bottom-7">
          {floating}
        </div>
      )}
    </div>
  );
}

/** 学习履历与合格判定：内容区够宽时并排，否则上下堆叠。 */
export function CardPair({ children }: { children: React.ReactNode }) {
  return <div className="grid gap-3.5 @min-[700px]:grid-cols-2">{children}</div>;
}

/** 首页卡片的底与内边距。 */
export const HOME_CARD = "card p-4 @min-[700px]:px-5";

/** 卡片标题：粗体 + 一条拖到右边的细线。 */
export function CardTitle({ children, side }: { children: React.ReactNode; side?: React.ReactNode }) {
  return (
    <div className="mb-3 flex items-center gap-3">
      <h2 className="shrink-0 text-[0.95rem] font-semibold">{children}</h2>
      <span className="h-px flex-1 bg-line" />
      {side && <span className="shrink-0 text-[0.78rem] text-muted">{side}</span>}
    </div>
  );
}

/** 整张卡片可点时标题右边的箭头。 */
export function CardChevron() {
  return <ChevronRight size={15} className="transition-colors group-hover:text-accent-ink" />;
}

/** 一个统计数：小标签在上，强调色数字 + 小单位。 */
export function Figure({ label, value, unit }: { label: string; value: React.ReactNode; unit?: string }) {
  return (
    <div className="text-center">
      <div className="text-[0.78rem] text-muted">{label}</div>
      <div className="mt-1 text-[1.9rem] font-medium leading-tight text-accent-ink tabular-nums">
        {value}
        {unit && <small className="ml-1 text-[0.8rem] font-normal text-muted">{unit}</small>}
      </div>
    </div>
  );
}

/** 学习履历的两个数：近 N 天做了多少题、总解答数（都含重做）。⛔ 不放正确率 —— 首页只留合格判定那一个百分比。 */
export function HistoryFigures({ t, recent, total }: {
  t: HomeT; recent: { label: string; value: React.ReactNode; unit?: string }; total: React.ReactNode;
}) {
  return (
    <div className="my-auto grid grid-cols-2 gap-4">
      <Figure {...recent} />
      <Figure label={t("historyTotal")} value={total} />
    </div>
  );
}

/** 过去问演练的四个入口：窄屏 2×2，内容区够宽时一排四个。base 缺省 = 只是画（登录页背后的外壳）。 */
export function DrillTiles({ t, domain, base }: { t: HomeT; domain: string; base?: string }) {
  const entries = [
    { path: "year", icon: CalendarRange, ico: "ico-teal", title: t("drillYear") },
    { path: "domain", icon: Layers, ico: "ico-amber", title: t("drillDomain", { domain }) },
    { path: "pick", icon: SlidersHorizontal, ico: "ico-violet", title: t("drillPick") },
    { path: "random", icon: Shuffle, ico: "ico-rose", title: t("drillRandom") },
  ];
  const tile = "tile flex min-h-[3.75rem] items-center gap-2.5 p-2.5";
  return (
    <div className="grid grid-cols-2 gap-2.5 @min-[700px]:grid-cols-4">
      {entries.map((e) => {
        const body = (
          <>
            <span className={`ico ${e.ico} h-8 w-8 shrink-0`}><e.icon size={17} /></span>
            {/* 窄屏上日文要折行：按词折（年度別・／グループ別），⛔ 不从片假名中间断开。不支持的浏览器照常折 */}
            <span className="min-w-0 flex-1 text-[0.84rem] font-medium leading-snug text-ink [word-break:auto-phrase]">{e.title}</span>
            <ChevronRight size={13} className="shrink-0" />
          </>
        );
        return base
          ? <Link key={e.path} href={`${base}/${e.path}`} className={tile}>{body}</Link>
          : <div key={e.path} className={tile}>{body}</div>;
      })}
    </div>
  );
}
