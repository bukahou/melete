/**
 * 矩形树图：按面积把一个长方形切成小长方形，尽量切得方正（squarified treemap）。
 *
 * 纯几何，不认识「考点」。坐标的单位由调用方定，和给进来的 box 一致。
 */
export type Box = { x: number; y: number; w: number; h: number };

/** 一排里最扁的那一格有多扁（长边比短边，1 = 正方形）。areas 是这一排各格的面积，side 是它们并排着的那条边。 */
function worstAspect(areas: number[], side: number): number {
  const sum = areas.reduce((a, b) => a + b, 0);
  const thickness = sum / side;
  return Math.max(...areas.map((a) => {
    const length = a / thickness;
    return Math.max(length / thickness, thickness / length);
  }));
}

/** weights 是各格的分量（必须大于 0）；返回的长方形与 weights 一一对应，面积之比 = 分量之比。 */
export function squarify(weights: readonly number[], box: Box): Box[] {
  const out: Box[] = new Array(weights.length);
  const total = weights.reduce((a, b) => a + b, 0);
  if (total <= 0) return out;
  const scale = (box.w * box.h) / total;
  // 从大到小切才切得方正；切完按原来的次序交回去
  const order = weights.map((w, i) => ({ i, area: w * scale })).sort((a, b) => b.area - a.area);

  let { x, y, w, h } = box;
  for (let from = 0; from < order.length;) {
    const side = Math.min(w, h);
    // 往这一排里一格一格加，直到再加一格会让最扁的那格更扁
    let to = from + 1;
    let worst = worstAspect([order[from].area], side);
    for (; to < order.length; to++) {
      const next = worstAspect(order.slice(from, to + 1).map((o) => o.area), side);
      if (next > worst) break;
      worst = next;
    }
    const row = order.slice(from, to);
    const thickness = row.reduce((a, o) => a + o.area, 0) / side;
    let along = 0;
    for (const o of row) {
      const length = o.area / thickness;
      out[o.i] = w >= h
        ? { x, y: y + along, w: thickness, h: length }
        : { x: x + along, y, w: length, h: thickness };
      along += length;
    }
    if (w >= h) { x += thickness; w -= thickness; } else { y += thickness; h -= thickness; }
    from = to;
  }
  return out;
}
