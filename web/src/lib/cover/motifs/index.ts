import type { Motif } from "../pen";
import { BLOCKS_MOTIFS } from "./blocks";
import { FLOWS_MOTIFS } from "./flows";
import { PATTERNS_MOTIFS } from "./patterns";
import { plainRings } from "./plainRings";
import { RINGS_MOTIFS } from "./rings";
import { SURFACES_MOTIFS } from "./surfaces";
import { VESSELS_MOTIFS } from "./vessels";

/** 画法的名字 → 画法。哪个考点用哪种由题库配置定，随接口给。 */
const MOTIFS: Readonly<Record<string, Motif>> = {
  ...BLOCKS_MOTIFS,
  ...VESSELS_MOTIFS,
  ...FLOWS_MOTIFS,
  ...RINGS_MOTIFS,
  ...SURFACES_MOTIFS,
  ...PATTERNS_MOTIFS,
};

export const hasMotif = (name: string) => Object.hasOwn(MOTIFS, name);

/** 找画法；接口给了没见过的名字（网页比题库配置旧）时用通用的那一种，⛔ 不空着。 */
export const findMotif = (name: string): Motif => (hasMotif(name) ? MOTIFS[name] : plainRings);
