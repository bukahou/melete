import { describe, expect, it, vi } from "vitest";
import { CoverQueue, type CoverImage, type CoverJob } from "./coverQueue";

const job = (motif: string, over: Partial<CoverJob> = {}): CoverJob => ({ motif, hue: 1, seed: 1, framing: "poster", width: 10, height: 10, light: true, ...over });
const image = (j: CoverJob) => ({ width: j.width, height: j.height, close: vi.fn(), of: j.motif }) as unknown as CoverImage & { close: ReturnType<typeof vi.fn> };

/** 一张一张手动画完。 */
function manualPainter() {
  const started: string[] = [];
  const finish: (() => void)[] = [];
  const paint = (j: CoverJob) => new Promise<CoverImage>((resolve) => { started.push(j.motif); finish.push(() => resolve(image(j))); });
  const settle = async () => { finish.shift()?.(); await new Promise((r) => setTimeout(r)); };
  return { started, paint, settle };
}

describe("排队画封面", () => {
  it("一次只画一张，先来先画", async () => {
    const { started, paint, settle } = manualPainter();
    const queue = new CoverQueue(paint);
    for (const m of ["一", "二", "三"]) queue.request(job(m));
    expect(started).toEqual(["一"]);
    await settle();
    expect(started).toEqual(["一", "二"]);
  });

  it("同一张、同一尺寸只画一次；尺寸或深浅不同就另画", async () => {
    const paint = vi.fn(async (j: CoverJob) => image(j));
    const queue = new CoverQueue(paint);
    const [a, b] = await Promise.all([queue.request(job("一")).image, queue.request(job("一")).image]);
    expect(a).toBe(b);
    expect(await queue.request(job("一")).image).toBe(a);
    expect(paint).toHaveBeenCalledTimes(1);
    await queue.request(job("一", { width: 20 })).image;
    await queue.request(job("一", { light: false })).image;
    expect(paint).toHaveBeenCalledTimes(3);
  });

  it("还没轮到就没人要了的不画；还有别人要的照画", async () => {
    const { started, paint, settle } = manualPainter();
    const queue = new CoverQueue(paint);
    queue.request(job("一"));
    const gone = queue.request(job("二"));
    const shared = queue.request(job("三"));
    queue.request(job("三"));
    gone.cancel();
    shared.cancel();
    shared.cancel(); // 多取消一次不算数
    await settle();
    expect(await gone.image).toBeUndefined();
    expect(started).toEqual(["一", "三"]);
  });

  it("画不成时给空，不留着，下次再画", async () => {
    const paint = vi.fn(async (j: CoverJob) => image(j)).mockRejectedValueOnce(new Error("坏了"));
    const queue = new CoverQueue(paint);
    expect(await queue.request(job("一")).image).toBeUndefined();
    expect(await queue.request(job("一")).image).toBeDefined();
  });

  it("留着的太多时丢掉最久没用的", async () => {
    const paint = vi.fn(async (j: CoverJob) => image(j));
    const queue = new CoverQueue(paint, 250); // 一张 100，留得下两张
    const first = (await queue.request(job("一")).image) as ReturnType<typeof image>;
    const second = (await queue.request(job("二")).image) as ReturnType<typeof image>;
    await queue.request(job("一")).image; // 又用了一次
    await queue.request(job("三")).image;
    await new Promise((r) => setTimeout(r));
    expect(second.close).toHaveBeenCalled();
    expect(first.close).not.toHaveBeenCalled();
    await queue.request(job("一")).image;
    expect(paint).toHaveBeenCalledTimes(3);
  });
});
