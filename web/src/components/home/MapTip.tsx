"use client";

import { useEffect, useRef, useState } from "react";

/**
 * 鼠标停在格子上时，在旁边写出全名与数字（格子上的 data-tip）。
 * 只管鼠标：读屏读格子自己的 aria-label；手指点下去就进那个考点了。
 */
export function MapTip() {
  const box = useRef<HTMLDivElement>(null);
  const [text, setText] = useState("");

  useEffect(() => {
    const map = box.current?.closest("[data-topic-map]");
    if (!map) return;
    const move = (e: Event) => {
      const { clientX, clientY, pointerType, target } = e as PointerEvent;
      const tip = pointerType === "mouse" ? (target as Element).closest<HTMLElement>("[data-tip]")?.dataset.tip : undefined;
      setText(tip ?? "");
      const el = box.current;
      if (!tip || !el) return;
      const x = Math.min(clientX + 14, window.innerWidth - el.offsetWidth - 10);
      const y = Math.min(clientY + 16, window.innerHeight - el.offsetHeight - 10);
      el.style.transform = `translate(${x}px, ${y}px)`;
    };
    const leave = () => setText("");
    map.addEventListener("pointermove", move);
    map.addEventListener("pointerleave", leave);
    return () => {
      map.removeEventListener("pointermove", move);
      map.removeEventListener("pointerleave", leave);
    };
  }, []);

  return <div ref={box} className="map-tip" aria-hidden style={{ visibility: text ? "visible" : "hidden" }}>{text}</div>;
}
