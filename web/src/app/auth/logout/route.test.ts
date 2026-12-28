import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const session = vi.hoisted(() => ({
  readRefreshToken: vi.fn<() => Promise<string | null>>(),
  clearSession: vi.fn(),
  logAuth: vi.fn(),
}));
vi.mock("@/lib/session", () => session);

import { GET } from "./route";

const visit = () => GET(new Request("https://web.example.test/auth/logout"));

describe("登出", () => {
  const api = vi.fn<typeof fetch>();

  beforeEach(() => {
    vi.stubEnv("MELETE_WEB_ORIGIN", "https://web.example.test");
    // 登出不经过任何上游：这两项没有也要能登出
    vi.stubEnv("MELETE_OIDC_ISSUER", undefined);
    vi.stubEnv("MELETE_OIDC_CLIENT_ID", undefined);
    vi.stubGlobal("fetch", api.mockResolvedValue(new Response(null, { status: 204 })));
  });
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.clearAllMocks();
  });

  it("吊销会话、清掉 cookie，直接回自己的首页", async () => {
    session.readRefreshToken.mockResolvedValue("refresh-1");
    const res = await visit();
    expect(res.headers.get("location")).toBe("https://web.example.test/");
    expect(session.clearSession).toHaveBeenCalledWith(res);
    expect(api).toHaveBeenCalledOnce();
    const [url, init] = api.mock.calls[0];
    expect(String(url)).toMatch(/\/auth\/logout$/);
    expect(JSON.parse(String(init?.body))).toEqual({ refreshToken: "refresh-1" });
  });

  it("本来就没登录、或吊销失败，也照样回首页", async () => {
    session.readRefreshToken.mockResolvedValue(null);
    expect((await visit()).headers.get("location")).toBe("https://web.example.test/");
    expect(api).not.toHaveBeenCalled();

    session.readRefreshToken.mockResolvedValue("refresh-1");
    api.mockRejectedValueOnce(new Error("down"));
    vi.spyOn(console, "error").mockImplementation(() => {});
    expect((await visit()).headers.get("location")).toBe("https://web.example.test/");
  });
});
