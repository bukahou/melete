import { describe, expect, it } from "vitest";
import type { BankMeta, TermSummary } from "./claims";
import { categoryCovers, glossaryHref, glossarySections, glossaryTerms, glossaryView, openSection, otherNames, visibleTerms, type GlossaryView } from "./glossary";

let id = 0;
const term = (slug: string, category: string, questionCount: number, over: Partial<TermSummary> = {}): TermSummary =>
  ({ id: ++id, slug, names: {}, category, lead: false, questionCount, ...over });

const ALL = [
  term("Amazon EC2", "EC2", 2, { lead: true, names: { zh: "弹性计算云", en: "Amazon EC2" } }),
  term("Spot Instance", "EC2", 9), term("AMI", "EC2", 9), term("Dedicated Host", "EC2", 1),
  term("S3 Object Lock", "S3", 4), term("Amazon S3", "S3", 30, { lead: true }),
  term("RTO", "General", 7), term("可用性", "孤儿分类", 1, { reading: "かようせい" }),
];
const meta = {
  topicFamilies: [
    { name: { en: "Compute", zh: "计算", ja: "コンピューティング" }, topics: ["Lambda", "EC2"] },
    { name: { en: "Storage", zh: "存储" }, topics: ["S3"] },
  ],
} as unknown as BankMeta;
const labels = { general: "通用概念", other: "其他" };
const terms = glossaryTerms(ALL, "zh");
const sections = glossarySections(meta, ALL, "zh", labels);
const show = (view: GlossaryView) => visibleTerms(terms, sections, view).rows.map((x) => x.name);

describe("目录", () => {
  it("大类带上自己的合计；哪个大类都不管的收进其他，⛔ 不消失", () => {
    expect(sections.map((s) => [s.key, s.heading, s.count, s.rows.map((r) => r.label).join()])).toEqual([
      ["Compute", "计算", 4, "EC2"], ["Storage", "存储", 2, "S3"], ["other", "其他", 2, "孤儿分类,通用概念"],
    ]);
    expect(sections.reduce((n, s) => n + s.count, 0)).toBe(ALL.length);
  });
  it("地址里的大类不跟着界面语言变", () => {
    const ja = glossarySections(meta, ALL, "ja", labels);
    expect(ja.map((s) => s.key)).toEqual(sections.map((s) => s.key));
    expect(ja[0].heading).toBe("コンピューティング");
  });
  it("没有大类的题库是不带标题的一组；按考纲分组的照考纲的次序", () => {
    expect(glossarySections({} as BankMeta, ALL, "zh", labels).map((s) => s.heading)).toEqual([undefined]);
    const tree = { topicTree: [{ domain: "d", groups: [{ name: "乙组", topics: ["S3"] }, { name: "甲组", topics: ["EC2"] }] }] } as unknown as BankMeta;
    expect(glossarySections(tree, ALL, "ja", labels).map((s) => s.key)).toEqual(["乙组", "甲组", "other"]);
  });
});

describe("列哪些、什么次序", () => {
  it("全部：常考的在前，一样多的按名字", () => {
    expect(show({})).toEqual(["Amazon S3", "AMI", "Spot Instance", "RTO", "S3 Object Lock", "弹性计算云", "Dedicated Host", "可用性"]);
  });
  it("一个分类：主条目置顶，哪怕考得少", () => {
    expect(show({ c: "EC2" })).toEqual(["弹性计算云", "AMI", "Spot Instance", "Dedicated Host"]);
  });
  it("一个大类：下面几个分类合在一起", () => {
    expect(show({ f: "Storage" })).toEqual(["Amazon S3", "S3 Object Lock"]);
    expect(show({ f: "没有这个大类" })).toEqual([]);
  });
  it("检索：在全部里找，不分大小写，名字、正式名、读音都算；以它开头的在前", () => {
    expect(show({ q: "s3", c: "EC2" })).toEqual(["S3 Object Lock", "Amazon S3"]);
    expect(show({ q: " ec2 " })).toEqual(["弹性计算云"]);
    expect(show({ q: "かよう" })).toEqual(["可用性"]);
    expect(show({ q: "没有的词" })).toEqual([]);
  });
  it("字母在分类里再挑；有哪些字母看的是挑字母之前的那一批，# 放最后；检索时不给字母", () => {
    const some = glossaryTerms([term("EBS", "EC2", 5, { initial: "E" }), term("AMI 2", "EC2", 3, { initial: "A" }), term("桶", "EC2", 2, { initial: "#" }), term("かき", "S3", 9, { initial: "か" })], "zh");
    const within = visibleTerms(some, [], { c: "EC2", i: "A" });
    expect(within.rows.map((x) => x.name)).toEqual(["AMI 2"]);
    expect(within.letters).toEqual(["A", "E", "#"]);
    expect(visibleTerms(some, [], {}).letters).toEqual(["A", "E", "か", "#"]);
    expect(visibleTerms(some, [], { q: "a", i: "E" })).toMatchObject({ letters: [], rows: [{ name: "AMI 2" }] });
  });
  it("分类的封面给它下面的术语用，大类用第一个有封面的", () => {
    const cover = { kind: "a", hue: 30 } as unknown as TermSummary["cover"];
    const found = glossarySections(meta, [term("a", "Lambda", 1), term("b", "EC2", 1, { cover })], "zh", labels);
    expect(found[0].cover).toBe(cover);
    expect([...categoryCovers(found)]).toEqual([["EC2", cover]]);
  });
  it("只考过一次的从哪一条起另起一段；前面不够多、或在检索时不分", () => {
    const many = glossaryTerms([...Array.from({ length: 5 }, (_, i) => term(`f${i}`, "X", 2)), term("once", "X", 1)], "zh");
    expect(visibleTerms(many, [], {}).onceFrom).toBe(5);
    expect(visibleTerms(many, [], { q: "o" }).onceFrom).toBeUndefined();
    expect(visibleTerms(many.slice(2), [], {}).onceFrom).toBeUndefined();
  });
});

describe("地址", () => {
  it("来回不丢东西", () => {
    for (const view of [{}, { c: "VM Import/Export", term: 3 }, { f: "Storage" }, { f: "Storage", i: "#" }, { q: "a&b 可用", term: 9 }] as GlossaryView[]) {
      expect(glossaryView(new URL(glossaryHref("x", view), "http://h").searchParams)).toEqual({ c: undefined, f: undefined, i: undefined, q: undefined, term: undefined, ...view });
    }
  });
  it("以前的写法还认：c=* 是全部，more= 不管", () => {
    expect(glossaryView(new URLSearchParams("c=*&more=1"))).toMatchObject({ c: undefined });
    expect(glossaryView(new URLSearchParams("c=EC2&more=1")).c).toBe("EC2");
    expect(glossaryView(new URLSearchParams("term=abc")).term).toBeUndefined();
  });
  it("展开的是选中的大类，或者选中的分类所在的那个", () => {
    expect(openSection(sections, { c: "S3" })).toBe("Storage");
    expect(openSection(sections, { f: "Compute" })).toBe("Compute");
    expect(openSection(sections, {})).toBeUndefined();
  });
});

describe("其他语言的名字", () => {
  it("只差全角半角、空格的不算另一个名字；重复的只列一次", () => {
    expect(otherNames({ zh: "甲（一）", ja: "甲 (一)", en: "Alpha", fr: "Alpha" }, "zh", ["甲（一）", undefined])).toEqual(["Alpha"]);
  });
});
