/** Z-order helpers; arrays run from the back of the stack (index 0) to the front. */

interface Identified {
  id: string;
}

export function sameOrder(a: readonly Identified[], b: readonly Identified[]): boolean {
  return a.length === b.length && a.every((item, index) => item.id === b[index]!.id);
}

/**
 * Lifts the moving items out, keeping their relative order, and inserts them
 * at `index` among the items that stay (0 = back, `rest.length` = front).
 */
export function moveToIndex<T extends Identified>(
  items: readonly T[],
  movingIds: readonly string[],
  index: number,
): T[] {
  const moving = new Set(movingIds);
  const lifted = items.filter((item) => moving.has(item.id));
  if (lifted.length === 0) return [...items];
  const rest = items.filter((item) => !moving.has(item.id));
  const at = Number.isFinite(index)
    ? Math.min(Math.max(Math.round(index), 0), rest.length)
    : rest.length;
  return [...rest.slice(0, at), ...lifted, ...rest.slice(at)];
}

/**
 * Moves each chosen item one place towards the front ("up") or back ("down"):
 * past its nearest visible unchosen neighbour and any hidden ones before it,
 * since trading places with a hidden item changes nothing on the label. Items
 * with no visible neighbour that way, or blocked by a chosen item that stays,
 * keep their place, so gaps are preserved. Every Bring forward and Send
 * backward entry point steps this way.
 */
export function stepInStack<T extends Identified & { hidden?: boolean | undefined }>(
  items: readonly T[],
  ids: readonly string[],
  direction: 'up' | 'down',
): T[] {
  const chosen = new Set(ids);
  const next = [...items];
  const step = direction === 'up' ? 1 : -1;
  // Front-most first when stepping up, back-most first when stepping down, so
  // a moved item never shifts one that is still to be visited.
  const visit = next.map((_, index) => index);
  if (direction === 'up') visit.reverse();
  for (const index of visit) {
    if (!chosen.has(next[index]!.id)) continue;
    let target = index + step;
    while (next[target] !== undefined && !chosen.has(next[target]!.id) && next[target]!.hidden)
      target += step;
    if (next[target] === undefined || chosen.has(next[target]!.id)) continue;
    next.splice(target, 0, ...next.splice(index, 1));
  }
  return next;
}
