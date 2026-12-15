import type { LabelElement } from '../../types';
import { FONTS } from '../../lib/fonts';
import { selectSameIds, selectSameKey, type SelectSameCriterion } from '../../lib/selectSame';
import { copyStyleToClipboard, styleOnClipboard } from '../../lib/styleClipboard';
import { useProjectStore, type ProjectState } from '../../store/projectStore';
import { ELEMENT_TYPE_LABELS, selectionCanMove } from '../inspector/inspectorMath';

/** The design being edited, its elements and the selected ones among them. */
export interface SelectionTarget {
  nodeId: string;
  elements: readonly LabelElement[];
  selected: readonly LabelElement[];
}

export function selectionTarget(
  nodeId: string,
  elements: readonly LabelElement[],
  selectedIds: readonly string[],
): SelectionTarget {
  const ids = new Set(selectedIds);
  return {
    nodeId,
    elements,
    selected: elements.filter((element) => ids.has(element.id)),
  };
}

export function editingSelection(
  state: Pick<
    ProjectState,
    'nodes' | 'editingLabelId' | 'selectedElementIds'
  > = useProjectStore.getState(),
): SelectionTarget | null {
  const node = state.nodes.find((entry) => entry.id === state.editingLabelId);
  return node ? selectionTarget(node.id, node.data.elements, state.selectedElementIds) : null;
}

/** Whether the selection already sits at the front or the back of its design. */
export function stackEnds(target: SelectionTarget | null): {
  atFront: boolean;
  atBack: boolean;
} {
  if (!target || target.selected.length === 0) return { atFront: false, atBack: false };
  const ids = new Set(target.selected.map((element) => element.id));
  const indexes = target.elements.flatMap((element, index) => (ids.has(element.id) ? [index] : []));
  const firstFront = target.elements.length - indexes.length;
  return {
    atFront: indexes.every((index, offset) => index === firstFront + offset),
    atBack: indexes.every((index, offset) => index === offset),
  };
}

/**
 * Why Bring forward or Send backward would change nothing, or null when it
 * can run. Steps pass hidden elements, so hidden ones alone that way end the
 * stack as well.
 */
export function stackStepBlocker(target: SelectionTarget, direction: 'up' | 'down'): string | null {
  const ids = target.selected.map((element) => element.id);
  if (ids.length === 0 || selectionCanMove(target.elements, ids, direction)) return null;
  const { atFront, atBack } = stackEnds(target);
  if (direction === 'up')
    return atFront ? 'Already at the front' : 'Only hidden elements are in front';
  return atBack ? 'Already at the back' : 'Only hidden elements are behind';
}

/** Why Copy style cannot run, or null when it can. */
export function copyStyleBlocker(target: SelectionTarget | null): string | null {
  const count = target?.selected.length ?? 0;
  if (count === 0) return 'Select an element to copy its style';
  if (count > 1) return 'Select a single element to copy its style';
  return null;
}

export function copySelectionStyle(target: SelectionTarget | null): boolean {
  if (!target || copyStyleBlocker(target)) return false;
  copyStyleToClipboard(target.selected[0]!);
  return true;
}

/** Why Paste style cannot run, or null when it can. */
export function pasteStyleBlocker(target: SelectionTarget | null): string | null {
  if (!styleOnClipboard()) return 'No style has been copied yet';
  if (!target || target.selected.length === 0) return 'Select the elements to paste the style onto';
  return null;
}

export function pasteSelectionStyle(target: SelectionTarget | null): boolean {
  const clip = styleOnClipboard();
  if (!clip || !target || target.selected.length === 0) return false;
  useProjectStore.getState().pasteStyle(
    target.nodeId,
    target.selected.map((element) => element.id),
    clip,
  );
  return true;
}

/** Why Select same cannot run, or null when it can. */
export function selectSameBlocker(
  target: SelectionTarget | null,
  criterion: SelectSameCriterion,
): string | null {
  if (!target || target.selected.length === 0)
    return criterion === 'font'
      ? 'Select a text or price element first'
      : 'Select an element first';
  if (target.selected.every((element) => selectSameKey(element, criterion) === null))
    return 'Only text and price elements have a font';
  return null;
}

export function selectSameInDesign(
  target: SelectionTarget | null,
  criterion: SelectSameCriterion,
): boolean {
  if (!target || selectSameBlocker(target, criterion)) return false;
  useProjectStore
    .getState()
    .setSelectedElements(selectSameIds(target.selected, target.elements, criterion));
  return true;
}

function fontFaceName(element: LabelElement): string | null {
  if (element.type !== 'text' && element.type !== 'price') return null;
  const { fontToken, weight, italic } = element.style;
  const baseName = FONTS[fontToken]?.name ?? fontToken;
  return [baseName, weight === 700 ? 'Bold' : '', italic ? 'Italic' : '']
    .filter(Boolean)
    .join(' ');
}

/** Plain description of what Select same would pick in this design. */
export function selectSameSummary(
  target: SelectionTarget | null,
  criterion: SelectSameCriterion,
): string {
  const anchors = target?.selected ?? [];
  if (criterion === 'type') {
    const types = [...new Set(anchors.map((element) => element.type))];
    const firstType = types[0];
    if (types.length !== 1 || !firstType) {
      return 'Every element of the selected types in this design';
    }
    const label = ELEMENT_TYPE_LABELS[firstType] ?? firstType;
    return `Every ${firstType === 'qrcode' ? label : label.toLowerCase()} element in this design`;
  }
  const faces = [...new Set(anchors.flatMap((element) => fontFaceName(element) ?? []))];
  return faces.length === 1
    ? `Every text and price element set in ${faces[0]}`
    : 'Every text and price element in the selected fonts';
}
