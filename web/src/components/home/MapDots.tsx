"use client";

import { useEffect, useRef } from "react";
import { dotCenters, widestPitch } from "@/lib/dotMatrix";
import { isDarkNow } from "@/lib/theme";
import { whileVisible } from "@/lib/whileVisible";

/**
 * 知识地图上的点：实心 = 上次对，空心 = 上次错，小灰点 = 没做过。
 *
 * 几千个点画在一张画布上，铺在格子下面。每一格有哪些题、什么颜色从格子自己身上读（data-marks、--hue），
 * 位置按它实际的大小量 —— 摆法由样式挑，这里不用知道挑了哪一套。
 */
export function MapDots() {
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => whileVisible(canvas.current!, () => drawDots(canvas.current!)), []);
  return <canvas ref={canvas} className="map-dots" aria-hidden />;
}

const FULL_TURN = Math.PI * 2;

function drawDots(canvas: HTMLCanvasElement): void {
  const ctx = canvas.getContext("2d");
  const area = canvas.parentElement;
  if (!ctx || !area) return;
  const scale = Math.min(2, window.devicePixelRatio || 1);
  const dark = isDarkNow();
  canvas.width = Math.round(area.clientWidth * scale);
  canvas.height = Math.round(area.clientHeight * scale);
  ctx.scale(scale, scale);

  const tiles = [...area.querySelectorAll<HTMLElement>("[data-marks]")];
  const widest = widestPitch(area.clientWidth * area.clientHeight, tiles.reduce((n, tile) => n + (tile.dataset.marks?.length ?? 0), 0));
  for (const tile of tiles) {
    const marks = tile.dataset.marks ?? "";
    const head = (tile.firstElementChild as HTMLElement | null)?.offsetHeight ?? 0;
    const { pitch, centers } = dotCenters(tile.clientWidth, tile.clientHeight - head, marks.length, widest);
    const hue = tile.style.getPropertyValue("--hue");
    const radius = pitch * 0.28;
    const colors = dotColors(hue, dark);
    // 一格里同一种点画成一笔：几千个点就只有一两百笔
    const trace = (mark: string, r: number) => {
      ctx.beginPath();
      centers.forEach(([x, y], i) => {
        if (marks[i] !== mark) return;
        const cx = tile.offsetLeft + x;
        const cy = tile.offsetTop + head + y;
        ctx.moveTo(cx + r, cy);
        ctx.arc(cx, cy, r, 0, FULL_TURN);
      });
    };
    ctx.fillStyle = colors.right;
    trace("y", radius);
    ctx.fill();
    ctx.strokeStyle = colors.wrong;
    ctx.lineWidth = Math.max(0.8, pitch * 0.1);
    trace("x", radius * 0.84);
    ctx.stroke();
    ctx.fillStyle = colors.unseen;
    trace("-", radius * 0.5);
    ctx.fill();
  }
}

const dotColors = (hue: string, dark: boolean) =>
  dark
    ? { right: `oklch(.82 .125 ${hue})`, wrong: `oklch(.72 .1 ${hue} / .85)`, unseen: "rgb(255 255 255 / .2)" }
    : { right: `oklch(.56 .145 ${hue})`, wrong: `oklch(.56 .12 ${hue} / .9)`, unseen: "rgb(16 18 27 / .2)" };
