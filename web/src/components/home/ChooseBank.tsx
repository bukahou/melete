import type { Bank } from "@/lib/claims";
import type { HomeT } from "./Headline";

/** 还没选过题库，而且看得到的不止一个：就在首页选，选完首页就是它的。 */
export function ChooseBank({ t, banks }: { t: HomeT; banks: Bank[] }) {
  return (
    <section className="max-w-xl">
      <h1 className="text-[1.4375rem] font-semibold leading-[1.45] md:text-[1.8125rem]">{t("chooseTitle")}</h1>
      <p className="mt-1 text-muted">{t("chooseBody")}</p>
      <form method="POST" action="/settings/bank" className="mt-7 grid gap-2.5">
        {banks.map((b) => (
          <button key={b.slug} type="submit" name="bank" value={b.slug}
                  className="grid min-h-16 rounded-[10px] border-[1.5px] border-line bg-paper px-5 py-3 text-left transition-colors hover:border-accent">
            <b className="num text-[1.125rem] font-semibold">{b.meta.shortName ?? b.name}</b>
            {b.meta.shortName && <span className="text-[0.84rem] text-muted">{b.name}</span>}
          </button>
        ))}
      </form>
    </section>
  );
}
