/**
 * 做题页的键盘：A–F 或 1–6 选，Enter 确认 / 下一题。
 *
 * 只回答「这一下该做什么」，不碰页面 —— 监听与动手在 components/quiz/Quiz。
 */
export type KeyPress = {
  key: string;
  /** 按着 Ctrl / Alt / Meta：那是浏览器或系统的快捷键 */
  modified: boolean;
  /** 按住不放产生的重复 */
  repeat: boolean;
  /** 焦点在哪：能打字的地方 / 选项 / 别的按钮与链接 / 都不是 */
  focus: "typing" | "option" | "control" | "page";
};

export type KeyScene = {
  phase: "picking" | "revealed";
  labels: readonly string[];
  /** 多选选够了，等确认 */
  canConfirm: boolean;
};

export type KeyAction = { pick: string } | "confirm" | "next";

export function quizKey(press: KeyPress, scene: KeyScene): KeyAction | null {
  if (press.modified || press.repeat || press.focus === "typing") return null;

  if (press.key === "Enter") {
    // 焦点在别的按钮、链接上：Enter 是按它
    if (press.focus === "control") return null;
    if (scene.phase === "revealed") return "next";
    // 点完最后一个选项，焦点就停在它上面 —— 这时 Enter 是确认，⛔ 不是把它再点掉
    return scene.canConfirm ? "confirm" : null;
  }

  if (scene.phase === "revealed") return null;
  const label = labelFor(press.key, scene.labels);
  return label ? { pick: label } : null;
}

/** 有的题库的选项不是 A、B、C（日本的考试用 ア、イ、ウ）：键盘上打不出来，按第几个来对。 */
const isLatin = (labels: readonly string[]) => labels.every((l) => /^[A-Z]$/.test(l));

function labelFor(key: string, labels: readonly string[]): string | undefined {
  if (/^[1-9]$/.test(key)) return labels[Number(key) - 1];
  if (!/^[a-z]$/i.test(key)) return undefined;
  const letter = key.toUpperCase();
  return isLatin(labels) ? labels.find((l) => l === letter) : labels[letter.charCodeAt(0) - "A".charCodeAt(0)];
}

/** 提示里写「按几到几」：打得出来的就写选项自己的字母，打不出来的写数字。 */
export function keyRange(labels: readonly string[]): { first: string; last: string } | undefined {
  if (labels.length === 0) return undefined;
  return isLatin(labels) ? { first: labels[0], last: labels[labels.length - 1] } : { first: "1", last: String(labels.length) };
}
