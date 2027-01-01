import { describe, expect, it } from "vitest";
import { keyRange, quizKey, type KeyPress, type KeyScene } from "./keys";

const labels = ["A", "B", "C", "D", "E"];
const press = (key: string, over: Partial<KeyPress> = {}): KeyPress => ({ key, modified: false, repeat: false, focus: "page", ...over });
const scene = (over: Partial<KeyScene> = {}): KeyScene => ({ phase: "picking", labels, canConfirm: false, ...over });

describe("做题页的键盘", () => {
  it("字母与数字都能选，大小写不分", () => {
    expect(quizKey(press("b"), scene())).toEqual({ pick: "B" });
    expect(quizKey(press("B"), scene())).toEqual({ pick: "B" });
    expect(quizKey(press("2"), scene())).toEqual({ pick: "B" });
    expect(quizKey(press("6"), scene({ labels: [...labels, "F"] }))).toEqual({ pick: "F" });
  });

  it("这题没有的选项、别的键都不管", () => {
    for (const key of ["F", "6", "0", "Z", " ", "Tab", "ArrowDown", "Escape"]) expect(quizKey(press(key), scene()), key).toBeNull();
  });

  it("选项不是字母的题库：字母与数字都按第几个来对，提示写数字", () => {
    const kana = ["ア", "イ", "ウ", "エ"];
    expect(quizKey(press("b"), scene({ labels: kana }))).toEqual({ pick: "イ" });
    expect(quizKey(press("4"), scene({ labels: kana }))).toEqual({ pick: "エ" });
    expect(quizKey(press("e"), scene({ labels: kana }))).toBeNull();
    expect(keyRange(kana)).toEqual({ first: "1", last: "4" });
    expect(keyRange(labels)).toEqual({ first: "A", last: "E" });
    expect(keyRange([])).toBeUndefined();
  });

  it("Enter：多选选够了才确认；揭晓之后是下一题", () => {
    expect(quizKey(press("Enter"), scene())).toBeNull();
    expect(quizKey(press("Enter"), scene({ canConfirm: true }))).toBe("confirm");
    expect(quizKey(press("Enter"), scene({ phase: "revealed" }))).toBe("next");
  });

  it("揭晓之后按字母不再改答案", () => {
    expect(quizKey(press("A"), scene({ phase: "revealed" }))).toBeNull();
  });

  it("正在打字、按着 Ctrl / Alt / Meta 时不抢", () => {
    for (const key of ["A", "1", "Enter"]) {
      expect(quizKey(press(key, { focus: "typing" }), scene({ canConfirm: true })), key).toBeNull();
      expect(quizKey(press(key, { modified: true }), scene({ canConfirm: true })), key).toBeNull();
    }
  });

  it("按住不放只算一下：⛔ 不能一路翻过去", () => {
    expect(quizKey(press("Enter", { repeat: true }), scene({ phase: "revealed" }))).toBeNull();
  });

  it("焦点在别的按钮、链接上时，Enter 归那个按钮", () => {
    expect(quizKey(press("Enter", { focus: "control" }), scene({ phase: "revealed" }))).toBeNull();
    expect(quizKey(press("A", { focus: "control" }), scene())).toEqual({ pick: "A" });
  });

  it("焦点在选项上：没选够时 Enter 归这个选项，选够了就是确认", () => {
    expect(quizKey(press("Enter", { focus: "option" }), scene())).toBeNull();
    expect(quizKey(press("Enter", { focus: "option" }), scene({ canConfirm: true }))).toBe("confirm");
  });
});
