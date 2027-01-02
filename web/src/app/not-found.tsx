import Link from "next/link";
import { getTranslations } from "next-intl/server";

/**
 * 404。⚠️ 看不到的题库与真的不存在走的是同一页、同一句话 ——
 * ⛔ 不提示「你没有权限」：那等于告诉普通用户「这里有东西」。
 */
export default async function NotFound() {
  const t = await getTranslations();
  return (
    <div className="stop-page">
      <p className="display" aria-hidden>404</p>
      <h1>{t("common.notFoundTitle")}</h1>
      <p>{t("common.notFoundBody")}</p>
      <div><Link href="/" className="btn">{t("nav.backHome")}</Link></div>
    </div>
  );
}
