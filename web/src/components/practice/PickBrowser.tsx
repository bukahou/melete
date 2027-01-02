"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { Play, Plus, Shuffle, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { changeAddress } from "@/lib/changeAddress";
import { drillHref } from "@/lib/drillSpec";
import { GRID_PAGE, gridPages } from "@/lib/gridPage";
import { pickContextFromForm, rangeValue, selectionOf, selectionQuery, type PickSelection } from "@/lib/pickForm";
import { cellsOfMarks, LIST_PAGE, type QuestionItem } from "@/lib/questionSet";
import { MarkLegend } from "../MarkLegend";
import { QuestionList, useRemovedBookmarks } from "../QuestionList";
import { FilterDialog, type FilterOption } from "./FilterDialog";
import { QuestionGrid } from "./QuestionGrid";

/** 一组可选条件。any 是没选时写什么（「全部考点」）。 */
export type Facet = { title: string; any: string; options: FilterOption[] };
/** 选项不多过这么多就直接摆出来，⛔ 不用再点开一层。 */
const INLINE_OPTIONS = 12;
type FacetKey = "topics" | "domains" | "range";

/**
 * 自选条件：左边挑条件，右边是符合的有几题，下面直接是题目；点一下条件，数和题目就跟着变。
 *
 * 条件写进地址：刷新、后退、从做题页退回来都还在。集合怎么定只在 pickForm 与 drillSpec 两处，
 * 列表第 i 行 = 做题页的第 i 题。
 */
export function PickBrowser({ slug, featuredOnly, initial, statuses, facets }: {
  slug: string;
  /** 现在只练精选：取题与出处都带上，⛔ 不写进这一页的地址 —— 它跟着账号走，旧地址里的会过期 */
  featuredOnly?: boolean;
  /** 进页时的查询串 */
  initial: string;
  statuses: { value: string; label: string }[];
  facets: Record<FacetKey, Facet>;
}) {
  const t = useTranslations("practice");
  const first = useMemo(() => pickContextFromForm(new URLSearchParams(initial)), [initial]);
  const [status, setStatus] = useState<string>(first.status ?? "all");
  const [picked, setPicked] = useState<PickSelection>(() => selectionOf(first, treeValues(facets.domains.options)));
  const [range, setRange] = useState(() => rangeValue(first));
  const [seed, setSeed] = useState(first.seed != null ? String(first.seed) : "");
  const [open, setOpen] = useState<FacetKey>();
  const [page, setPage] = useState(0);

  const query = useMemo(() => {
    const q = selectionQuery(picked);
    if (status !== "all") q.set("st", status);
    if (range) q.set("r", range);
    if (seed) q.set("seed", seed);
    return q.toString();
  }, [status, picked, range, seed]);
  const request = featuredOnly ? `${query}${query && "&"}f=1` : query;
  const context = useMemo(() => pickContextFromForm(new URLSearchParams(request)), [request]);
  const { removed, mark, reset } = useRemovedBookmarks(status === "bookmarked");
  const { items, total, marks: allMarks, state, more } = usePickedQuestions(slug, query, request, removed.size, reset);

  const selected: Record<FacetKey, string[]> = { ...picked, range: [range] };
  const toggle = (key: FacetKey, value: string) => {
    if (key === "range") return setRange(value);
    setPicked((now) => ({ ...now, [key]: now[key].includes(value) ? now[key].filter((v) => v !== value) : [...now[key], value] }));
  };
  const clearFacet = (key: FacetKey) => (key === "range" ? setRange("") : setPicked((now) => ({ ...now, [key]: [] })));
  const clear = () => { setStatus("all"); setPicked({ topics: [], domains: [] }); setRange(""); };
  const narrowed = status !== "all" || range !== "" || picked.topics.length + picked.domains.length > 0;
  const left = total == null ? undefined : total - removed.size;

  const marks = removed.size > 0 ? [...allMarks].filter((_, i) => !removed.has(items[i]?.id)).join("") : allMarks;
  const pages = gridPages(marks.length);
  const at = Math.min(page, Math.max(0, pages.length - 1));

  return (
    <>
      <div className="pick-split">
        <div className="panel pick-filters">
          <div role="group" aria-label={t("pickStatus")}>
            <h2>{t("pickStatus")}</h2>
            <div className="pills">
              {statuses.map((s) => <button key={s.value} type="button" className="pill" aria-pressed={status === s.value} onClick={() => setStatus(s.value)}>{s.label}</button>)}
            </div>
          </div>
          {(Object.keys(facets) as FacetKey[]).filter((k) => facets[k].options.length > 1).map((k) => {
            const { title, any, options } = facets[k];
            const chosen = selected[k].filter(Boolean);
            const inline = options.length <= INLINE_OPTIONS && options.every((o) => !o.children?.length);
            return (
              <div key={k} role="group" aria-label={title}>
                <h2>{title}</h2>
                <div className="pills">
                  <button type="button" className="pill" aria-pressed={chosen.length === 0} onClick={() => clearFacet(k)}>{any}</button>
                  {/* 选项少的直接摆出来；多的只摆选了的，点「选…」在弹出的清单里挑 */}
                  {(inline ? options.map((o) => o.value) : chosen).map((v) => (
                    <button key={v} type="button" className="pill" aria-pressed={chosen.includes(v)} onClick={() => toggle(k, v)}>
                      {nameOf(options, v) ?? v}{!inline && <X size={13} aria-hidden />}
                    </button>
                  ))}
                  {!inline && <button type="button" className="pill" aria-haspopup="dialog" onClick={() => setOpen(k)}><Plus size={14} aria-hidden />{t("pickChoose", { title })}</button>}
                </div>
              </div>
            );
          })}
        </div>
        <div className="panel pick-result">
          <h2>{t("pickMatchTitle")}</h2>
          <b className="display num" aria-live="polite">{left == null || state === "loading" ? "…" : t("pickCount", { n: left })}</b>
          {left != null && left > 0 && (
            <Link href={drillHref(slug, context)} prefetch={false} className="btn"><Play size={15} fill="currentColor" strokeWidth={0} aria-hidden />{t("startSet")}</Link>
          )}
          <div>
            <button type="button" className="filter-action" aria-pressed={seed !== ""} onClick={() => setSeed(seed ? "" : String(Math.floor(Math.random() * 2 ** 31)))}>
              <Shuffle size={15} aria-hidden />{t(seed ? "pickShuffled" : "pickShuffle")}
            </button>
            {narrowed && <button type="button" className="filter-action" onClick={clear}><X size={14} aria-hidden />{t("pickClear")}</button>}
          </div>
        </div>
      </div>
      <div aria-busy={state === "loading"} className={`min-h-80 transition-opacity ${state === "loading" ? "opacity-60" : ""}`}>
        {state === "failed" && items.length === 0 ? (
          <p className="empty-box">{t("pickFailed")}</p>
        ) : left === 0 && removed.size === 0 && state === "ready" ? (
          <div className="empty-box">
            <b>{t("pickNone")}</b>{t("pickNoneHint")}
            {narrowed && <div className="mt-4"><button type="button" className="btn-quiet" onClick={clear}>{t("pickClear")}</button></div>}
          </div>
        ) : (
          <>
            {marks.length > 0 && (
              <section className="home-section">
                <div className="section-head"><h2>{t("choose")}</h2><MarkLegend inHead /></div>
                {pages.length > 0 && (
                  <div className="pills" role="group" aria-label={t("gridPages")}>
                    {pages.map((x) => <button key={x.page} type="button" className="pill num" aria-pressed={x.page === at} onClick={() => setPage(x.page)}>{t("gridPage", x)}</button>)}
                  </div>
                )}
                <QuestionGrid slug={slug} context={context} cells={cellsOfMarks(marks, at * GRID_PAGE)} />
              </section>
            )}
            {items.length > 0 && (
              <section className="home-section">
                <div className="section-head"><h2>{t("questionsTitle")}</h2></div>
                <QuestionList slug={slug} context={context} items={items} removed={removed} onBookmark={mark} />
              </section>
            )}
          </>
        )}
        {total != null && items.length < total && items.length > 0 && (
          <button type="button" className="list-more" onClick={more}>{t(state === "failed" ? "listFailed" : "listMore", { n: total - items.length })}</button>
        )}
      </div>
      {open && (
        <FilterDialog title={facets[open].title} summary={left == null || state === "loading" ? "…" : t("pickMatchPlain", { n: left })}
                      options={open === "range" ? [{ value: "", label: facets.range.any }, ...facets.range.options] : facets[open].options}
                      selected={selected[open]} multiple={open !== "range"} onToggle={(v) => toggle(open, v)} onClose={() => setOpen(undefined)} />
      )}
    </>
  );
}

const treeValues = (options: FilterOption[]) => options.flatMap((o) => [o.value, ...(o.children ?? []).map((c) => c.value)]);

const nameOf = (options: FilterOption[], value: string) =>
  options.flatMap((o) => [o, ...(o.children ?? [])]).find((o) => o.value === value)?.label;

type Listed = { key: string; items: QuestionItem[]; total: number; /** 整批每道题的对错，第 i 个字是第 i 题 */ marks: string };

/** 上一次列出来的那一批。用浏览器的后退回来时先摆出它，页面够高，才回得到刚才看的那一行。 */
let lastListed: Listed | undefined;

/** 条件变了就重新取，并把条件（query）写进地址。request 是取题用的，比它多一个「只要精选」。晚到的旧结果作废：连点几下时它会盖掉新的。 */
function usePickedQuestions(slug: string, query: string, request: string, removed: number, onReload: () => void) {
  const key = `${slug}?${request}`;
  const [listed, setListed] = useState<Listed | undefined>(() => (lastListed?.key === key ? lastListed : undefined));
  const [state, setState] = useState<"loading" | "ready" | "failed">("loading");

  useEffect(() => {
    const search = query ? `?${query}` : "";
    // 没变就不写：多写一次，后退回来时的滚动位置就没了
    if (search !== window.location.search) changeAddress(search || window.location.pathname);
    const ctl = new AbortController();
    setState("loading");
    // 后退回来的：刚才列到第几页就重新取到第几页，做过的题对错已经变了
    const pages = lastListed?.key === key ? Math.max(1, Math.ceil(lastListed.items.length / LIST_PAGE)) : 1;
    Promise.all(Array.from({ length: pages }, (_, i) => fetchPage(slug, request, i * LIST_PAGE, ctl.signal)))
      .then((got) => { setListed({ key, items: got.flatMap((p) => p.items), total: got[0].total, marks: got[0].marks ?? "" }); onReload(); setState("ready"); })
      .catch(() => { if (!ctl.signal.aborted) { setListed(undefined); setState("failed"); } });
    return () => ctl.abort();
  }, [slug, query, request, key, onReload]);
  useEffect(() => { lastListed = listed; }, [listed]);

  const items = listed?.items ?? NOTHING;
  async function more() {
    try {
      // 当场取消收藏的已经不在集合里了，接着取的位置要跟着往前
      const page = await fetchPage(slug, request, items.length - removed);
      setListed((now) => now && { ...now, items: [...now.items, ...page.items.filter((q) => !now.items.some((x) => x.id === q.id))] });
      setState("ready");
    } catch {
      setState("failed");
    }
  }
  return { items, total: listed?.total, marks: listed?.marks ?? "", state, more };
}

const NOTHING: QuestionItem[] = [];

export async function fetchPage(slug: string, query: string, offset: number, signal?: AbortSignal): Promise<{ total: number; items: QuestionItem[]; marks?: string }> {
  const res = await fetch(`/banks/${slug}/practice/pick/list?${query}&offset=${offset}`, { signal });
  if (!res.ok) throw new Error(String(res.status));
  return res.json();
}
