import type { CoverJob } from "./coverQueue";
import { paintCover } from "./paintCover";

/** 后台线程：收一张要画的，画完把图交回去。画一张要几十毫秒，放在页面线程上会卡住滚动。 */
const scope = self as unknown as { onmessage: (e: MessageEvent<CoverJob>) => void; postMessage: (m: ImageBitmap | null, transfer?: Transferable[]) => void };

scope.onmessage = ({ data: job }) => {
  const canvas = new OffscreenCanvas(job.width, job.height);
  const ctx = canvas.getContext("2d");
  if (!ctx) return scope.postMessage(null);
  paintCover(ctx, job, job.framing, job.light, (w, h) => new OffscreenCanvas(w, h));
  const bitmap = canvas.transferToImageBitmap();
  scope.postMessage(bitmap, [bitmap]);
};
