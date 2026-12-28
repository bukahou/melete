import { describe, expect, it } from "vitest";
import ja from "./ja.json";
import zh from "./zh.json";

type Tree = { [key: string]: string | Tree };
const flatten = (tree: Tree, prefix = ""): [string, string][] =>
  Object.entries(tree).flatMap(([key, value]) => (typeof value === "string" ? [[prefix + key, value] as [string, string]] : flatten(value, `${prefix}${key}.`)));
/** 要填进去的名字与标签：{n}、{unit, select…}、<b> */
const slots = (text: string) => [...new Set([...text.matchAll(/\{(\w+)[,}]|<(\w+)>/g)].map((m) => m[1] ?? `<${m[2]}>`))].sort();

describe("两种语言", () => {
  const [inZh, inJa] = [new Map(flatten(zh as Tree)), new Map(flatten(ja as Tree))];

  it("同样的键：少一句，那一处就静静地显示成中文", () => {
    expect([...inJa.keys()].sort()).toEqual([...inZh.keys()].sort());
    expect(inZh.size).toBeGreaterThan(300);
  });

  it("同一句要填的东西一样：少一个，界面上就缺一块", () => {
    for (const [key, text] of inZh) expect(slots(inJa.get(key) ?? ""), key).toEqual(slots(text));
  });
});
