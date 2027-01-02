import Link from "next/link";
import { ChevronLeft } from "lucide-react";
import type { TopicCover } from "@/lib/claims";
import { CoverArt } from "./cover/CoverArt";

/**
 * 练题、履历、用语集、书签这些页的页头：右边是一张封面淡进来，左边是大标题、一共多少、一句现状，
 * 下面放切换或按钮（children）。手机上封面糊成背后的颜色。
 * back：从哪一页下来的，写在标题上面；侧栏直达的页没有。
 */
export function SceneHead({ back, cover, title, count, sub, children }: {
  back?: { href: string; label: string };
  cover?: TopicCover; title: React.ReactNode; count?: string; sub?: React.ReactNode; children?: React.ReactNode;
}) {
  return (
    <header className="scene-head">
      <div className="hero-scene"><CoverArt cover={cover} framing="scene" /></div>
      {back && <Link href={back.href} className="scene-back"><ChevronLeft size={16} aria-hidden />{back.label}</Link>}
      <h1>{title}{count && <small className="num">{count}</small>}</h1>
      {sub && <p className="num">{sub}</p>}
      {children}
    </header>
  );
}
