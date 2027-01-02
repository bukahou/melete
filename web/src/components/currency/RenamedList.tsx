import { useTranslations } from "next-intl";
import { ArrowRight } from "lucide-react";
import type { BankCurrency } from "@/lib/claims";

/** 旧名 → 新名，一行一个。 */
export function RenamedList({ items }: { items: BankCurrency["renamed"] }) {
  const t = useTranslations("retired");
  return (
    <ul className="renamed-list">
      {items.map((x) => (
        <li key={x.key}>
          <span>{x.oldName}</span><ArrowRight size={15} aria-hidden /><strong>{x.newName}</strong><small className="num">{t("renamedCount", { n: x.questionCount })}</small>
          {x.note && <p>{x.note}</p>}
        </li>
      ))}
    </ul>
  );
}
