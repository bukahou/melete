import type { BankDetail, HomeHighlight, TopicCover } from "@/lib/claims";
import { drillHref, isShrinking, topicHref } from "@/lib/drillSpec";
import { setLabel, type SetLabelKit } from "./setLabel";
import { nameLang, type HomeT } from "./text";

/** 大图上的一项，文案与去处都已经定好，换的时候不用再算。 */
export type HeroSlide = {
  title: string;
  lang: string;
  eyebrow: string;
  /** 做到一半的那一组：前面带一个铜色的点 */
  resuming: boolean;
  facts: string[];
  rate?: string;
  /** 这个考点是什么，一句 */
  summary?: string;
  action: { href: string; label: string };
  topicHref?: string;
  cover?: TopicCover;
};

/** 接口挑好的几项 → 大图。挑哪几个、什么次序、从哪题开始都是接口定的，这里只配文案。 */
export function heroSlides(t: HomeT, bank: BankDetail, locale: string, highlights: readonly HomeHighlight[], kit: SetLabelKit): HeroSlide[] {
  return highlights.map((h) => {
    const { topic, set, context, offset } = h;
    const reason = t(`reason_${h.reason}`);
    return {
      title: topic?.name ?? (set ? setLabel(set, kit) : reason),
      lang: topic ? nameLang(topic.localized, locale, bank.locale) : locale,
      eyebrow: h.groupName ? t("eyebrow", { reason, group: h.groupName }) : reason,
      resuming: h.reason === "resume",
      rate: topic?.rate == null ? undefined : `${topic.rate}%`,
      facts: facts(t, h),
      summary: h.summary,
      action: { href: drillHref(bank.slug, context, { i: offset, via: "home" }), label: actionLabel(t, h) },
      topicHref: topic && topicHref(bank.slug, topic),
      cover: topic?.cover ?? set?.cover,
    };
  });
}

function facts(t: HomeT, { topic, set }: HomeHighlight): string[] {
  if (!topic) return set ? [setProgress(t, set.context, set.offset, set.total)] : [];
  if (topic.seenCount === 0) return [t("questions", { n: topic.questionCount }), t("notStarted")];
  return [t("seenOf", { seen: topic.seenCount, count: topic.questionCount })];
}

/** 做到哪了：会缩短的集合只剩「还剩几题」。 */
export function setProgress(t: HomeT, context: HomeHighlight["context"], offset: number, total: number): string {
  return isShrinking(context) ? t("remaining", { n: total }) : t("position", { n: offset + 1, total });
}

function actionLabel(t: HomeT, { context, offset, practiceCount, set }: HomeHighlight): string {
  if (set) return isShrinking(context) ? t("resumeRemaining", { n: set.total }) : t("resumeAt", { n: offset + 1 });
  if (context.status === "wrong") return t("redoWrong", { n: practiceCount ?? 0 });
  if (context.status === "unseen") return t("doUnseen");
  return t("fromFirst");
}
