import { describe, expect, it } from "vitest";
import { MINE, SIDE_NAV, TAB_NAV, isQuizPath } from "./navigation";

const highlighted = (path: string) => [...SIDE_NAV, MINE].filter((i) => i.current(path)).map((i) => i.key);

describe("主导航", () => {
  it("四种练法、题目列表与单题页都高亮「练题」", () => {
    for (const p of ["topic", "year", "domain", "pick", "random", "set"]) expect(highlighted(`/banks/demo/practice/${p}`), p).toEqual(["practice"]);
    expect(highlighted("/banks/demo/topics/7")).toEqual(["practice"]);
    expect(highlighted("/questions/12")).toEqual(["practice"]);
  });

  it("每一页最多高亮一项", () => {
    const pages: Record<string, string[]> = {
      "/": ["home"], "/banks/demo": ["history"], "/banks/demo/glossary": ["glossary"], "/banks/demo/glossary/3": ["glossary"],
      "/me": ["mine"], "/settings": ["mine"], "/admin/users/1": ["mine"],
    };
    for (const [path, want] of Object.entries(pages)) expect(highlighted(path), path).toEqual(want);
  });

  it("「练题」跟着正在学的题库走；还没选题库时去选", () => {
    const practice = SIDE_NAV.find((i) => i.key === "practice")!;
    expect(practice.href("demo")).toBe("/banks/demo/practice/topic");
    expect(practice.href(undefined)).toBe("/settings#bank");
  });

  it("手机底栏四项，用语集与书签不在其中", () => {
    expect(TAB_NAV.map((i) => i.key)).toEqual(["home", "practice", "history", "mine"]);
  });

  it("只有做题页不画外框", () => {
    expect(isQuizPath("/banks/demo/drill")).toBe(true);
    for (const p of ["/", "/banks/demo", "/banks/demo/practice/pick", "/questions/12"]) expect(isQuizPath(p), p).toBe(false);
  });
});
