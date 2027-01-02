import { NextResponse } from "next/server";
import { unstable_rethrow } from "next/navigation";
import { resolveLocale } from "@/i18n/resolve";
import { ApiError } from "@/lib/api";
import { loadTermQuestions, loadTermSheet } from "@/lib/termSheet";

/** 用语集里点开的那一张（?term=），或者它的题再往后一页（&offset=）。 */
export async function GET(req: Request, { params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const q = new URL(req.url).searchParams;
  const id = Number(q.get("term")), offset = Number(q.get("offset")) || 0;
  if (!Number.isInteger(id) || id <= 0) return NextResponse.json({ error: "bad term" }, { status: 400 });
  try {
    const found = offset > 0 ? await loadTermQuestions(slug, id, offset) : await loadTermSheet(slug, id, await resolveLocale());
    return found ? NextResponse.json(found, { headers: { "cache-control": "no-store" } }) : NextResponse.json({ error: "not found" }, { status: 404 });
  } catch (e) {
    unstable_rethrow(e); // ⚠️ 会话过期时 api.ts 会发起「去续期」的重定向，放行它
    return NextResponse.json({ error: "sheet failed" }, { status: e instanceof ApiError && e.status === 404 ? 404 : 502 });
  }
}
