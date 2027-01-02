import Link from "next/link";
import { ChevronLeft } from "lucide-react";
import type { Tier } from "@/lib/claims";
import { TierPill } from "./admin/TierPill";
import { CoverArt } from "./cover/CoverArt";
import { UserAvatar } from "./UserAvatar";

/** 一个人的页头：头像、名字、档位，下面一行他的情况（children）。「我的」与管理页里的一个用户共用。 */
export function UserHead({ back, user, tierLabel, children }: {
  back?: { href: string; label: string };
  user: { displayName: string; avatarUrl?: string | null; tier: Tier };
  tierLabel: string;
  children: React.ReactNode;
}) {
  return (
    <header className="scene-head">
      <div className="hero-scene"><CoverArt framing="scene" /></div>
      {back && <Link href={back.href} className="scene-back mb-3"><ChevronLeft size={16} aria-hidden />{back.label}</Link>}
      <div className="user-head">
        <UserAvatar name={user.displayName} url={user.avatarUrl} size={76} />
        <div className="min-w-0">
          <h1>{user.displayName}</h1>
          <p><TierPill tier={user.tier} label={tierLabel} /> {children}</p>
        </div>
      </div>
    </header>
  );
}
