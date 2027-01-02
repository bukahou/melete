import type { Bank } from "@/lib/claims";
import type { HomeT } from "./text";

/** 还没选过题库，而且看得到的不止一个：就在首页选，选完首页就是它的。 */
export function ChooseBank({ t, banks }: { t: HomeT; banks: Bank[] }) {
  return (
    <section className="max-w-xl">
      <h1 className="text-[1.875rem] font-black leading-[1.2] tracking-[-.02em] md:text-[2.5rem]">{t("chooseTitle")}</h1>
      <p className="mt-1 text-muted">{t("chooseBody")}</p>
      <form method="POST" action="/settings/bank" className="mt-7 grid gap-2.5">
        {banks.map((b) => (
          <button key={b.slug} type="submit" name="bank" value={b.slug}
                  className="grid min-h-16 rounded-2xl border border-rule bg-paper px-5 py-3 text-left transition-colors hover:border-muted">
            <b className="text-[1.125rem] font-bold">{b.meta.shortName ?? b.name}</b>
            {b.meta.shortName && <span className="text-[0.84rem] text-muted">{b.name}</span>}
          </button>
        ))}
      </form>
    </section>
  );
}
