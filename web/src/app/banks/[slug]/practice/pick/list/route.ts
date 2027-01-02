import { NextResponse } from "next/server";
import { unstable_rethrow } from "next/navigation";
import { listBankTags, listQuestions, listQuestionStatuses } from "@/lib/api";
import { listParams } from "@/lib/drillSpec";
import { pickContextFromForm } from "@/lib/pickForm";
import { LIST_PAGE, marksOf, topicLookup, toQuestionItem } from "@/lib/questionSet";

/** 自选条件与书签的题目，一次一页。查询串就是那一页地址里的条件：第 offset 行 = 做题页的第 offset 题。第一页另带整批每道题的对错（marks），画数字格用。 */
export async function GET(req: Request, { params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const q = new URL(req.url).searchParams;
  const offset = Math.max(0, Number(q.get("offset")) || 0);
  try {
    // fresh：刚答完回来就该看到新的对错
    const params = listParams(pickContextFromForm(q));
    const [page, topics, statuses] = await Promise.all([
      listQuestions(slug, { ...params, limit: LIST_PAGE, offset, fresh: true }), listBankTags(slug, "topic"), offset === 0 ? listQuestionStatuses(slug, params) : undefined,
    ]);
    const topicOf = topicLookup(topics);
    return NextResponse.json({ total: page.total, items: page.items.map((x) => toQuestionItem(x, topicOf)), marks: statuses && marksOf(statuses) }, { headers: { "cache-control": "no-store" } });
  } catch (e) {
    unstable_rethrow(e); // ⚠️ 会话过期时 api.ts 会发起「去续期」的重定向，放行它
    return NextResponse.json({ error: "list failed" }, { status: 502 });
  }
}
