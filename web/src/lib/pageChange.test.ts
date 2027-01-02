import { expect, it } from "vitest";
import { leavesPage } from "./pageChange";

it("换路径、换参数要等；只换锚点、点自己不用等", () => {
  const from = "http://localhost/me?a=1#bank";
  expect(leavesPage("/history", from)).toBe(true);
  expect(leavesPage("/me?a=2", from)).toBe(true);
  expect(leavesPage("/me?a=1#look", from)).toBe(false);
  expect(leavesPage("http://localhost/me?a=1", from)).toBe(false);
});
