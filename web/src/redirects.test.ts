import { unstable_getResponseFromNextConfig as respond } from "next/experimental/testing/server";
import { describe, expect, it } from "vitest";
import nextConfig from "../next.config";

/** 打开一个地址，被送到哪；没有被送走时是 null。 */
async function sentTo(path: string) {
  const res = await respond({ url: `https://melete.example${path}`, nextConfig });
  const to = res.headers.get("location");
  return to && [res.status, to.replace("https://melete.example", "")];
}

describe("挪走了的页面，旧链接照样到对的地方", () => {
  it("设置并进了「我的」：带着的参数一起过去。# 后面的由浏览器自己带上，所以去处不能自带一个", async () => {
    expect(await sentTo("/settings")).toEqual([307, "/me"]);
    expect(await sentTo("/settings?n=fail")).toEqual([307, "/me?n=fail"]);
  });

  it("设置底下的几个接口不受影响", async () => {
    for (const path of ["/settings/bank", "/settings/language", "/settings/language-form"]) expect(await sentTo(path)).toBeNull();
  });

  it("用密码登录并进了登录页：回到哪、没成的原因一起过去", async () => {
    expect(await sentTo("/auth/login/password?return=%2Fme&error=invalid_credentials")).toEqual([307, "/auth/login?return=%2Fme&error=invalid_credentials"]);
    expect(await sentTo("/auth/login")).toBeNull();
  });
});
