"use client";

import { useEffect, useRef, type CSSProperties } from "react";
import type { TopicCover } from "@/lib/claims";
import type { CoverJob } from "@/lib/cover/coverQueue";
import { PLAIN_COVER, type CoverSpec, type Framing } from "@/lib/cover/paintCover";
import { coverQueue } from "@/lib/cover/painters";
import { isDarkNow } from "@/lib/theme";
import { whileVisible } from "@/lib/whileVisible";

/**
 * 考点的封面：代码画的，没有图片。铺满外面那一层，大小由外面定。
 *
 * 只是装饰：读屏跳过，名字由旁边的文字给；没有脚本时就是一块同色的底。
 */
export function CoverArt({ cover, framing }: { cover?: TopicCover; framing: Framing }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const { motif, hue, seed } = cover ?? PLAIN_COVER;

  useEffect(() => keepPainted(canvas.current!, { motif, hue, seed }, framing), [motif, hue, seed, framing]);

  return <canvas ref={canvas} className="cover-art" data-framing={framing} style={{ "--hue": hue } as CSSProperties} aria-hidden />;
}

/** 画出来并保持是对的。返回值停掉所有监听、取消还没轮到的。 */
function keepPainted(canvas: HTMLCanvasElement, spec: CoverSpec, framing: Framing): () => void {
  let shown = "";
  let cancelPending = () => {};

  const paint = () => {
    const scale = pixelScale(framing);
    const job: CoverJob = { ...spec, framing, width: Math.round(canvas.offsetWidth * scale), height: Math.round(canvas.offsetHeight * scale), light: !isDarkNow() };
    const wanted = `${job.width}x${job.height}/${job.light}`;
    if (job.width === 0 || job.height === 0 || wanted === shown) return;
    cancelPending();
    const request = coverQueue().request(job);
    let stale = false;
    cancelPending = () => {
      stale = true;
      request.cancel();
    };
    void request.image.then((image) => {
      if (stale || !image) return;
      canvas.width = job.width; // 改尺寸会清空画布，所以画好了才改
      canvas.height = job.height;
      canvas.getContext("2d")?.drawImage(image, 0, 0);
      canvas.dataset.painted = "";
      shown = wanted;
    });
  };

  const stop = whileVisible(canvas, paint, () => cancelPending());
  return () => {
    stop();
    cancelPending();
  };
}

/** 一个 CSS 像素画几个像素。整屏头图很大，少画一点；手机上它是糊开的背景，画小图放大就够。 */
function pixelScale(framing: Framing): number {
  const device = window.devicePixelRatio || 1;
  if (framing !== "scene") return Math.min(2, device);
  return window.innerWidth < 861 ? 0.5 : Math.min(1.5, device);
}
