import { NextResponse } from "next/server";
import { unstable_rethrow } from "next/navigation";
import { listQuestions } from "@/lib/api";
import { listParams } from "@/lib/drillSpec";
import { pickContextFromForm } from "@/lib/pickForm";
import { toQuestionItem } from "@/lib/questionSet";

const PAGE = 50;

/** 自选条件与书签的题目，一次一页。查询串就是那一页地址里的条件：第 offset 行 = 做题页的第 offset 题。 */
export async function GET(req: Request, { params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const q = new URL(req.url).searchParams;
  const offset = Math.max(0, Number(q.get("offset")) || 0);
  try {
    // fresh：刚答完回来就该看到新的对错
    const page = await listQuestions(slug, { ...listParams(pickContextFromForm(q)), limit: PAGE, offset, fresh: true });
    return NextResponse.json({ total: page.total, items: page.items.map(toQuestionItem) }, { headers: { "cache-control": "no-store" } });
  } catch (e) {
    unstable_rethrow(e); // ⚠️ 会话过期时 api.ts 会发起「去续期」的重定向，放行它
    return NextResponse.json({ error: "list failed" }, { status: 502 });
  }
}
