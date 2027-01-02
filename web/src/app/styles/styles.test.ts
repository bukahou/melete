import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const SRC = join(__dirname, "../..");
const files = (dir: string, wanted: RegExp): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? files(join(dir, e.name), wanted) : wanted.test(e.name) ? [join(dir, e.name)] : []));

const withoutComments = (text: string) => text.replace(/\/\*[\s\S]*?\*\//g, "");
const css = [join(SRC, "app/globals.css"), ...files(__dirname, /\.css$/)].map((f) => withoutComments(readFileSync(f, "utf8"))).join("\n");
/** 页面与部件的代码，不含测试 */
const code = files(SRC, /(?<!\.test)\.tsx?$/).map((f) => withoutComments(readFileSync(f, "utf8")).replace(/^\s*\/\/.*$/gm, "")).join("\n");

/** 代码的字符串里出现过的词。类名可能拼在模板里、写在常量里，所以 ⛔ 不只找 className。 */
const words = new Set((code.match(/"[^"\n]*"|`[^`]*`/g) ?? []).flatMap((text) => text.match(/[A-Za-z][\w-]*/g) ?? []));
/** 样式里用到的类，去掉花括号里的声明与字符串（.15s、"./x.css" 都不是类）。 */
const classesIn = (text: string) => [...new Set(text.replace(/"[^"]*"/g, "").match(/(?<![\w\d])\.[a-z][\w-]*/g)?.map((c) => c.slice(1)))];

describe("样式表里没有多余的东西", () => {
  it("每个类都有人用", () => {
    const classes = classesIn(css);
    expect(classes.length).toBeGreaterThan(150); // 对照：真的读到了
    expect(classes.filter((c) => !words.has(c))).toEqual([]);
  });

  it("每种颜色、阴影都有人用", () => {
    const tokens = [...new Set([...css.matchAll(/--(color|shadow)-([a-z\d-]+)\s*:/g)].map((m) => `${m[1]}-${m[2]}`))];
    expect(tokens.length).toBeGreaterThan(15);
    const unused = tokens.filter((name) => {
      const short = name.replace(/^(color|shadow)-/, "");
      const inCode = name.startsWith("color") ? new RegExp(`(text|bg|border|outline|ring|fill|stroke|accent|decoration)-${short}(?![\\w-])`) : new RegExp(`shadow-${short}(?![\\w-])`);
      return !css.includes(`var(--${name})`) && !code.includes(`--${name}`) && !inCode.test(code);
    });
    expect(unused).toEqual([]);
  });

  it("代码里没有指着已经不在的颜色", () => {
    const known = new Set([...css.matchAll(/--color-([a-z\d-]+)\s*:/g)].map((m) => m[1]));
    const asked = [...new Set([...`${code}\n${css}`.matchAll(/var\(--color-([a-z\d-]+)\)/g)].map((m) => m[1]))];
    expect(asked.length).toBeGreaterThan(10);
    expect(asked.filter((name) => !known.has(name))).toEqual([]);
  });
});
