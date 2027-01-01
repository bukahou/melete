"use client";

import Link from "next/link";
import { useTranslations } from "next-intl";
import type { QuestionItem } from "@/lib/questionSet";
import { BookmarkToggle } from "./BookmarkToggle";

/**
 * 一行题目：题号 · 题干一行 · 上次对错 · 收藏。收藏之外整行能点。
 * href 没有 = 这题已经不在这份列表里了（刚取消收藏）：留在原处变淡，再点一下收藏就回来。
 */
export function QuestionRow({ item, href, onBookmark }: {
  item: QuestionItem; href?: string; onBookmark?: (id: number, on: boolean) => void;
}) {
  const t = useTranslations("practice");
  const state = !href ? "gone" : item.last === true ? "right" : item.last === false ? "wrong" : "none";
  const body = (
    <>
      <b>#{item.no}</b>
      <span>{item.stem}</span>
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
