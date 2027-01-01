import { getLocale, getTranslations } from "next-intl/server";
import type { BankDetail } from "@/lib/claims";
import { tagTypeLabel } from "@/lib/claims";
import { practiceHref } from "@/lib/drillSpec";
import { Segmented } from "../Segmented";

const WAYS = ["year", "domain", "pick", "random"] as const;

/** 练题：四种练法共用的页头 —— 标题、一句说明、切换。way 是现在这一种。 */
export async function PracticePage({ bank, way, sub, children }: {
  bank: BankDetail; way: (typeof WAYS)[number]; sub: string; children: React.ReactNode;
}) {
  const [t, locale] = await Promise.all([getTranslations("practice"), getLocale()]);
  const label = { year: t("wayYear"), domain: t("wayDomain", { domain: tagTypeLabel(bank.meta, "domain", locale) }), pick: t("wayPick"), random: t("wayRandom") };
  return (
    <>
      <header className="page-head">
        <div>
          <h1>{t("title")}</h1>
          <p>{sub}</p>
        </div>
        <Segmented page label={t("ways")} items={WAYS.map((w) => ({ href: practiceHref(bank.slug, w), label: label[w], current: w === way }))} />
      </header>
      {children}
    </>
  );
}
