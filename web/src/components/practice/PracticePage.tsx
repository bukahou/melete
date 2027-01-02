import Link from "next/link";
import { getLocale, getTranslations } from "next-intl/server";
import { ChevronRight } from "lucide-react";
import { listTopics, summarizeQuestions } from "@/lib/api";
import type { BankDetail } from "@/lib/claims";
import { tagTypeLabel } from "@/lib/claims";
import { practiceHref, retiredHref, WAYS, type Way } from "@/lib/drillSpec";
import { hasSessions } from "@/lib/studyGroups";
import { PillNav } from "../PillNav";
import { SceneHead } from "../SceneHead";
import { doneSentence } from "./doneSentence";

/** 练题：几种练法共用的页头 —— 整个题库多少题、做到哪了、切换。way 是现在这一种。 */
export async function PracticePage({ bank, way, children }: { bank: BankDetail; way: Way; children: React.ReactNode }) {
  const [t, locale, all, { groups }] = await Promise.all([getTranslations("practice"), getLocale(), summarizeQuestions(bank.slug, {}), listTopics(bank.slug)]);
  const at = WAYS.indexOf(way);
  const retired = bank.stats.retiredCount ?? 0;
  const label: Record<Way, string> = {
    topic: t("wayTopic"), domain: tagTypeLabel(bank.meta, "domain", locale), year: t(hasSessions(bank) ? "wayYear" : "wayGroup"), random: t("wayRandom"), pick: t("wayPick"),
  };
  return (
    <>
      {/* 每个分页背后是一个大类的封面，⛔ 没有别的意思，只是不都一样 */}
      <SceneHead cover={groups[at % Math.max(1, groups.length)]?.cover} title={t("title")} count={t("questionTotal", { n: all.total })} sub={doneSentence(t, all)}>
        <PillNav page label={t("ways")} items={WAYS.map((w) => ({ href: practiceHref(bank.slug, w), label: label[w], current: w === way }))} />
      </SceneHead>
      {children}
      {retired > 0 && (
        <p className="retired-entry num">
          {t("retiredHint", { n: retired })}<Link href={retiredHref(bank.slug)} className="text-link">{t("retiredOpen")}<ChevronRight size={15} aria-hidden /></Link>
        </p>
      )}
    </>
  );
}
