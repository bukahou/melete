import type { TokenPair } from "./session-core";

/**
 * 同一个登录的令牌，一次只换一张；刚换下的那张在一小段时间里还认得出换成了哪一张。
 *
 * 一个浏览器的几个标签页共用一份 cookie，会同时拿着同一张续期令牌来：
 *   · 一边在确认本人 / 验证邮箱（接口当场换一张新的，旧的马上作废），另一边拿旧的来续期 ⇒ 被拒，把刚换好的登录弄掉；
 *     两边的回答前后脚到，后写进 cookie 的还可能是已经作废的那张。这一种接口帮不上忙，只能在这里排队；
 *   · 两边都去续期：接口一分钟之内给的是同一张，不排队也不会掉线。排在这里是少问一次，也不靠那一分钟。
 * 后到的直接拿刚换好的那一张，不再去问接口。
 *
 * ⚠️ 只在本进程的内存里。网页有几个副本、两边落在两个副本上时：都去续期的没有事；撞上确认本人 / 验证邮箱的，
 *   最坏是这一台要重新登录（见 proxy.ts 的「再看一眼」），不连累别的设备。
 * ⚠️ KEEP_MS 是「换下之后」的时长，⛔ 不因为有人来拿而延长：不然偷到旧令牌的人每次都能跟着换到最新的，接口的重放检测就没用了。
 */
const KEEP_MS = 2 * 60_000;
const MAX_LINES = 5_000;

interface Line {
  /** 排队的最后一个 */
  tail: Promise<unknown>;
  waiting: number;
  /** 这个登录最近一次换到的；null = 还没换过 */
  latest: TokenPair | null;
  changedAt: number;
}

// proxy 与各个 route 是分开打包的，模块级变量各有一份；挂在 globalThis 上才是同一份
const SHARED = Symbol.for("melete.tokenTurns");
const holder = globalThis as unknown as Record<symbol, Map<string, Line> | undefined>;
const lines: Map<string, Line> = (holder[SHARED] ??= new Map());

/**
 * 轮到这个登录时执行 work。
 *
 * @param latest 这张续期令牌已经被换掉时，换成的那一对；null = 它就是最新的
 * @param replaced 接口换了新的一对，在这里报到
 */
export function takeTurn<T>(refreshToken: string, work: (latest: TokenPair | null, replaced: (next: TokenPair) => void) => Promise<T>): Promise<T> {
  const line = lineOf(refreshToken);
  line.waiting++;
  const result = line.tail.then(() => {
    const latest = line.latest?.refreshToken === refreshToken ? null : line.latest;
    return work(latest, (next) => {
      line.latest = next;
      line.changedAt = Date.now();
      lines.set(next.refreshToken, line);
    });
  });
  const done = () => { line.waiting--; };
  line.tail = result.then(done, done);
  return result;
}

/**
 * 同 takeTurn，用在只该用一次的令牌上（登录回来时网址里带的票）：换完、没有人在等了，马上不再认它。
 *
 * 网址会留在浏览器记录里，⛔ 不能像 cookie 里的令牌那样再认两分钟：之后谁拿着它来，都要由接口去认出是重放。
 * 同时来的几个仍在排队里，拿到同一对。
 */
export function takeOnlyTurn<T>(ticket: string, work: Parameters<typeof takeTurn<T>>[1]): Promise<T> {
  return takeTurn(ticket, work).finally(() => {
    if (lines.get(ticket)?.waiting === 0) lines.delete(ticket);
  });
}

function lineOf(refreshToken: string): Line {
  forgetOld();
  let line = lines.get(refreshToken);
  if (!line) {
    line = { tail: Promise.resolve(), waiting: 0, latest: null, changedAt: Date.now() };
    lines.set(refreshToken, line);
  }
  return line;
}

function forgetOld(): void {
  const before = Date.now() - KEEP_MS;
  for (const [token, line] of lines) {
    if (line.waiting === 0 && (line.changedAt < before || lines.size > MAX_LINES)) lines.delete(token);
  }
}
