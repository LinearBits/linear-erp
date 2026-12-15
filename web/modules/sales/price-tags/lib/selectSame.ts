import type { LabelElement } from '../types';

export type SelectSameCriterion = 'type' | 'font';

/** Match key for an element, or null when it has nothing to match on. */
export function selectSameKey(
  element: LabelElement,
  criterion: SelectSameCriterion,
): string | null {
  if (criterion === 'type') return element.type;
  if (element.type !== 'text' && element.type !== 'price') return null;
  const { fontToken, weight, italic } = element.style;
  return `${fontToken}|${weight}|${italic ? 'italic' : 'normal'}`;
}

/**
 * Ids of every element in the design that shares a key with any anchor, in
 * document order. Hidden elements stay out unless they are anchors themselves,
 * since a selection nobody can see would be edited blind.
 */
export function selectSameIds(
  anchors: readonly LabelElement[],
  elements: readonly LabelElement[],
  criterion: SelectSameCriterion,
): string[] {
  const keys = new Set(anchors.flatMap((anchor) => selectSameKey(anchor, criterion) ?? []));
  if (keys.size === 0) return [];
  const anchorIds = new Set(anchors.map((anchor) => anchor.id));
  return elements
    .filter((element) => {
      if (element.hidden && !anchorIds.has(element.id)) return false;
      const key = selectSameKey(element, criterion);
      return key !== null && keys.has(key);
    })
    .map((element) => element.id);
}
