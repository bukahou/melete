/**
 * 在浏览器页面里跑的检查（screenshot.mjs --check 用）。返回一行一条的问题，空 = 没有问题。
 *
 *   横向溢出    页面比屏幕宽，或者有字伸到屏幕外面（不算本来就能横着滑的）
 *   点不到      能点的东西，中心那一点点下去点到的是别的东西
 *   看不清      字与底色的对比度不够：正文 4.5，大字 3
 *
 * ⚠️ 整个函数会被转成文字送进页面，⛔ 不能用外面的任何东西。压在封面、渐变上的字量不出底色，不查。
 */
export function auditPage() {
  const problems = [];
  // 开着弹层时只有弹层里的东西点得到
  const scope = document.querySelector("dialog[open]") ?? document.body;
  const describe = (el) => {
    const text = (el.textContent || el.getAttribute("aria-label") || el.getAttribute("name") || "").trim().slice(0, 16);
    return `${el.tagName.toLowerCase()}${el.classList.length ? `.${el.classList[0]}` : ""}「${text}」`;
  };
  const isShown = (el) => {
    const box = el.getBoundingClientRect();
    return box.width > 2 && box.height > 2 && !el.closest("[inert]")
      && el.checkVisibility({ opacityProperty: true, visibilityProperty: true });
  };

  // ---- 横向溢出 ----
  const extra = document.documentElement.scrollWidth - document.documentElement.clientWidth;
  if (extra > 0) problems.push(`横向溢出 ${extra}px`);
  const slidesSideways = (el) => {
    for (let box = el.parentElement; box && box !== document.body; box = box.parentElement) {
      if (/auto|scroll/.test(getComputedStyle(box).overflowX)) return true;
    }
    return false;
  };
  for (const el of scope.querySelectorAll("h1, h2, h3, p, a, button, small, strong, span, input, li, dd, td")) {
    const box = el.getBoundingClientRect();
    if ((box.right <= innerWidth + 1 && box.left >= -1) || !isShown(el)) continue;
    if (el.closest("[aria-hidden=true], .sr-only") || !el.textContent.trim() || slidesSideways(el)) continue;
    problems.push(`伸出屏幕 ${describe(el)}`);
  }

  // ---- 点不到 ----
  const whyNot = (el) => {
    const box = [...el.getClientRects()].find((r) => r.width > 2 && r.height > 2);
    if (!box) return null;
    const [x, y] = [box.left + box.width / 2, box.top + box.height / 2];
    const hit = document.elementFromPoint(x, y);
    if (!hit) return "在屏幕外";
    const reached = el.contains(hit) || el.labels?.[0]?.contains(hit) || hit.closest("a, button") === el;
    return reached ? null : `被 ${describe(hit)} 挡住`;
  };
  for (const el of scope.querySelectorAll("a[href], button, input:not([type=hidden]), select, summary, [role=button], [role=slider]")) {
    if (!isShown(el) || el.disabled) continue;
    if (!whyNot(el)) continue;
    // 悬浮的标签栏底下的、屏幕外的，滚到中间就点得到，不算
    el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" });
    const why = whyNot(el);
    if (why) problems.push(`点不到 ${describe(el)} ${why}`);
  }

  // ---- 看不清 ----
  // 颜色可能写成 oklch、color-mix：画一个点再读回来，就都是 0–255 的红绿蓝
  const pen = Object.assign(document.createElement("canvas"), { width: 1, height: 1 }).getContext("2d", { willReadFrequently: true });
  const toRgba = (color) => {
    pen.clearRect(0, 0, 1, 1);
    pen.fillStyle = color;
    pen.fillRect(0, 0, 1, 1);
    const [r, g, b, a] = pen.getImageData(0, 0, 1, 1).data;
    return [r, g, b, a / 255];
  };
  const layOver = (top, below) => below.map((v, i) => top[i] * top[3] + v * (1 - top[3]));
  const luminance = (rgb) => {
    const [r, g, b] = rgb.map((v) => (v / 255 <= 0.03928 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  const pageColor = toRgba(getComputedStyle(document.body).backgroundColor).slice(0, 3);
  const words = document.createTreeWalker(scope, NodeFilter.SHOW_TEXT);
  const seen = new Set();
  while (words.nextNode()) {
    const el = words.currentNode.parentElement;
    if (!words.currentNode.data.trim() || seen.has(el) || /^(SCRIPT|STYLE|NOSCRIPT)$/.test(el.tagName) || !isShown(el)) continue;
    seen.add(el);
    if (el.closest("[aria-hidden=true], :disabled, .poster, .wide-card")) continue;
    const fills = [];
    let opacity = 1, onPicture = false;
    for (let box = el; box; box = box.parentElement) {
      const style = getComputedStyle(box);
      opacity *= Number(style.opacity);
      fills.unshift(toRgba(style.backgroundColor));
      onPicture ||= style.backgroundImage !== "none";
    }
    if (onPicture) continue;
    const style = getComputedStyle(el);
    const ink = toRgba(style.color);
    if (ink[3] === 0) continue;
    const ground = fills.reduce((below, top) => layOver(top, below), pageColor);
    const [light, dark] = [luminance(layOver([...ink.slice(0, 3), ink[3] * opacity], ground)), luminance(ground)].sort((a, b) => b - a);
    const ratio = (light + 0.05) / (dark + 0.05);
    const px = parseFloat(style.fontSize);
    const isLarge = px >= 24 || (px >= 18.66 && Number(style.fontWeight) >= 700);
    if (ratio < (isLarge ? 3 : 4.5)) problems.push(`看不清 ${describe(el)} 对比度 ${ratio.toFixed(2)}`);
  }
  return problems;
}
