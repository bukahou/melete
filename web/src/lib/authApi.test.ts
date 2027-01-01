import { afterEach, describe, expect, it, vi } from "vitest";
import { postAuth } from "./authApi";

const sent = async (visitor: Record<string, string>) => {
  const api = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", api);
  await postAuth("/auth/logout", { refreshToken: "r" }, new Headers(visitor));
  const [url, init] = api.mock.calls[0];
  return { url: String(url), method: init?.method, body: JSON.parse(String(init?.body)), headers: new Headers(init?.headers) };
};

describe("替浏览器调认证接口", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("把访客的地址原样转交", async () => {
    const { url, method, body, headers } = await sent({ "CF-Connecting-IP": "2001:db8:1:2:3:4:5:6" });
    expect(url).toMatch(/\/auth\/logout$/);
    expect(method).toBe("POST");
    expect(body).toEqual({ refreshToken: "r" });
    expect(headers.get("cf-connecting-ip")).toBe("2001:db8:1:2:3:4:5:6");
  });

  it("没有访客地址就不带，⛔ 不拿别的头或自己的地址顶替；别的头一概不转", async () => {
    const { headers } = await sent({ "x-forwarded-for": "203.0.113.7", "x-real-ip": "203.0.113.7", cookie: "melete_rt=secret" });
    expect([...headers.keys()]).toEqual(["content-type"]);
  });
});
