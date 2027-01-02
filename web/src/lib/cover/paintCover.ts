import { findMotif } from "./motifs";
import { createPen, type CoverContext } from "./pen";

/** 一张封面：画法、色相、种子都由接口给。 */
export type CoverSpec = { motif: string; hue: number; seed: number };

/** 考点没有封面时用的那一份：通用画法、灰蓝。 */
export const PLAIN_COVER: CoverSpec = { motif: "", hue: 262, seed: 7 };

/**
 * 取景：画的中心落在哪（占宽、高的几成），半幅多大。
 * poster 竖的海报，wide 横的卡片（右边是画、左边留给字），square 小方图，scene 整屏头图（不铺底色，叠在页面上）。
 */
const FRAMINGS = {
  poster: { x: 0.5, y: 0.4, unit: (w: number, _h: number) => 0.5 * w },
  wide: { x: 0.73, y: 0.48, unit: (_w: number, h: number) => 0.52 * h },
  square: { x: 0.5, y: 0.5, unit: (_w: number, h: number) => 0.46 * h },
  scene: { x: 0.69, y: 0.47, unit: (w: number, h: number) => Math.max(0.42 * h, 0.2 * w) },
} as const;
export type Framing = keyof typeof FRAMINGS;

/** 能再开一张小画布：页面上与后台线程里的开法不同。 */
export type ScratchCanvas = (width: number, height: number) => HTMLCanvasElement | OffscreenCanvas;

/** 画一张。画布已经按像素定好大小；light = 墨线画在浅底上，否则是光画在深底上。 */
export function paintCover(ctx: CoverContext, { motif, hue, seed }: CoverSpec, framing: Framing, light: boolean, scratch: ScratchCanvas): void {
  const { width, height } = ctx.canvas;
  const frame = FRAMINGS[framing];
  const unit = frame.unit(width, height);
  const centerX = frame.x * width;
  const centerY = frame.y * height;
  const scene = framing === "scene";

  ctx.globalCompositeOperation = "source-over";
  if (!scene) {
    ctx.fillStyle = coverGround(hue, light);
    ctx.fillRect(0, 0, width, height);
  }

  const glow = ctx.createRadialGradient(centerX, centerY, 0, centerX, centerY, unit * 2.1);
  if (light) {
    glow.addColorStop(0, `oklch(.9 .045 ${hue} / ${scene ? 0.7 : 1})`);
    glow.addColorStop(1, `oklch(.975 .008 ${hue} / 0)`);
  } else {
    glow.addColorStop(0, `oklch(.27 .07 ${hue} / ${scene ? 0.8 : 0.95})`);
    glow.addColorStop(0.5, `oklch(.18 .045 ${hue} / .5)`);
    glow.addColorStop(1, `oklch(.115 .018 ${hue} / 0)`);
  }
  ctx.fillStyle = glow;
  ctx.fillRect(0, 0, width, height);

  // 深色底上越叠越亮，浅色底上越叠越深
  ctx.globalCompositeOperation = light ? "multiply" : "lighter";
  ctx.lineCap = "round";
  ctx.lineJoin = "round";
  findMotif(motif)(createPen({ ctx, width, height, centerX, centerY, unit, hue, seed, light }));

  if (!light) addBloom(ctx, scratch);
  ctx.globalCompositeOperation = "source-over";
}

/** 封面的底色。画好之前先铺这个，画出来时不闪。 */
export const coverGround = (hue: number, light: boolean) => (light ? `oklch(.975 .008 ${hue})` : `oklch(.115 .018 ${hue})`);

/** 光晕：缩得很小再放大叠回去。⛔ 不用 ctx.filter，Safari 没有。 */
function addBloom(ctx: CoverContext, scratch: ScratchCanvas): void {
  const { width, height } = ctx.canvas;
  const small = scratch(Math.max(8, width >> 4), Math.max(8, height >> 4));
  const smallCtx = small.getContext("2d") as CoverContext | null;
  if (!smallCtx) return;
  smallCtx.imageSmoothingQuality = "high";
  smallCtx.drawImage(ctx.canvas, 0, 0, small.width, small.height);
  ctx.imageSmoothingQuality = "high";
  ctx.globalCompositeOperation = "lighter";
  ctx.globalAlpha = 0.5;
  ctx.drawImage(small, 0, 0, width, height);
  ctx.globalAlpha = 1;
}
