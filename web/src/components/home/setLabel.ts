import type { OpenSet } from "@/lib/claims";
import { describeContext, type LabelKit } from "@/lib/drillLabel";

export type SetLabelKit = Omit<LabelKit, "tags" | "term" | "lesson">;

/** 一组做到一半的题叫什么，说法与做题页顶上相同；里面提到的考点接口已经一起给了。 */
export const setLabel = (set: OpenSet, kit: SetLabelKit) => describeContext(set.context, { ...kit, tags: set.tags, term: set.termName, lesson: set.lessonTitle });
