import { NextResponse } from "next/server";
import { unstable_rethrow } from "next/navigation";
import { contextFromSearch } from "@/lib/drillSpec";
import { loadRound } from "@/lib/round";

/** 「这一轮」做到哪了：记下一次作答之后，做题页来取一遍新的数。查询串就是做题页自己的那一串。 */
export async function GET(req: Request, { params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const q = new URL(req.url).searchParams;
  try {
    const round = await loadRound(slug, contextFromSearch(Object.fromEntries(q)), Number(q.get("total")) || 0);
    return NextResponse.json(round ?? null, { headers: { "cache-control": "no-store" } });
  } catch (e) {
    unstable_rethrow(e); // ⚠️ 会话过期时 api.ts 会发起「去续期」的重定向，放行它
    return NextResponse.json({ error: "round failed" }, { status: 502 });
  }
}
