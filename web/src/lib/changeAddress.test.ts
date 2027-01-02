import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { changeAddress } from "./changeAddress";

/**
 * 假的浏览器历史与路由。路由接管之后，改地址它听得见（heard），并在记录里放上自己的东西；
 * 接管之前走的是浏览器原来的那个，它不知道。
 */
function fakeBrowser() {
  const heard: string[] = [];
  const entries: { url: string; state: unknown }[] = [{ url: "/glossary", state: { ofRouter: true } }];
  let inCharge = false;
  const write = (how: "push" | "replace") => (_: unknown, __: string, url: string) => {
    if (how === "replace") entries.pop();
    entries.push({ url, state: inCharge ? {} : null });
    if (inCharge) heard.push(url);
  };
  const history = { pushState: write("push"), replaceState: write("replace"), get state() { return entries.at(-1)!.state; } };
  vi.stubGlobal("window", { history, location: { get href() { return entries.at(-1)!.url; } } });
  return { heard, urls: () => entries.map((e) => e.url), takeOver: () => { inCharge = true; } };
}

describe("改地址", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); });

  it("路由已经接管：说一遍就够，⛔ 不多改一次", () => {
    const page = fakeBrowser();
    page.takeOver();
    changeAddress("/glossary?term=1", "push");
    vi.runAllTimers();
    expect([page.heard, page.urls()]).toEqual([["/glossary?term=1"], ["/glossary", "/glossary?term=1"]]);
  });

  it("页面刚能点、路由还没接管时点的：接管之后补说一遍，历史里 ⛔ 不多一条", () => {
    const page = fakeBrowser();
    changeAddress("/glossary?term=1", "push");
    vi.advanceTimersByTime(100);
    expect(page.heard).toEqual([]);
    page.takeOver();
    vi.runAllTimers();
    expect([page.heard, page.urls()]).toEqual([["/glossary?term=1"], ["/glossary", "/glossary?term=1"]]);
  });

  it("等的时候又点了别的：只补说最后那个", () => {
    const page = fakeBrowser();
    changeAddress("/glossary?term=1", "push");
    changeAddress("/glossary?term=2", "push");
    page.takeOver();
    vi.runAllTimers();
    expect(page.heard).toEqual(["/glossary?term=2"]);
  });

  it("一直没有路由来接管：过一阵就不等了", () => {
    fakeBrowser();
    changeAddress("/glossary?term=1");
    vi.runAllTimers();
    expect(vi.getTimerCount()).toBe(0);
  });
});
