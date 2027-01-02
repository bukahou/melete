import type { CoverSpec, Framing } from "./paintCover";

/** 要画的一张：画什么、多大（像素）、深浅。 */
export type CoverJob = CoverSpec & { framing: Framing; width: number; height: number; light: boolean };
export type CoverImage = HTMLCanvasElement | ImageBitmap;
/** 真正动笔的那一边：后台线程，或者页面自己。 */
export type CoverPainter = (job: CoverJob) => Promise<CoverImage>;

type Entry = { job: CoverJob; waiting: number; started: boolean; image: Promise<CoverImage | undefined>; settle: (image: CoverImage | undefined) => void; done?: CoverImage };

const jobKey = (j: CoverJob) => [j.motif, j.hue, j.seed, j.framing, j.width, j.height, j.light].join("|");

/**
 * 排队画封面：一次只画一张；同一张、同一尺寸只画一次，画好的留着。
 * 没人要了的（滚过去了、离开页面了）还没轮到就不画。
 */
export class CoverQueue {
  private readonly entries = new Map<string, Entry>();
  private readonly line: Entry[] = [];
  private busy = false;
  private keptPixels = 0;

  /** maxPixels：画好的最多留多少像素，超了丢掉最久没用的。 */
  constructor(private readonly paint: CoverPainter, private readonly maxPixels = 24_000_000) {}

  /** image 在画不成、或者轮到之前就取消时是 undefined。 */
  request(job: CoverJob): { image: Promise<CoverImage | undefined>; cancel: () => void } {
    const key = jobKey(job);
    let entry = this.entries.get(key);
    if (entry) {
      this.entries.delete(key); // 放回最后：刚用过的最晚被丢
    } else {
      let settle: Entry["settle"] = () => undefined;
      const image = new Promise<CoverImage | undefined>((resolve) => { settle = resolve; });
      entry = { job, waiting: 0, started: false, image, settle };
      this.line.push(entry);
    }
    this.entries.set(key, entry);
    entry.waiting++;
    void this.run();

    const mine = entry;
    let cancelled = false;
    return {
      image: mine.image,
      cancel: () => {
        if (cancelled) return;
        cancelled = true;
        mine.waiting--;
        if (mine.waiting > 0 || mine.started) return;
        this.line.splice(this.line.indexOf(mine), 1);
        this.entries.delete(key);
        mine.settle(undefined);
      },
    };
  }

  private async run(): Promise<void> {
    if (this.busy) return;
    this.busy = true;
    for (let next = this.line.shift(); next; next = this.line.shift()) {
      next.started = true;
      const image = await this.paint(next.job).catch(() => undefined);
      next.settle(image);
      if (image) this.keep(next, image);
      else this.entries.delete(jobKey(next.job)); // 没画成的不留着，下次再试
    }
    this.busy = false;
  }

  private keep(entry: Entry, image: CoverImage): void {
    entry.done = image;
    this.keptPixels += image.width * image.height;
    for (const [key, old] of this.entries) {
      if (this.keptPixels <= this.maxPixels) return;
      if (!old.done || old === entry) continue;
      this.keptPixels -= old.done.width * old.done.height;
      if ("close" in old.done) old.done.close();
      this.entries.delete(key);
    }
  }
}
