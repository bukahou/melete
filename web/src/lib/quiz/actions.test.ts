import { describe, expect, it } from "vitest";
import { quizActions, type QuizNav, type SaveState } from "./actions";

const inOrder: QuizNav = { prevHref: "/p", skipHref: "/skip", shrinking: false, last: false };
const shrinking: QuizNav = { skipHref: "/skip", nextHref: "/front", shrinking: true, last: false };
const act = (nav: QuizNav, save: SaveState, over: Partial<Parameters<typeof quizActions>[0]> = {}) =>
  quizActions({ nav, save, revealed: save !== "idle", pickCount: 1, picked: 0, ...over });

describe("做题页底部的操作", () => {
  it("没作答就前进 = 跳过：只有不起眼的「跳过」，⛔ 没有「下一题」", () => {
    for (const nav of [inOrder, shrinking]) expect(act(nav, "idle")).toEqual({ skip: "/skip" });
  });

  it("记上了：下一题，没有「跳过」", () => {
    expect(act(inOrder, "saved")).toEqual({ main: { kind: "next", href: "/skip" } });
  });

  it("会缩短的集合：答完回到队首，⛔ 不是往后一题（那样会漏一题）", () => {
    expect(act(shrinking, "saved")).toEqual({ main: { kind: "next", href: "/front" } });
  });

  it("重做错题又做错：这题还留在集合里，往后走一题，⛔ 不回队首（那里还是它，会原地打转）", () => {
    const redo = { ...shrinking, stayedHref: "/one-further" };
    expect(act(redo, "saved", { correct: false })).toEqual({ main: { kind: "next", href: "/one-further" } });
    expect(act(redo, "saved", { correct: true })).toEqual({ main: { kind: "next", href: "/front" } });
    // 判不了对错的题，接口也当作没答对：照样留在集合里
    expect(act(redo, "saved", { correct: undefined })).toEqual({ main: { kind: "next", href: "/one-further" } });
    // 别的会缩短的集合（没做过的）答错了也离开
    expect(act(shrinking, "saved", { correct: false })).toEqual({ main: { kind: "next", href: "/front" } });
  });

  it("按顺序做到最后一题：去看小结", () => {
    expect(act({ ...inOrder, last: true }, "saved")).toEqual({ main: { kind: "summary", href: "/skip" } });
  });

  it("正在记：按钮先占着位置、点不了", () => {
    expect(act(inOrder, "saving")).toEqual({ main: { kind: "next" } });
  });

  it("没记上、登录过期：⛔ 不给「下一题」，继续往下就是跳过", () => {
    for (const save of ["failed", "expired"] as const) expect(act(inOrder, save)).toEqual({ skip: "/skip" });
  });

  it("多选要确认一次：没选够说还差几项，选够了才点得了", () => {
    expect(act(inOrder, "idle", { pickCount: 3, picked: 1 })).toEqual({ skip: "/skip", main: { kind: "confirm", missing: 2 } });
    expect(act(inOrder, "idle", { pickCount: 3, picked: 3 })).toEqual({ skip: "/skip", main: { kind: "confirm", missing: 0 } });
  });

  it("会缩短的集合只剩一题：没有可跳去的地方", () => {
    expect(act({ shrinking: true, nextHref: "/front", last: false }, "idle")).toEqual({});
  });
});
