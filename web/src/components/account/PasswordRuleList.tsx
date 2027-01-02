import { Check } from "lucide-react";
import { useTranslations } from "next-intl";
import { lengthGap, rejectedKinds, type PasswordRules } from "@/lib/passwordRules";

/**
 * 新密码的规则，一条一行，写在输入框下面。
 *
 * 位数当场就能判断，边打边说还差几位；常见不常见、泄露过没有只有接口知道，交上去之后由出错的那一行说是哪一条。
 * id 挂在输入框的 aria-describedby 上：光标进去时读屏会念一遍，⛔ 不随每一下按键念。
 */
export function PasswordRuleList({ id, rules, value }: { id: string; rules: PasswordRules; value: string }) {
  const t = useTranslations("account.rules");
  const gap = value === "" ? null : lengthGap(value, rules);
  return (
    <ul id={id} className="rule-list">
      <li data-state={gap === null ? undefined : gap === 0 ? "met" : "unmet"}>
        {gap === 0 && <Check size={14} strokeWidth={2.6} aria-hidden />}
        {t("length", { min: rules.minLength, max: rules.maxLength })}
        {gap !== null && <b>{gap === 0 ? t("enough") : t(gap < 0 ? "missing" : "over", { n: Math.abs(gap) })}</b>}
      </li>
      {rejectedKinds(rules).map((kind) => <li key={kind}>{t(kind)}</li>)}
    </ul>
  );
}
