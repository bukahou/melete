"use client";

import Link from "next/link";
import { useTranslations } from "next-intl";
import type { QuestionItem } from "@/lib/questionSet";
import { BookmarkToggle } from "./BookmarkToggle";
import { CoverArt } from "./cover/CoverArt";

/**
 * 一行题目：封面 · 题干（最多两行）· 题号与考点 · 上次对错 · 收藏。收藏之外整行能点。
 * href 没有 = 这题已经不在这份列表里了（刚取消收藏）：留在原处变淡，再点一下收藏就回来。
 * position：在一个考点自己的页面里，封面与考点行行都一样，改成写这是第几题。
 */
export function QuestionRow({ item, href, position, onBookmark }: {
  item: QuestionItem; href?: string; position?: number; onBookmark?: (id: number, on: boolean) => void;
}) {
  const t = useTranslations("practice");
  const state = !href ? "gone" : item.last === true ? "right" : item.last === false ? "wrong" : "none";
  const about = position != null ? [t("rowPosition", { n: position }), `#${item.no}`] : [`#${item.no}`, item.topic?.name];
  const body = (
    <>
      {position == null && <span className="row-cover"><CoverArt cover={item.topic?.cover} framing="wide" /></span>}
      <span>
        <span className="row-stem">{item.stem}</span>
        <small className="num">{about.filter(Boolean).join(" · ")}{item.retired && <span className="retired-tag">{t("retired")}</span>}</small>
      </span>
      <em className={state}>{t({ gone: "unmarked", right: "lastRight", wrong: "lastWrong", none: "lastNone" }[state] as "lastRight")}</em>
    </>
  );
  return (
    <li className={`question-row ${href ? "" : "gone"}`}>
      {href ? <Link href={href} prefetch={false}>{body}</Link> : <div>{body}</div>}
      <BookmarkToggle questionId={item.id} initial={item.bookmarked} look="icon" onChange={(on) => onBookmark?.(item.id, on)} />
    </li>
  );
}
