/** 隔多久看一次路由接管了没有，最多看多少次（合起来五秒）。 */
const RETRY_MS = 20;
const MAX_TRIES = 250;

/**
 * 只改地址栏，⛔ 不重新取页面。Next 认得 history 上的这两个动作，useSearchParams 会跟着变。
 *
 * ⚠️ Next 要等第一次画完才接管 history，而页面上的东西这时已经点得动了。在这之间改的地址它不知道：
 *   地址变了、画面没变；之后它自己更新时，还会把地址改回旧的。所以没听见的要等它接管了再说一遍。
 *   听没听见看记录里的 state：接管之后它会放上自己的东西，没接管时就是我们给的 null。
 */
export function changeAddress(url: string, how: "push" | "replace" = "replace"): void {
  window.history[how === "push" ? "pushState" : "replaceState"](null, "", url);
  repeatUntilHeard(window.location.href, MAX_TRIES);
}

function repeatUntilHeard(href: string, triesLeft: number): void {
  if (window.history.state !== null || triesLeft === 0) return;
  setTimeout(() => {
    if (window.location.href !== href || window.history.state !== null) return; // 又改了别的，由那一次负责
    window.history.replaceState(null, "", href);
    repeatUntilHeard(href, triesLeft - 1);
  }, RETRY_MS);
}
