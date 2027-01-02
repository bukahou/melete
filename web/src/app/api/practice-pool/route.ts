import { NextResponse } from "next/server";
import { chooseMyPracticePool } from "@/lib/api";
import { readAccessToken } from "@/lib/session";

/** 切换练全部的题还是只练精选 —— 浏览器 → 这里 → 后端，与 /api/bookmarks 同一个形状。 */
export async function PUT(req: Request) {
  const body: unknown = await req.json().catch(() => undefined);
  const featuredOnly = (body as { featuredOnly?: unknown } | undefined)?.featuredOnly;
  if (typeof featuredOnly !== "boolean") return NextResponse.json({ error: "bad body" }, { status: 400 });
  if (!(await readAccessToken())) return NextResponse.json({ error: "unauthenticated" }, { status: 401 });
  const res = await chooseMyPracticePool(featuredOnly);
  return res.ok ? new NextResponse(null, { status: 204 }) : NextResponse.json({ error: "failed" }, { status: res.status });
}
