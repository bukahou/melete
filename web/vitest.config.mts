import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

// 测纯逻辑（*.test.ts）与只管画的组件（*.test.tsx，用 react-dom/server 渲染成字符串来比）；不起 Next、不碰 DOM。
// session-core.ts 之所以拆出来不 import Next，就是为了能在这里裸跑。
export default defineConfig({
  // 与 tsconfig 的 paths 一致
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  test: {
    environment: "node",
    include: ["src/**/*.test.{ts,tsx}"],
  },
});
