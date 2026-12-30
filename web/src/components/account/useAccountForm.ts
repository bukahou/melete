"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useLocale, useTranslations } from "next-intl";
import { AccountRequestError, postAccount, type AccountRoute } from "@/lib/accountClient";
import { PASSWORD_MISMATCH, explainFailure, passwordsDiffer, type AccountFlow, type Explanation, type FieldName, type Line } from "@/lib/accountFailure";
import { leaveForSignIn, messageWhenSignedOut } from "./signInMessage";

/** true = 就要离开这一页了，按钮保持「提交中」直到页面换走 */
type Leaving = boolean | void;
export type FormValues = Record<FieldName, string>;

/**
 * 账号的表单共用的一套：取值 → 有没有漏填 → 提交一次 → 没做成时说在哪、光标去哪。
 *
 * ⭐ 提交中再按不会发第二次（连按、连敲回车）。
 * ⭐ 没做成时填过的都在：输入框不受控，页面不重新打开。
 *
 * @param initial 打开时就有的一句（没有脚本时提交过、没成）
 * @param focusOnAlert 说在表单最上面的，光标放到哪一格
 * @param figures 说法里要用到的数（接口给的规则），如设定码几小时过期
 * @param returnTo 登录失效、送去重新登录之后回到哪
 */
export function useAccountForm({ initial = null, focusOnAlert, figures, returnTo = "/me" }: {
  initial?: Explanation | null; focusOnAlert?: FieldName; figures?: Record<string, number>; returnTo?: string;
} = {}) {
  const t = useTranslations("account");
  const locale = useLocale();
  const form = useRef<HTMLFormElement>(null);
  const running = useRef(false);
  /** 上一次没等到回答的是哪一步：可能已经做成了，再交一次的说法不同 */
  const lost = useRef<AccountFlow | null>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState(initial);

  useEffect(() => {
    if (!problem) return;
    const inputOf = (field: FieldName | undefined) => {
      const input = field && form.current?.elements.namedItem(field);
      return input instanceof HTMLInputElement ? input : null;
    };
    const target = inputOf(problem.field) ?? inputOf(focusOnAlert);
    if (target) {
      target.focus();
      if (target.type === "password") target.select();
    } else if (!form.current?.contains(document.activeElement)) {
      // 提交中按钮是关着的，光标会掉到页面上
      form.current?.querySelector<HTMLButtonElement>("button[type=submit]")?.focus();
    }
  }, [problem, focusOnAlert]);

  /** 做一次；正在做的时候什么都不做。 */
  async function run(flow: AccountFlow, work: () => Promise<Leaving>) {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setProblem(null);
    let leaving: Leaving = false;
    try {
      leaving = await work();
      lost.current = null;
    } catch (error) {
      const retried = lost.current === flow;
      if (error instanceof AccountRequestError && error.signedOut) {
        leaveForSignIn(messageWhenSignedOut(flow, retried), returnTo);
        leaving = true;
      } else {
        const facts = error instanceof AccountRequestError ? error.facts : {};
        if (facts.unanswered) lost.current = flow;
        setProblem(explainFailure(facts, flow, retried));
      }
    }
    if (leaving) return;
    running.current = false;
    setBusy(false);
  }

  /** 表单的 onSubmit。required 按画面上的先后列，第一个没填的会被指出来。 */
  const submit = (flow: AccountFlow, required: FieldName[], work: (values: FormValues) => Promise<Leaving>) => (e: FormEvent) => {
    e.preventDefault();
    if (running.current || !form.current) return;
    const data = new FormData(form.current);
    const read = (field: FieldName) => String(data.get(field) ?? "");
    const values: FormValues = {
      email: read("email").trim(), code: read("code").trim(), name: read("name").trim(),
      password: read("password"), passwordAgain: read("passwordAgain"), // 前后的空格也是密码的一部分
    };
    const missing = required.find((field) => !values[field]);
    if (missing) return setProblem({ field: missing, lines: [{ key: "failures.empty" }] });
    if (required.includes("passwordAgain") && passwordsDiffer(values.password, values.passwordAgain)) return setProblem(PASSWORD_MISMATCH);
    void run(flow, () => work(values));
  };

  const sentence = (line: Line) => t(line.key, { ...figures, ...line.values });
  const lines = problem?.lines.map(sentence) ?? [];
  // 要说的那一格不在这一步的画面上（如第 2 步才发现名字不行），就说在最上面
  const shownIn = problem?.field && form.current?.elements.namedItem(problem.field) ? problem.field : undefined;
  return {
    form, busy, run, submit,
    /** 直接说哪里不对（不用问接口就知道的）；null = 收起来 */
    say: setProblem,
    /** 上一次做这一步没等到回答：可能已经做成了 */
    unanswered: (flow: AccountFlow) => lost.current === flow,
    post: <T,>(route: AccountRoute, fields: Record<string, string> = {}) => postAccount<T>(route, fields, locale),
    errorsOf: (field: FieldName) => (shownIn === field ? lines : undefined),
    alert: problem && !shownIn ? { title: lines.join(" "), detail: problem.detail && sentence(problem.detail) } : null,
  };
}
export type AccountFormState = ReturnType<typeof useAccountForm>;
