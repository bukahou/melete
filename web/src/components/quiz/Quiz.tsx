"use client";

import { useEffect, useRef, useState } from "react";
import { ChevronDown } from "lucide-react";
import { useTranslations } from "next-intl";
import type { AnswerClaim, Choice, DrillContext, QuestionCurrency, QuestionLesson, QuestionTerm, Reference } from "@/lib/claims";
import { hasDisagreement } from "@/lib/claims";
import { isTyping } from "@/lib/keyboard";
import { quizActions, type QuizNav } from "@/lib/quiz/actions";
import { keyRange, quizKey } from "@/lib/quiz/keys";
import type { Round } from "@/lib/round";
import { RenamedQuestionNotice, RetiredQuestionNotice } from "../currency/QuestionNotice";
import { OptionPicker, OptionReview } from "./Options";
import { QuestionLessons, QuestionTerms, TopicChips, type TopicLink } from "./QuestionMentions";
import { QuizDock, type QuizProgress } from "./QuizDock";
import { QuizFrame } from "./QuizFrame";
import { RoundPanel } from "./RoundPanel";
import { SaveNotice } from "./SaveNotice";
import { SayTable } from "./SayTable";
import { useRecordedAnswer } from "./useRecordedAnswer";
import { Verdict } from "./Verdict";

/**
 * 做一道题：作答 → 揭晓（此刻就记下来）→ 看为什么 → 下一题。
 *
 * ⛔ 每走一步都必须换 key（不只是换题：重做错题时下一步可能还是同一题）——
 *   不换的话 React 会接着用上一步的状态，表现就是「下一题默认选中了上一题的选项」。
 */
export function Quiz({ slug, question, context, nav, exit, progress, round, bookmark, explanation, dispute, notice, externalNo }: {
  slug: string;
  question: {
    id: number; lang?: string; stem: string; choices: Choice[]; pickCount: number; claims: AnswerClaim[]; reference: Reference | null;
    terms: QuestionTerm[]; topics: TopicLink[]; lessons?: QuestionLesson[]; currency?: QuestionCurrency;
  };
  /** 这道题是从哪个入口做的 —— 随作答记下来，首页的「继续上次」靠它 */
  context: DrillContext;
  nav: QuizNav;
  /** 退出去哪 */
  exit: string;
  progress: QuizProgress;
  /** 这一轮：做到哪、第几题；refresh 是记下作答之后去哪取新的数（会缩短的集合没有） */
  round: { state?: Round; index: number; done: number; left: number; refresh?: string };
  bookmark?: React.ReactNode;
  /** 完整解析、AI 为什么不同意：服务端画好的内容。没有就不给看的按钮 */
  explanation?: React.ReactNode;
  dispute?: React.ReactNode;
  /** 题目上方的说明（没有译文等） */
  notice?: React.ReactNode;
  externalNo: number;
}) {
  const t = useTranslations("quiz");
  const { choices, pickCount, reference, claims } = question;
  const [picked, setPicked] = useState<string[]>([]);
  const [confirmed, setConfirmed] = useState(false);
  const [open, setOpen] = useState(false);

  // 单选点下去就是提交，⛔ 不另设「看答案」：每题多点一下，在反复做题时是实打实的打断。
  // 多选选够了也可能想换一项，所以要确认一次；揭晓之后就锁住，改不了了。
  const ready = picked.length === pickCount;
  const revealed = pickCount === 1 ? ready : confirmed;
  const chosen = picked.join("");
  const answer = useRecordedAnswer({ questionId: question.id, chosen, revealed, context });

  const correct = reference ? chosen === reference.answer : undefined;
  const state = useRound(round, answer.save === "saved", correct);
  const actions = quizActions({ nav, save: answer.save, revealed, pickCount, picked: picked.length, correct });

  function pick(label: string) {
    if (revealed) return;
    setPicked((now) => {
      if (pickCount === 1) return [label];
      if (now.includes(label)) return now.filter((l) => l !== label);
      return now.length < pickCount ? [...now, label].sort() : now;
    });
  }

  // 揭晓后回到最上面：对错写在题目上方，手机上点选项时它在屏幕外
  useEffect(() => { if (revealed) window.scrollTo(0, 0); }, [revealed]);

  // 正在记的时候按了 Enter：记上就走，⛔ 不丢掉这一下
  const advanceWhenSaved = useRef(false);
  const advance = () => document.querySelector<HTMLAnchorElement>("[data-advance]")?.click();
  useEffect(() => { if (answer.save === "saved" && advanceWhenSaved.current) advance(); }, [answer.save]);

  // 每次渲染都重新挂：处理函数要看到最新的状态
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target instanceof Element ? e.target : null;
      const focus = isTyping(el) ? "typing" : el?.closest("[data-option]") ? "option" : el?.closest("a, button") ? "control" : "page";
      const action = quizKey(
        { key: e.key, modified: e.ctrlKey || e.altKey || e.metaKey, repeat: e.repeat, focus },
        { phase: revealed ? "revealed" : "picking", labels: choices.map((c) => c.label), canConfirm: pickCount > 1 && ready },
      );
      if (!action) return;
      e.preventDefault();
      if (action === "confirm") setConfirmed(true);
      else if (action !== "next") pick(action.pick);
      else if (answer.save === "saving") advanceWhenSaved.current = true;
      else advance();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  });

  return (
    // ⛔ 考点与颜色揭晓后才给：作答前写出来等于提示答案。做的本来就是这个考点时，颜色一直是它的
    <QuizFrame exit={exit} hue={progress.cover?.hue ?? (revealed ? question.topics[0]?.cover?.hue : undefined)}
               top={<><nav className="quiz-chips" aria-label={t("topics")} hidden={!revealed || question.topics.length === 0}>{revealed && <TopicChips topics={question.topics} />}</nav>{bookmark}</>}>
      <div className="quiz">
        <article className="min-w-0">
          <Verdict revealed={revealed} pickCount={pickCount} chosen={chosen} reference={reference} disputed={hasDisagreement(claims)} />
          <SaveNotice save={answer.save} retry={answer.retry} />
          <RetiredQuestionNotice slug={slug} items={question.currency?.retired ?? []} revealed={revealed} />
          {notice}
          <p className="stem" lang={question.lang}>{question.stem}</p>
          {revealed
            ? <OptionReview choices={choices} lang={question.lang} answer={reference?.answer} picked={chosen} />
            : <OptionPicker choices={choices} lang={question.lang} picked={picked} onPick={pick} />}
          {revealed && <QuestionLessons slug={slug} lessons={question.lessons ?? []} />}
          {revealed && <RenamedQuestionNotice items={question.currency?.renamed ?? []} />}
          {revealed && (explanation ? (
            <>
              <button type="button" className="btn-quiet mt-6" aria-expanded={open} onClick={() => setOpen(!open)}>
                {t(open ? "hideExplanation" : "showExplanation")}<ChevronDown size={16} className={open ? "rotate-180" : ""} aria-hidden />
              </button>
              {open && <div className="explanation">{explanation}</div>}
            </>
          ) : <p className="mt-5 text-[0.84rem] text-muted">{t("noExplanation")}</p>)}
        </article>
        <aside className="quiz-rail">
          {revealed && (
            <>
              <SayTable claims={claims} choices={choices}>{dispute}</SayTable>
              <QuestionTerms slug={slug} terms={question.terms} />
            </>
          )}
          <RoundPanel label={progress.label} round={state} index={round.index} done={round.done} left={round.left} />
          <p className="num px-1 text-[0.84rem] text-muted">{t("externalNo", { no: externalNo })}</p>
        </aside>
      </div>
      <QuizDock progress={progress} actions={actions} prevHref={nav.prevHref} onConfirm={() => setConfirmed(true)}
                keys={revealed ? undefined : keyRange(choices.map((c) => c.label))} />
    </QuizFrame>
  );
}

/**
 * 「这一轮」的数。答完先把这一格点亮（对错这里已经知道），合计等接口算好的那一份，⛔ 不在这里加一。
 * 取不到新的数就留着旧的：它只是个进度，⛔ 不为它打断做题。
 */
function useRound(
  { state, index, refresh }: { state?: Round; index: number; refresh?: string }, saved: boolean, correct: boolean | undefined,
): Round | undefined {
  const [fresh, setFresh] = useState<Round>();
  useEffect(() => {
    if (!saved || !refresh) return;
    const ctl = new AbortController();
    fetch(refresh, { signal: ctl.signal })
      .then((r) => (r.ok ? r.json() : null))
      .then((r: Round | null) => { if (r) setFresh(r); })
      .catch(() => undefined);
    return () => ctl.abort();
  }, [saved, refresh]);
  if (fresh) return fresh;
  if (!saved || correct == null || !state?.cells) return state;
  return { ...state, cells: state.cells.map((last, i) => (i === index ? correct : last)) };
}
