import Link from "next/link";
import type { Tag } from "@/lib/claims";

/** 一个标签，点了去练挂着它的题。名字由接口按请求的语言挑好（Tag.name），这里只显示。 */
export function TagChip({ tag, slug }: { tag: Tag; slug: string }) {
  return (
    <Link href={`/banks/${slug}/drill?tag=${tag.id}`}
          className="inline-flex min-h-11 items-center rounded-md bg-sel px-3 text-[0.84rem] transition-colors hover:bg-cell hover:text-accent-ink md:min-h-8">
      {tag.name}
    </Link>
  );
}
