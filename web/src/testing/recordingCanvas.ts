import type { CoverContext } from "@/lib/cover/pen";

/** 假画布：不画，只把每一笔记下来。两次的记录一样 = 画出来一样。 */
export function recordingCanvas(width: number, height: number) {
  const strokes: string[] = [];
  const write = (name: string, args: unknown[]) => strokes.push(`${name}(${args.map((a) => (typeof a === "object" ? "画布" : a)).join(",")})`);
  const ctx = new Proxy({ canvas: { width, height } } as Record<string, unknown>, {
    get(target, name: string) {
      if (name in target) return target[name];
      if (name === "createRadialGradient" || name === "createLinearGradient") {
        return (...args: unknown[]) => {
          write(name, args);
          return { addColorStop: (...stop: unknown[]) => write("addColorStop", stop) };
        };
      }
      return (...args: unknown[]) => write(name, args);
    },
    set(_target, name: string, value: unknown) {
      write(name, [value]);
      return true;
    },
  });
  return { ctx: ctx as unknown as CoverContext, strokes, scratch: () => ({ getContext: () => recordingCanvas(8, 8).ctx }) as unknown as HTMLCanvasElement };
}
