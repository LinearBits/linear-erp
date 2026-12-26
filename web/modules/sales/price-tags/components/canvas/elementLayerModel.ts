import type { CSSProperties } from 'react';
import { BringToFrontIcon, ChevronDownIcon, ChevronUpIcon, SendToBackIcon } from 'lucide-react';
import type { Frame, LabelElement } from '../../lib/types';
import { pxToMm } from '../../lib/units';
import { type ResizeHandle, rotatedHandle } from '../../lib/snapping';
import { useProjectStore } from '../../store/projectStore';
import { formatMmPosition, formatMmSize } from './canvasChrome';
import type { ContextMenuItem } from './ContextMenu';
import { detectShortcutPlatform, formatShortcut } from '../editor/editorChrome';
import { stackEnds, stackStepBlocker, type SelectionTarget } from '../editor/selectionCommands';
import { lockedDeleteTitle } from '../inspector/inspectorMath';

export const PLATFORM = detectShortcutPlatform();

const HANDLE_CURSORS: Record<ResizeHandle, string> = {
  n: 'ns-resize',
  s: 'ns-resize',
  e: 'ew-resize',
  w: 'ew-resize',
  ne: 'nesw-resize',
  sw: 'nesw-resize',
  nw: 'nwse-resize',
  se: 'nwse-resize',
};

/** The resize cursor for a handle, turned with its element. */
export function handleCursor(handle: ResizeHandle, rotationDeg: number | undefined): string {
  return HANDLE_CURSORS[rotatedHandle(handle, rotationDeg ?? 0)];
}

export const ROTATE_OFFSET_PX = 14;
export const ROTATE_SNAP_DEG = 15;
/** How far an Alt-drag travels before it clones, so a stray Alt-click adds nothing. */
const DUPLICATE_DRAG_PX = 3;

export const RESIZE_HANDLE_TITLE =
  PLATFORM === 'mac'
    ? 'Drag to resize. Hold Shift to keep proportions, Option to resize from the centre, Command to skip snapping.'
    : 'Drag to resize. Hold Shift to keep proportions, Alt to resize from the centre, Ctrl to skip snapping.';

/** Cmd on macOS or Ctrl elsewhere turns snapping and guides off for a drag. */
export function snapBypassed(event: { metaKey: boolean; ctrlKey: boolean }): boolean {
  return event.metaKey || event.ctrlKey;
}

/**
 * Re-keys an Alt-drag onto the clones duplicateElements just made: copies come
 * back in document order, so the nth moving original pairs with the nth clone.
 */
export function cloneDragBase(
  elements: readonly LabelElement[],
  base: ReadonlyMap<string, Frame>,
  clones: readonly string[],
): Map<string, string> {
  const originals = elements.filter((element) => base.has(element.id)).map((element) => element.id);
  return new Map(
    originals.flatMap((id, index) =>
      clones[index] === undefined ? [] : [[id, clones[index]] as const],
    ),
  );
}

/**
 * Whether an Alt-drag may clone yet: the pointer has left the stray-click
 * radius and the snapped, clamped step actually moves, so a copy never lands
 * exactly on its original.
 */
export function duplicateDragReady(
  travelMm: { dxMm: number; dyMm: number },
  step: { dxMm: number; dyMm: number },
  zoom: number,
): boolean {
  return (
    Math.hypot(travelMm.dxMm, travelMm.dyMm) >= pxToMm(DUPLICATE_DRAG_PX, zoom) &&
    (step.dxMm !== 0 || step.dyMm !== 0)
  );
}

/** True when every listed element still sits on the frame it started from. */
export function framesAtBase(
  elements: readonly LabelElement[],
  base: ReadonlyMap<string, Frame>,
  epsilonMm = 1e-9,
): boolean {
  return [...base].every(([id, frame]) => {
    const element = elements.find((entry) => entry.id === id);
    return (
      element !== undefined &&
      Math.abs(element.frame.xMm - frame.xMm) < epsilonMm &&
      Math.abs(element.frame.yMm - frame.yMm) < epsilonMm
    );
  });
}

/** Selection a pointer press on an element produces; shift toggles membership. */
export function selectionAfterPointerDown(
  selectedIds: readonly string[],
  elementId: string,
  shiftKey: boolean,
): string[] {
  if (!shiftKey) return selectedIds.includes(elementId) ? [...selectedIds] : [elementId];
  return selectedIds.includes(elementId)
    ? selectedIds.filter((id) => id !== elementId)
    : [...selectedIds, elementId];
}

/**
 * Whether an element shows its resize and rotate handles. Both act on a single
 * element, and in a stacked group the neighbours' handles land on the group's
 * centre — the most natural place to grab it — where a press would resize one
 * part instead of moving the group. So a multi-selection shows none.
 */
export function showsTransformHandles(
  element: Pick<LabelElement, 'locked'>,
  selected: boolean,
  selectionSize: number,
): boolean {
  return selected && element.locked !== true && selectionSize === 1;
}

/**
 * How a ⇧-press on an element splits into "select now" and "select on release".
 * ⇧Drag locks the drag to one axis, so a shift press that would drop the
 * element out of the group cannot apply that straight away — it would leave
 * nothing to drag. The press keeps the selection, and only a release that never
 * moved commits the toggle, which is what makes ⇧-click and ⇧Drag coexist.
 */
export function shiftPressSelection(
  selectedIds: readonly string[],
  elementId: string,
  shiftKey: boolean,
): { now: string[]; onClick: string[] | null } {
  const toggled = selectionAfterPointerDown(selectedIds, elementId, shiftKey);
  if (shiftKey && !toggled.includes(elementId)) return { now: [...selectedIds], onClick: toggled };
  return { now: toggled, onClick: null };
}

/**
 * Selection a focus event produces, or null to leave it alone. The hit box is
 * focused after pointerdown has already written the selection, so a pointer
 * focus must never rewrite it: shift-dropping an element leaves it unselected
 * yet focused, and reselecting it there would collapse the whole group onto it.
 * Callers pass keyboardFocus false for focus a closing menu or dialog hands
 * back, which would otherwise undo a Select same run from that menu.
 */
export function selectionAfterFocus(
  selectedIds: readonly string[],
  elementId: string,
  keyboardFocus: boolean,
): string[] | null {
  if (!keyboardFocus || selectedIds.includes(elementId)) return null;
  return [elementId];
}

/** Frames a drag may snap to: every visible element that is not moving. */
export function snapCandidateFrames(
  elements: readonly LabelElement[],
  moving: ReadonlySet<string>,
): Frame[] {
  return elements
    .filter((entry) => !entry.hidden && !moving.has(entry.id))
    .map((entry) => entry.frame);
}

/**
 * The element menu's stacking items: all the way and one step, as the Layers
 * list, the inspector and ⌥↑/⌥↓ move them.
 */
export function stackMenuItems(target: SelectionTarget): ContextMenuItem[] {
  const { nodeId } = target;
  const ids = target.selected.map((element) => element.id);
  const { atFront, atBack } = stackEnds(target);
  const store = () => useProjectStore.getState();
  const front = atFront ? 'Already at the front' : undefined;
  const back = atBack ? 'Already at the back' : undefined;
  const forward = stackStepBlocker(target, 'up');
  const backward = stackStepBlocker(target, 'down');
  return [
    {
      id: 'front',
      label: 'Bring to front',
      hint: formatShortcut('mod+]', PLATFORM),
      icon: BringToFrontIcon,
      dividerBefore: true,
      disabled: atFront,
      title: front,
      onSelect: () => store().reorderElements(nodeId, ids, 'front'),
    },
    {
      id: 'forward',
      label: 'Bring forward',
      hint: formatShortcut('alt+up', PLATFORM),
      icon: ChevronUpIcon,
      disabled: forward !== null,
      title: forward ?? undefined,
      onSelect: () => store().stepElements(nodeId, ids, 'up'),
    },
    {
      id: 'backward',
      label: 'Send backward',
      hint: formatShortcut('alt+down', PLATFORM),
      icon: ChevronDownIcon,
      disabled: backward !== null,
      title: backward ?? undefined,
      onSelect: () => store().stepElements(nodeId, ids, 'down'),
    },
    {
      id: 'back',
      label: 'Send to back',
      hint: formatShortcut('mod+[', PLATFORM),
      icon: SendToBackIcon,
      disabled: atBack,
      title: back,
      onSelect: () => store().reorderElements(nodeId, ids, 'back'),
    },
  ];
}

/**
 * The element menu's lock, visibility and blocked-delete tooltips, worded for
 * one element or several as the inspector words its own.
 */
export function lockMenuTitles(count: number): {
  locked: string;
  lock: string;
  unlock: string;
  hide: string;
  show: string;
} {
  const them = count === 1 ? 'it' : 'these';
  return {
    locked: lockedDeleteTitle(count),
    lock: `Keep ${them} from being moved, changed or deleted`,
    unlock: `Make ${them} editable on the canvas again`,
    hide: `Hide ${them} from the label and every export`,
    show: `Show ${them} on the label again`,
  };
}

/**
 * The chip under an element: its position while it leads a move, else the
 * size of a lone selection that is not being rotated or typed into.
 */
export function elementReadout(
  element: Pick<LabelElement, 'id' | 'frame'>,
  state: {
    selected: boolean;
    selectionSize: number;
    rotating: boolean;
    editingText: boolean;
    movingId: string | null;
  },
): string | null {
  const { frame } = element;
  if (state.movingId !== null)
    return state.movingId === element.id ? formatMmPosition(frame.xMm, frame.yMm) : null;
  if (!state.selected || state.selectionSize !== 1 || state.rotating || state.editingText)
    return null;
  return formatMmSize(frame.wMm, frame.hMm);
}

export function handlePosition(handle: ResizeHandle): CSSProperties {
  const style: CSSProperties = {};
  if (handle.includes('n')) style.top = 0;
  if (handle.includes('s')) style.top = '100%';
  if (!handle.includes('n') && !handle.includes('s')) style.top = '50%';
  if (handle.includes('w')) style.left = 0;
  if (handle.includes('e')) style.left = '100%';
  if (!handle.includes('w') && !handle.includes('e')) style.left = '50%';
  return style;
}
