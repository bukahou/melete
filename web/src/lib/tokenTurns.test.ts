import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { TokenPair } from "./session-core";
import { takeOnlyTurn, takeTurn } from "./tokenTurns";

const pairOf = (n: string): TokenPair => ({ accessToken: `access-${n}`, refreshToken: `refresh-${n}`, expiresIn: 900, accountId: "id", display: "我" });
/** 每个用例用自己的令牌：记着的东西是全进程一份 */
let id = 0;
const fresh = () => `token-${++id}`;

describe("同一个登录的令牌一次只换一张", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  /** 像接口那样：同一张令牌只换得出一次 */
  const renew = (token: string, api: (token: string) => Promise<TokenPair>) =>
    takeTurn(token, async (latest, replaced) => {
      if (latest) return latest;
      const next = await api(token);
      replaced(next);
      return next;
    });

  it("几个标签页同时来续期：只问接口一次，都拿到同一对", async () => {
    const token = fresh();
    const api = vi.fn(async () => { await vi.advanceTimersByTimeAsync(5); return pairOf(`${token}-next`); });
    const got = await Promise.all([1, 2, 3].map(() => renew(token, api)));
    expect(api).toHaveBeenCalledOnce();
    expect(new Set(got.map((p) => p.refreshToken))).toEqual(new Set([`refresh-${token}-next`]));
  });

  it("一边正在确认本人（换掉令牌），另一边来续期：等它做完，拿到刚换好的", async () => {
    const token = fresh();
    const order: string[] = [];
    let finish = () => {};
    const reauth = takeTurn(token, async (_, replaced) => {
      order.push("确认开始");
      await new Promise<void>((r) => { finish = r; });
      replaced(pairOf(`${token}-confirmed`));
      order.push("确认做完");
    });
    const api = vi.fn(async () => pairOf("wrong"));
    const renewal = renew(token, api).then((p) => { order.push("续期"); return p; });
    await vi.advanceTimersByTimeAsync(50);
    expect(order).toEqual(["确认开始"]);
    finish();
    expect((await renewal).refreshToken).toBe(`refresh-${token}-confirmed`);
    await reauth;
    expect(order).toEqual(["确认开始", "确认做完", "续期"]);
    expect(api).not.toHaveBeenCalled();
  });

  it("换了两次的，拿最早那张来也认得出最新的；拿着最新那张来的，照常去续", async () => {
    const token = fresh();
    const [first, second] = [pairOf(`${token}-1`), pairOf(`${token}-2`)];
    await renew(token, async () => first);
    await takeTurn(first.refreshToken, async (latest, replaced) => { expect(latest).toBeNull(); replaced(second); });
    expect(await renew(token, async () => pairOf("wrong"))).toBe(second);
    const api = vi.fn(async () => pairOf(`${token}-3`));
    expect((await renew(second.refreshToken, api)).refreshToken).toBe(`refresh-${token}-3`);
    expect(api).toHaveBeenCalledWith(second.refreshToken);
  });

  it("过一会儿就忘掉，⛔ 有人不停来拿也不延长：不然接口认不出被偷的旧令牌", async () => {
    const token = fresh();
    await renew(token, async () => pairOf(`${token}-next`));
    const api = vi.fn(async () => pairOf(`${token}-replayed`));
    for (let i = 0; i < 3; i++) {
      await vi.advanceTimersByTimeAsync(50_000);
      await renew(token, api);
    }
    expect(api).toHaveBeenCalledOnce();
  });

  it("只该用一次的票：同时来的拿到同一对；换完就不再认，之后拿它来的由接口去判", async () => {
    const ticket = fresh();
    const redeem = (api: (token: string) => Promise<TokenPair>) =>
      takeOnlyTurn(ticket, async (latest, replaced) => {
        if (latest) return latest;
        const next = await api(ticket);
        replaced(next);
        return next;
      });
    const first = pairOf(`${ticket}-first`);
    const api = vi.fn(async () => { await vi.advanceTimersByTimeAsync(5); return first; });
    expect(await Promise.all([redeem(api), redeem(api)])).toEqual([first, first]);
    expect(api).toHaveBeenCalledOnce();

    const replayed = vi.fn(async () => { throw new Error("接口认出是重放"); });
    await expect(renew(ticket, replayed)).rejects.toThrow("重放");
    expect(replayed).toHaveBeenCalledWith(ticket);
    // 换到的那一对照常排队，不受影响
    expect((await renew(first.refreshToken, async () => pairOf(`${ticket}-second`))).refreshToken).toBe(`refresh-${ticket}-second`);
  });

  it("前一个出错，不连累后一个", async () => {
    const token = fresh();
    const broken = renew(token, async () => { throw new Error("断线"); });
    const next = renew(token, async () => pairOf(`${token}-next`));
    await expect(broken).rejects.toThrow("断线");
    expect((await next).refreshToken).toBe(`refresh-${token}-next`);
  });
});
