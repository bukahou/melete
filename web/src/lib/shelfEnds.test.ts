import { expect, it } from "vitest";
import { shelfEnds } from "./shelfEnds";

it("横着翻的一排：两头各自停用，一屏放得下就两头都停", () => {
  const at = (scrollLeft: number, scrollWidth = 1000) => shelfEnds({ scrollLeft, clientWidth: 400, scrollWidth });
  expect(at(0)).toEqual({ atStart: true, atEnd: false });
  expect(at(300)).toEqual({ atStart: false, atEnd: false });
  expect(at(600)).toEqual({ atStart: false, atEnd: true });
  expect(at(599.5)).toEqual({ atStart: false, atEnd: true }); // 缩放过的屏幕上，滚到头时位置常差半个像素
  expect(at(0, 400)).toEqual({ atStart: true, atEnd: true });
});
