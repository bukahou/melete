import Link from "next/link";
import { ChevronRight, Search, Settings2 } from "lucide-react";
import { getBank, resolveStudyBank, getMyProgress, getMyResume, listBanks, type Progress } from "@/lib/api";
import { tagTypeLabel } from "@/lib/claims";
import { BankList } from "@/components/home/BankList";
import { CardChevron, CardPair, CardTitle, DrillTiles, Figure, FigurePair, HOME_CARD, HomeFrame } from "@/components/home/HomeParts";
import { PassEstimate, type HomeT } from "@/components/home/PassEstimate";
import { ResumePill } from "@/components/home/ResumePill";
import { getLocale, getTranslations } from "next-intl/server";

export const revalidate = 0;

/**
 * 首页 = 当前题库的仪表盘（P9）。布局与 iOS 首页一致：同样的卡片、同样的顺序、同样的字。
 *
 *   ┌ 检索框（术语）─────────────────────────────────┐
 *   ├ 学习履历 ─────────────┬ 合格判定 ─────────────┤  窄屏上下堆叠
 *   ├ 过去问演练：历年/分组 · 按考纲域 · 自选 · 随机 ┤  窄屏 2×2
 *   ├ 题库一览：一行一个 ────────────────────────────┤
 *   └──────────────────────────────── 继续上次 ──────┘  悬浮，有记录才出现
 *
 * 层级规则仍然成立（globals.css 头注）：卡片无边框；只有「能点」的按钮带强调色描边；实底只有「继续上次」一处。
 * 首页只有一个百分比（合格判定的预计正确率）：学习履历只记做了多少题 —— 两个算法不同的百分比放在一起会互相矛盾。
 * 当前题库由后端定（GET /me/bank），⛔ 前端不自己猜 —— iOS 与网页必须看到同一个。
 */

/** 学习履历：近 N 天做题与总解答数。点进去看按领域的展开。 */
function History({ t, progress }: { t: HomeT; progress: Progress }) {
  const { recent, attemptCount } = progress;
  return (
    <Link href="/history" className={`${HOME_CARD} group flex flex-col`}>
      <CardTitle side={<CardChevron />}>{t("historyTitle")}</CardTitle>
      <FigurePair>
        <Figure label={t("historyRecent", { days: recent.windowDays })} value={recent.attemptCount} unit={t("historyRecentUnit")} />
        <Figure label={t("historyTotal")} value={attemptCount} />
      </FigurePair>
    </Link>
  );
}

/** 合格判定：内容见 PassEstimate。 */
function PassCheck({ t, progress, examQuestions }: { t: HomeT; progress: Progress; examQuestions?: number }) {
  return (
    <Link href="/history" className={`${HOME_CARD} group block`}>
      <CardTitle side={<CardChevron />}>{t("passTitle")}</CardTitle>
      <PassEstimate t={t} estimate={progress.estimate} passGrade={progress.passGrade} examQuestions={examQuestions} />
    </Link>
  );
}

/**
 * 顶部检索框（P9 #5：只搜术语）—— 直接输入，回车即进用语集并带上检索词（那里是本地即时检索）。
 * 普通 GET 表单：⛔ 不在首页引入客户端状态，首页只负责把人送到对的地方。
 */
function SearchBox({ t, slug }: { t: HomeT; slug: string }) {
  return (
    <form action={`/banks/${slug}/glossary`} method="GET"
          className="flex items-center gap-3 rounded-full border border-accent-ink bg-tile px-[1.1rem] py-3 text-muted focus-within:ring-[3px] focus-within:ring-accent-soft">
      <Search size={16} className="shrink-0" />
      <input name="q" placeholder={t("searchPlaceholder")} aria-label={t("searchPlaceholder")}
             className="min-w-0 flex-1 bg-transparent text-[0.92rem] text-ink outline-none placeholder:text-muted" />
      <button type="submit" aria-label={t("searchGo")} className="shrink-0 hover:text-accent-ink"><ChevronRight size={14} /></button>
    </form>
  );
}

/** 还没有当前题库（新用户）：引导去设置选（P9 #14）。 */
function NoBank({ t }: { t: HomeT }) {
  return (
    <div className="mx-auto max-w-xl pt-16">
      <div className="card px-8 py-10 text-center">
        <h1 className="display text-[1.4rem]">{t("noBankTitle")}</h1>
        <p className="mt-4 text-[0.92rem] leading-relaxed text-muted">{t("noBankBody")}</p>
        <Link href="/settings#bank"
              className="mt-8 inline-flex items-center gap-2 rounded-xl px-5 py-2.5 text-[0.9rem] font-semibold"
              style={{ background: "var(--color-accent)", color: "var(--color-accent-fg)" }}>
          <Settings2 size={14} />{t("noBankGo")}
        </Link>
      </div>
    </div>
  );
}

export default async function HomePage() {
  const [t, locale, slugOrNone] = await Promise.all([getTranslations("dash"), getLocale(), resolveStudyBank()]);
  // 没有当前题库（新用户 / 被降级后原来的题库看不到了）：看得到的题库只有一个就直接用它 ——
  // App Store 来的陌生人注册完打开就该是公开题库（P9 #27），⛔ 不该先被要求「去设置选」。
  // 看得到多个时仍按 #14 引导去选。
  if (!slugOrNone) return <HomeFrame><NoBank t={t} /></HomeFrame>;
  const slug = slugOrNone;
  const [bank, progress, resume, banks] = await Promise.all([
    getBank(slug), getMyProgress(slug), getMyResume(slug), listBanks(),
  ]);
  // 题库一览里别的题库只写总题数 ⇒ 只取题库资料（可缓存），⛔ 不为它们各算一遍我的进度
  const rows = await Promise.all(banks.map(async (b) => ({
    slug: b.slug, name: b.name, isPrivate: b.visibility === "private",
    questionCount: (b.slug === slug ? bank : await getBank(b.slug)).stats.questionCount,
    seenCount: b.slug === slug ? progress.seenCount : undefined,
  })));
  const cursor = resume.cursor;

  return (
    <HomeFrame floating={cursor && <ResumePill t={t} slug={slug} cursor={cursor} />}>
      <SearchBox t={t} slug={slug} />
      <CardPair>
        <History t={t} progress={progress} />
        <PassCheck t={t} progress={progress} examQuestions={bank.meta.examQuestions} />
      </CardPair>
      <section className={HOME_CARD}>
        <CardTitle side={slug.toUpperCase().replace(/^AWS-/, "")}>{t("drillTitle")}</CardTitle>
        <DrillTiles t={t} domain={tagTypeLabel(bank.meta, "domain", locale)} base={`/banks/${slug}/practice`} />
      </section>
      <BankList t={t} banks={rows} current={slug} />
    </HomeFrame>
  );
}
