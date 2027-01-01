/**
 * 做题页底部给哪些操作。
 *
 * 两条规矩，都来自真的丢过记录：
 *  · 会丢弃这道题的动作（跳过），⛔ 永远不能比记录它的动作（下一题）醒目 ——
 *    没记上的时候只给不起眼的「跳过」，⛔ 不给实底的「下一题」。
 *  · 会缩短的集合（错题、没做过的…）做完一题，那题就离开集合，后面的往前补。
 *    所以答完要回到队首（nextHref），往后翻一题会漏掉一道；没答就走则照常往后（skipHref）。
 *    例外是重做错题又做错：那题还在集合里，队首还是它，要往后走一题（stayedHref），否则原地打转。
 */
export type QuizNav = {
  prevHref?: string;
  skipHref?: string;
  /** 只有会缩短的集合才有 */
  nextHref?: string;
  /** 只有「答错了还留在里面」的集合（错题）才有 */
  stayedHref?: string;
  shrinking: boolean;
  /** 按顺序的集合的最后一题：再往前就是小结 */
  last: boolean;
};

/** 这次作答有没有记下来。expired 与 failed 分开：登录过期时重试永远不会成功，要说清楚。 */
export type SaveState = "idle" | "saving" | "saved" | "failed" | "expired";

export type QuizActions = {
  skip?: string;
  main?:
    | { kind: "confirm"; missing: number }
    | { kind: "next" | "summary"; href?: string }; // href 缺省 = 还在记，先占着位置
};

export function quizActions({ nav, save, revealed, pickCount, picked, correct }: {
  nav: QuizNav; save: SaveState; revealed: boolean; pickCount: number; picked: number;
  /** 这次答对没有；没有参考答案、判不了时缺省 */
  correct?: boolean;
}): QuizActions {
  const skip = nav.skipHref ? { skip: nav.skipHref } : {};
  if (!revealed) {
    // 单选点一下就揭晓，没有要确认的；多选选够 N 项不等于想好了，留一次确认
    return pickCount === 1 ? skip : { ...skip, main: { kind: "confirm", missing: pickCount - picked } };
  }
  const kind = nav.last && !nav.shrinking ? "summary" : "next";
  if (save === "saving") return { main: { kind } };
  if (save !== "saved") return skip;
  const href = !nav.shrinking ? nav.skipHref : correct ? nav.nextHref : nav.stayedHref ?? nav.nextHref;
  return href ? { main: { kind, href } } : {};
}
