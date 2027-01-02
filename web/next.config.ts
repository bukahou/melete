import type { NextConfig } from "next";
import createNextIntlPlugin from "next-intl/plugin";

// 指向自定义位置的 request 配置（默认约定是 ./i18n/request.ts，本仓放在 src/i18n 下）
const withNextIntl = createNextIntlPlugin("./src/i18n/request.ts");

const nextConfig: NextConfig = {
  // 刻意【不声明 env】—— next.config 的 env 会把变量内联进客户端 bundle。
  // MELETE_API_BASE 指向内网 ClusterIP（生产: http://melete-api:8080/api/v1），
  // 只该被服务端读到；用 process.env 直接读即可，浏览器无从得知它的存在。
  output: "standalone", // 容器镜像用：只打包运行时真正需要的文件
  /**
   * 挪走了的页面。参数会一起带过去，# 后面的由浏览器带，所以原来的锚点在新的页面上要还在（/me 的 #bank）。
   * 写在这里而不是用页面里的 redirect()：给的是相对地址，与容器里的监听地址无关；也先于 proxy，少走一次登录检查。
   */
  async redirects() {
    return [
      { source: "/settings", destination: "/me", permanent: false },
      { source: "/auth/login/password", destination: "/auth/login", permanent: false },
    ];
  },
};

export default withNextIntl(nextConfig);
