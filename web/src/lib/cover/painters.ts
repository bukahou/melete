import { CoverQueue, type CoverJob, type CoverPainter } from "./coverQueue";
import { paintCover } from "./paintCover";

/** 在页面线程上画：每张之间让出一次，滚动和点击插得进来。 */
const paintOnPage: CoverPainter = async (job) => {
  await new Promise((resolve) => setTimeout(resolve));
  const canvas = newCanvas(job.width, job.height);
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("拿不到画布");
  paintCover(ctx, job, job.framing, job.light, newCanvas);
  return canvas;
};

function newCanvas(width: number, height: number): HTMLCanvasElement {
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  return canvas;
}

/** 在后台线程上画；浏览器没有这个本事，或者那个线程起不来、出了错，就改回页面线程。 */
function createPainter(): CoverPainter {
  if (typeof Worker === "undefined" || typeof OffscreenCanvas === "undefined") return paintOnPage;
  let worker: Worker | undefined = new Worker(new URL("./cover.worker.ts", import.meta.url), { type: "module" });
  const paintInWorker = (running: Worker, job: CoverJob) =>
    new Promise<ImageBitmap>((resolve, reject) => {
      running.onmessage = ({ data }: MessageEvent<ImageBitmap | null>) => (data ? resolve(data) : reject(new Error("后台线程没画出来")));
      running.onerror = () => reject(new Error("后台线程出错"));
      running.postMessage({ motif: job.motif, hue: job.hue, seed: job.seed, framing: job.framing, width: job.width, height: job.height, light: job.light } satisfies CoverJob);
    });
  return async (job) => {
    if (!worker) return paintOnPage(job);
    try {
      return await paintInWorker(worker, job);
    } catch {
      worker?.terminate();
      worker = undefined;
      return paintOnPage(job);
    }
  };
}

let queue: CoverQueue | undefined;
/** 整个站共用一条队、一个后台线程；第一次要画时才起。 */
export const coverQueue = () => (queue ??= new CoverQueue(createPainter()));
