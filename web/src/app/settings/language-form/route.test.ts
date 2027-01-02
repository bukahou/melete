import { describe, expect, it, vi } from "vitest";

vi.mock("@/lib/auth", () => ({ oidc: { origin: "https://melete.example" } }));
const { POST } = await import("./route");

async function change(fields: Record<string, string>) {
  const res = await POST(new Request("https://melete.example/settings/language-form", { method: "POST", body: new URLSearchParams(fields) }));
  return { to: res.headers.get("location"), cookie: res.cookies.get("melete_locale")?.value, status: res.status };
}

describe("没有脚本时换语言", () => {
  it("记下选的，回到原来那一页，带着的参数还在", async () => {
    expect(await change({ locale: "ja", return: "/auth/login?return=%2Fme" })).toEqual({ status: 303, to: "https://melete.example/auth/login?return=%2Fme", cookie: "ja" });
  });

  it("外站的地址丢掉", async () => {
    for (const away of ["https://evil.example/", "//evil.example", "/\\evil.example", ""]) expect((await change({ locale: "zh", return: away })).to).toBe("https://melete.example/me");
  });

  it("没有的语言不记", async () => {
    expect(await change({ locale: "xx", return: "/me" })).toEqual({ status: 303, to: "https://melete.example/me", cookie: undefined });
  });
});
