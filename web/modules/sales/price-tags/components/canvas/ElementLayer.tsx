import { type CSSProperties, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useStore, useStoreApi } from '@xyflow/react';
import type { Frame, LabelData, LabelElement } from '../../types';
import { containsArabic, getFont, resolveFontToken, resolveTextDirection } from '../../lib/fonts';
import { MM_TO_PX, pxToMm } from '../../lib/units';
import {
  RESIZE_HANDLES,
  type ResizeHandle,
  type SnapGuide,
  isAspectLocked,
  moveGroupWithModifiers,
  normaliseAngle,
  resizeWithModifiers,
  rotatedHandle,
  rotationFromDrag,
  snapTargets,
  snapThresholdMm,
  type GestureSnap,
  type SnapTargets,
} from '../../lib/snapping';
import {
  copyElementsToClipboard,
  hasElementsOnClipboard,
  pasteElementsFromClipboard,
  pasteElementsFromClipboardAt,
} from '../../lib/elementClipboard';
import {
  BringToFront,
  ChevronDown,
  ChevronUp,
  ClipboardPaste,
  Copy,
  CopyPlus,
  Eye,
  EyeOff,
  Lock,
  LockOpen,
  LogOut,
  PaintBucket,
  Pipette,
  Scissors,
  SendToBack,
  Shapes,
  SquareDashedMousePointer,
  Trash2,
  Type,
} from 'lucide-react';
import { usePointerDragMm } from './useElementDrag';
import { isRestoringFocus } from '../../hooks/useModalDialog';
import { useProjectStore, type HistorySnapshot } from '../../store/projectStore';
import { editorBackdrop, formatMmPosition, formatMmSize } from './canvasChrome';
import { openContextMenu, type ContextMenuItem } from './ContextMenu';
import { copyImageMenuItems } from '../export/copyDesignImage';
import { detectShortcutPlatform, formatShortcut } from '../editor/editorChrome';
import { cycleCanvasSelection } from '../editor/useKeyboardShortcuts';
import {
  copySelectionStyle,
  copyStyleBlocker,
  pasteSelectionStyle,
  pasteStyleBlocker,
  selectSameBlocker,
  selectSameInDesign,
  selectSameSummary,
  selectionTarget,
  stackEnds,
  stackStepBlocker,
  type SelectionTarget,
} from '../editor/selectionCommands';
import { elementDisplayName, lockedDeleteTitle } from '../inspector/inspectorMath';
import './contextMenu.css';

interface ElementLayerProps {
  nodeId: string;
  data: LabelData;
  /** Elements a showWhen rule hides for the bound product; drawn as ghosts. */
  ruleHiddenIds?: readonly string[] | undefined;
}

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

const ROTATE_OFFSET_PX = 14;
const ROTATE_SNAP_DEG = 15;
/** How far an Alt-drag travels before it clones, so a stray Alt-click adds nothing. */
const DUPLICATE_DRAG_PX = 3;
const PLATFORM = detectShortcutPlatform();

const RESIZE_HANDLE_TITLE =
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
      icon: BringToFront,
      dividerBefore: true,
      disabled: atFront,
      title: front,
      onSelect: () => store().reorderElements(nodeId, ids, 'front'),
    },
    {
      id: 'forward',
      label: 'Bring forward',
      hint: formatShortcut('alt+up', PLATFORM),
      icon: ChevronUp,
      disabled: forward !== null,
      title: forward ?? undefined,
      onSelect: () => store().stepElements(nodeId, ids, 'up'),
    },
    {
      id: 'backward',
      label: 'Send backward',
      hint: formatShortcut('alt+down', PLATFORM),
      icon: ChevronDown,
      disabled: backward !== null,
      title: backward ?? undefined,
      onSelect: () => store().stepElements(nodeId, ids, 'down'),
    },
    {
      id: 'back',
      label: 'Send to back',
      hint: formatShortcut('mod+[', PLATFORM),
      icon: SendToBack,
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

function handlePosition(handle: ResizeHandle): CSSProperties {
  const style: CSSProperties = {};
  if (handle.includes('n')) style.top = 0;
  if (handle.includes('s')) style.top = '100%';
  if (!handle.includes('n') && !handle.includes('s')) style.top = '50%';
  if (handle.includes('w')) style.left = 0;
  if (handle.includes('e')) style.left = '100%';
  if (!handle.includes('w') && !handle.includes('e')) style.left = '50%';
  return style;
}

function InlineTextEditor({
  nodeId,
  element,
  labelFill,
  onClose,
}: {
  nodeId: string;
  element: LabelElement & { type: 'text' };
  labelFill: string;
  onClose(): void;
}) {
  const updateElement = useProjectStore((state) => state.updateElement);
  const [value, setValue] = useState(element.content);
  const ref = useRef<HTMLTextAreaElement>(null);
  const valueRef = useRef(value);
  valueRef.current = value;
  const closedRef = useRef(false);
  const direction = resolveTextDirection(value, element.style.rtl);
  const font = getFont(resolveFontToken(element.style.fontToken, value));
  const textAlign =
    direction === 'rtl' && element.style.rtl === undefined && element.style.align === 'left'
      ? 'right'
      : element.style.align;

  useEffect(() => {
    ref.current?.focus();
    ref.current?.select();
  }, []);

  // Unmount without blur (background pointerdown, viewport culling) must still
  // commit the pending text unless the edit was explicitly discarded.
  useEffect(() => {
    return () => {
      if (!closedRef.current && valueRef.current !== element.content) {
        updateElement(nodeId, element.id, { content: valueRef.current });
      }
    };
    // Mount-only: commits pending text on unmount.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const save = () => {
    // Committing moves focus out, so blur arrives after an Enter or Tab save
    // and after an Escape discard; neither may write the text a second time.
    if (closedRef.current) return;
    closedRef.current = true;
    if (value !== element.content) {
      updateElement(nodeId, element.id, { content: value });
    }
    onClose();
  };

  return (
    <textarea
      ref={ref}
      className="element-layer__editor nodrag nopan nowheel"
      value={value}
      style={{
        left: element.frame.xMm * MM_TO_PX,
        top: element.frame.yMm * MM_TO_PX,
        width: Math.max(60, element.frame.wMm * MM_TO_PX),
        height: Math.max(28, element.frame.hMm * MM_TO_PX),
        direction,
        fontFamily: font.cssStack,
        fontWeight: element.style.weight,
        fontStyle: element.style.italic ? 'italic' : 'normal',
        lineHeight: element.style.lineHeight,
        color: element.style.color,
        background: editorBackdrop(element.style.color, labelFill),
        textAlign,
        unicodeBidi: 'plaintext',
      }}
      dir={direction}
      lang={containsArabic(value) ? 'ar' : undefined}
      onChange={(event) => setValue(event.target.value)}
      onBlur={save}
      onKeyDown={(event) => {
        event.stopPropagation();
        if (event.key === 'Enter' && !event.shiftKey) {
          event.preventDefault();
          save();
        }
        if (event.key === 'Escape') {
          event.preventDefault();
          closedRef.current = true;
          onClose();
        }
        // Native Tab would leave the design for the zoom buttons; on the canvas
        // Tab commits the text and steps to the next element instead.
        if (event.key === 'Tab' && !event.metaKey && !event.ctrlKey) {
          event.preventDefault();
          save();
          cycleCanvasSelection(event.shiftKey ? -1 : 1);
        }
      }}
      onPointerDown={(event) => event.stopPropagation()}
    />
  );
}

export function ElementLayer({ nodeId, data, ruleHiddenIds }: ElementLayerProps) {
  const storeApi = useStoreApi();
  const zoom = useStore((state) => state.transform[2]);
  const selectedIds = useProjectStore((state) => state.selectedElementIds);
  const ruleHidden = useMemo(() => new Set(ruleHiddenIds), [ruleHiddenIds]);
  const setSelected = useProjectStore((state) => state.setSelectedElements);
  const applyFrames = useProjectStore((state) => state.applyFrames);
  const commit = useProjectStore((state) => state.commit);

  const [guides, setGuides] = useState<SnapGuide[]>([]);
  const [editingTextId, setEditingTextId] = useState<string | null>(null);
  const [rotating, setRotating] = useState<{
    angleDeg: number;
    xMm: number;
    yMm: number;
  } | null>(null);
  // The element a move drag leads, whose chip shows its position meanwhile.
  const [movingId, setMovingId] = useState<string | null>(null);
  const layerRef = useRef<HTMLDivElement>(null);

  const getZoom = useCallback(() => storeApi.getState().transform[2], [storeApi]);
  const beginDrag = usePointerDragMm(getZoom);

  const gesture = useRef<{
    base: Map<string, Frame>;
    primaryId: string;
    targets: SnapTargets;
    committed: boolean;
    duplicate: boolean;
    selection: string[];
    /** Selection a ⇧-press applies when the drag turns out to be a click. */
    pendingDeselect: string[] | null;
    /** The undo step the clone made, and the redo stack it cleared. */
    clone: { step: HistorySnapshot; future: HistorySnapshot[] } | null;
  } | null>(null);

  const targetsExcluding = (
    elements: readonly LabelElement[],
    moving: ReadonlySet<string>,
  ): SnapTargets =>
    snapTargets(snapCandidateFrames(elements, moving), data.size.widthMm, data.size.heightMm);

  const gestureSnap = (targets: SnapTargets, event: PointerEvent): GestureSnap | null =>
    snapBypassed(event) ? null : { targets, thresholdMm: snapThresholdMm(getZoom()) };

  const currentElements = (): LabelElement[] =>
    useProjectStore.getState().nodes.find((node) => node.id === nodeId)?.data.elements ?? [];

  /**
   * duplicateElements commits, so the clone and its move share one undo step.
   * The originals stay put as snap targets, which the gesture already has.
   */
  const cloneForDrag = (state: NonNullable<typeof gesture.current>) => {
    const store = useProjectStore.getState();
    const clones = store.duplicateElements(nodeId, [...state.base.keys()], 0);
    const cloneOf = cloneDragBase(currentElements(), state.base, clones);
    const primaryId = cloneOf.get(state.primaryId);
    if (!primaryId) {
      commit();
      return;
    }
    const after = useProjectStore.getState();
    state.clone = {
      step: after.past[after.past.length - 1]!,
      future: store.future,
    };
    state.base = new Map(
      [...state.base].flatMap(([id, frame]) => {
        const clone = cloneOf.get(id);
        return clone ? [[clone, frame] as const] : [];
      }),
    );
    state.primaryId = primaryId;
  };

  /** An Alt-drag released back on its start leaves no copy and no undo step. */
  const discardUnmovedClones = (state: NonNullable<typeof gesture.current>) => {
    const store = useProjectStore.getState();
    if (
      !state.clone ||
      store.past[store.past.length - 1] !== state.clone.step ||
      !framesAtBase(currentElements(), state.base)
    )
      return;
    store.discardLastCommit(state.clone.future);
    setSelected(state.selection);
  };

  const startMoveGesture = (event: React.PointerEvent, elementId: string) => {
    const element = data.elements.find((entry) => entry.id === elementId);
    if (!element || element.hidden) return;

    const { now: ids, onClick: pendingDeselect } = shiftPressSelection(
      selectedIds,
      elementId,
      event.shiftKey,
    );
    if (element.locked) {
      // No drag follows, so a ⇧-press toggle has nothing to wait for.
      setSelected(pendingDeselect ?? ids);
      return;
    }
    setSelected(ids);
    if (event.altKey) event.preventDefault();

    const base = new Map<string, Frame>();
    for (const entry of data.elements) {
      if (ids.includes(entry.id) && !entry.locked) base.set(entry.id, { ...entry.frame });
    }
    gesture.current = {
      base,
      primaryId: elementId,
      // An Alt-drag copy snaps to the originals it leaves behind.
      targets: targetsExcluding(data.elements, event.altKey ? new Set() : new Set(base.keys())),
      committed: false,
      duplicate: event.altKey,
      selection: ids,
      pendingDeselect,
      clone: null,
    };

    beginDrag(event, {
      onMove: (dxMm, dyMm, moveEvent) => {
        const state = gesture.current;
        const primary = state?.base.get(state.primaryId);
        if (!state || !primary) return;
        const step = moveGroupWithModifiers(
          [...state.base.values()],
          primary,
          dxMm,
          dyMm,
          {
            axisLock: moveEvent.shiftKey,
            snap: gestureSnap(state.targets, moveEvent),
          },
          data.size.widthMm,
          data.size.heightMm,
        );
        if (!state.committed) {
          if (state.duplicate && !duplicateDragReady({ dxMm, dyMm }, step, getZoom())) return;
          state.committed = true;
          if (state.duplicate) cloneForDrag(state);
          else commit();
          setMovingId(state.primaryId);
        }
        setGuides(step.guides);
        applyFrames(
          nodeId,
          [...state.base.entries()].map(([id, frame]) => ({
            id,
            frame: {
              ...frame,
              xMm: frame.xMm + step.dxMm,
              yMm: frame.yMm + step.dyMm,
            },
          })),
        );
      },
      onEnd: (moved) => {
        const state = gesture.current;
        gesture.current = null;
        setGuides([]);
        setMovingId(null);
        if (!state) return;
        discardUnmovedClones(state);
        if (!moved && state.pendingDeselect) setSelected(state.pendingDeselect);
      },
    });
  };

  const startResizeGesture = (
    event: React.PointerEvent,
    elementId: string,
    handle: ResizeHandle,
  ) => {
    const element = data.elements.find((entry) => entry.id === elementId);
    if (!element || element.locked || element.hidden) return;
    if (event.altKey) event.preventDefault();
    const base = { ...element.frame };
    const lockAspect = isAspectLocked(element);
    const targets = targetsExcluding(data.elements, new Set([elementId]));
    let committed = false;

    beginDrag(event, {
      onMove: (dxMm, dyMm, moveEvent) => {
        if (!committed) {
          committed = true;
          commit();
        }
        const resized = resizeWithModifiers(base, handle, dxMm, dyMm, {
          lockAspect: lockAspect || moveEvent.shiftKey,
          fromCentre: moveEvent.altKey,
          snap: gestureSnap(targets, moveEvent),
          minWMm: 2,
          minHMm: 2,
        });
        setGuides(resized.guides);
        applyFrames(nodeId, [{ id: elementId, frame: resized.frame }]);
      },
      onEnd: () => setGuides([]),
    });
  };

  const pointerToMm = (event: {
    clientX: number;
    clientY: number;
  }): { xMm: number; yMm: number } | null => {
    const rect = layerRef.current?.getBoundingClientRect();
    if (!rect || rect.width === 0 || rect.height === 0) return null;
    return {
      xMm: ((event.clientX - rect.left) / rect.width) * data.size.widthMm,
      yMm: ((event.clientY - rect.top) / rect.height) * data.size.heightMm,
    };
  };

  const startRotateGesture = (event: React.PointerEvent, elementId: string) => {
    if (event.button !== 0) return;
    const element = data.elements.find((entry) => entry.id === elementId);
    if (!element || element.locked || element.hidden) return;
    const start = pointerToMm(event);
    if (!start) return;

    const base = { ...element.frame };
    const startAngle = normaliseAngle(base.rotationDeg ?? 0);
    const centre = {
      xMm: base.xMm + base.wMm / 2,
      yMm: base.yMm + base.hMm / 2,
    };
    let committed = false;
    setRotating({ angleDeg: startAngle, xMm: start.xMm, yMm: start.yMm });

    beginDrag(event, {
      onMove: (dxMm, dyMm, moveEvent) => {
        if (!committed) {
          committed = true;
          commit();
        }
        const pointer = { xMm: start.xMm + dxMm, yMm: start.yMm + dyMm };
        const angle = rotationFromDrag(centre, start, pointer, startAngle, {
          snapDeg: moveEvent.shiftKey ? ROTATE_SNAP_DEG : 0,
        });
        const rotationDeg = Math.round(angle * 10) / 10;
        setRotating({ angleDeg: rotationDeg, ...pointer });
        applyFrames(nodeId, [{ id: elementId, frame: { ...base, rotationDeg } }]);
      },
      onEnd: () => setRotating(null),
    });
  };

  const pasteItem = (
    label: string,
    at: { xMm: number; yMm: number } | null = null,
  ): ContextMenuItem => {
    const clipboardFilled = hasElementsOnClipboard();
    return {
      id: 'paste',
      label,
      hint: formatShortcut('mod+v', PLATFORM),
      icon: ClipboardPaste,
      disabled: !clipboardFilled,
      title: clipboardFilled ? undefined : 'Nothing has been copied yet',
      onSelect: () => {
        const pasted = at
          ? pasteElementsFromClipboardAt(at, data.size.widthMm, data.size.heightMm)
          : pasteElementsFromClipboard();
        if (pasted.length > 0) useProjectStore.getState().addElements(nodeId, pasted);
      },
    };
  };

  const openElementMenu = (event: React.MouseEvent, elementId: string) => {
    event.preventDefault();
    event.stopPropagation();
    const ids = selectedIds.includes(elementId) ? selectedIds : [elementId];
    if (!selectedIds.includes(elementId)) setSelected(ids);
    const chosen = data.elements.filter((entry) => ids.includes(entry.id));
    if (chosen.length === 0) return;

    const store = useProjectStore.getState();
    const allLocked = chosen.every((entry) => entry.locked === true);
    const allHidden = chosen.every((entry) => entry.hidden === true);
    const single = chosen.length === 1 ? chosen[0] : null;
    const titles = lockMenuTitles(chosen.length);
    const target = selectionTarget(nodeId, data.elements, ids);
    const copyStyleReason = copyStyleBlocker(target);
    const pasteStyleReason = pasteStyleBlocker(target);
    const sameTypeReason = selectSameBlocker(target, 'type');
    const sameFontReason = selectSameBlocker(target, 'font');

    const items: ContextMenuItem[] = [
      {
        id: 'duplicate',
        label: 'Duplicate',
        hint: formatShortcut('mod+d', PLATFORM),
        icon: CopyPlus,
        onSelect: () => store.duplicateElements(nodeId, ids),
      },
      {
        id: 'copy',
        label: 'Copy',
        hint: formatShortcut('mod+c', PLATFORM),
        icon: Copy,
        onSelect: () => copyElementsToClipboard(chosen),
      },
      {
        id: 'cut',
        label: 'Cut',
        hint: formatShortcut('mod+x', PLATFORM),
        icon: Scissors,
        disabled: allLocked,
        title: allLocked ? titles.locked : undefined,
        onSelect: () => {
          copyElementsToClipboard(chosen);
          store.removeElements(nodeId, ids);
        },
      },
      pasteItem('Paste'),
      {
        id: 'copy-style',
        label: 'Copy style',
        hint: formatShortcut('mod+alt+c', PLATFORM),
        icon: Pipette,
        dividerBefore: true,
        disabled: copyStyleReason !== null,
        title: copyStyleReason ?? "Copy this element's look to paste elsewhere",
        onSelect: () => copySelectionStyle(target),
      },
      {
        id: 'paste-style',
        label: 'Paste style',
        hint: formatShortcut('mod+alt+v', PLATFORM),
        icon: PaintBucket,
        disabled: pasteStyleReason !== null,
        title: pasteStyleReason ?? 'Apply the copied look to the selection',
        onSelect: () => pasteSelectionStyle(target),
      },
      {
        id: 'select-same-type',
        label: 'Select same type',
        icon: Shapes,
        dividerBefore: true,
        disabled: sameTypeReason !== null,
        title: sameTypeReason ?? selectSameSummary(target, 'type'),
        onSelect: () => selectSameInDesign(target, 'type'),
      },
      {
        id: 'select-same-font',
        label: 'Select same font',
        icon: Type,
        disabled: sameFontReason !== null,
        title: sameFontReason ?? selectSameSummary(target, 'font'),
        onSelect: () => selectSameInDesign(target, 'font'),
      },
      ...stackMenuItems(target),
      {
        id: 'lock',
        label: allLocked ? 'Unlock' : 'Lock',
        hint: formatShortcut('mod+l', PLATFORM),
        icon: allLocked ? LockOpen : Lock,
        dividerBefore: true,
        title: allLocked ? titles.unlock : titles.lock,
        onSelect: () => store.toggleElementsLocked(nodeId, ids),
      },
      {
        id: 'hide',
        label: allHidden ? 'Show' : 'Hide',
        hint: formatShortcut('mod+shift+h', PLATFORM),
        icon: allHidden ? Eye : EyeOff,
        title: allHidden ? titles.show : titles.hide,
        onSelect: () => store.toggleElementsHidden(nodeId, ids),
      },
      {
        id: 'delete',
        label: 'Delete',
        hint: formatShortcut('del', PLATFORM),
        icon: Trash2,
        dividerBefore: true,
        danger: true,
        disabled: allLocked,
        title: allLocked ? titles.locked : undefined,
        onSelect: () => store.removeElements(nodeId, ids),
      },
    ];

    openContextMenu({
      x: event.clientX,
      y: event.clientY,
      label: single ? `${elementDisplayName(single)} element` : `${chosen.length} elements`,
      items,
    });
  };

  const openLabelMenu = (event: React.MouseEvent) => {
    event.preventDefault();
    // Without this the node-level handler would replace this menu with its own.
    event.stopPropagation();
    const store = useProjectStore.getState();
    const empty = data.elements.length === 0;
    const nothingToSelect = data.elements.every((element) => element.hidden);

    openContextMenu({
      x: event.clientX,
      y: event.clientY,
      label: `${data.name} design`,
      items: [
        pasteItem('Paste here', pointerToMm(event)),
        {
          id: 'select-all',
          label: 'Select all elements',
          hint: formatShortcut('mod+a', PLATFORM),
          icon: SquareDashedMousePointer,
          disabled: empty || nothingToSelect,
          title: empty
            ? 'This design has no elements yet'
            : nothingToSelect
              ? 'Every element here is hidden — show one from the Layers list'
              : undefined,
          onSelect: () =>
            store.setSelectedElements(
              data.elements.filter((element) => !element.hidden).map((element) => element.id),
            ),
        },
        ...copyImageMenuItems(nodeId),
        {
          id: 'finish',
          label: 'Finish editing',
          hint: formatShortcut('esc', PLATFORM),
          icon: LogOut,
          dividerBefore: true,
          onSelect: () => store.setEditingLabel(null),
        },
      ],
    });
  };

  const editingElement =
    editingTextId !== null
      ? data.elements.find(
          (entry): entry is LabelElement & { type: 'text' } =>
            entry.id === editingTextId && entry.type === 'text',
        )
      : undefined;

  // Node-space size that renders as a constant 8 CSS px on screen (zoom >= 0.2).
  const invZoom = 1 / Math.max(zoom, 0.2);
  const handleBasePx = 8 * invZoom;
  const handleBorderPx = invZoom;
  const rotateOffsetPx = ROTATE_OFFSET_PX * invZoom;

  return (
    <div
      ref={layerRef}
      className="element-layer nodrag nopan"
      onPointerDown={(event) => {
        if (event.target === event.currentTarget) {
          setSelected([]);
          setEditingTextId(null);
        }
      }}
      onClick={(event) => {
        // React Flow reads Cmd/Ctrl as its multi-select key, so the click that
        // ends a snap-free drag would toggle this design out of the selection.
        if (snapBypassed(event)) event.stopPropagation();
      }}
      onContextMenu={(event) => {
        if (event.target !== event.currentTarget) return;
        openLabelMenu(event);
      }}
    >
      {data.elements
        .filter((element) => !element.hidden)
        .map((element) => {
          const selected = selectedIds.includes(element.id);
          const ruleOff = ruleHidden.has(element.id);
          const handleSizePx = Math.min(
            handleBasePx,
            (Math.min(element.frame.wMm, element.frame.hMm) * MM_TO_PX) / 3,
          );
          const readout = elementReadout(element, {
            selected,
            selectionSize: selectedIds.length,
            rotating: rotating !== null,
            editingText: editingTextId === element.id,
            movingId,
          });
          return (
            <div
              key={element.id}
              className={`element-layer__hit${selected ? ' is-selected' : ''}${
                element.locked ? ' is-locked' : ''
              }${ruleOff ? ' is-rule-off' : ''}`}
              role="button"
              tabIndex={0}
              data-element-id={element.id}
              aria-label={`${elementDisplayName(element)} element${element.locked ? ', locked' : ''}${ruleOff ? ', not printed for this product' : ''}`}
              style={{
                left: element.frame.xMm * MM_TO_PX,
                top: element.frame.yMm * MM_TO_PX,
                width: element.frame.wMm * MM_TO_PX,
                height: element.frame.hMm * MM_TO_PX,
                transform: element.frame.rotationDeg
                  ? `rotate(${element.frame.rotationDeg}deg)`
                  : undefined,
              }}
              onPointerDown={(event) => startMoveGesture(event, element.id)}
              onContextMenu={(event) => openElementMenu(event, element.id)}
              onFocus={(event) => {
                const next = selectionAfterFocus(
                  selectedIds,
                  element.id,
                  event.currentTarget.matches(':focus-visible') && !isRestoringFocus(),
                );
                if (next) setSelected(next);
              }}
              onKeyDown={(event) => {
                if (event.key !== 'Enter' && event.key !== 'F2') return;
                event.preventDefault();
                event.stopPropagation();
                setSelected([element.id]);
                if (element.type === 'text' && !element.locked) setEditingTextId(element.id);
              }}
              onDoubleClick={(event) => {
                event.stopPropagation();
                if (element.type === 'text' && !element.locked) setEditingTextId(element.id);
              }}
            >
              {showsTransformHandles(element, selected, selectedIds.length)
                ? RESIZE_HANDLES.map((handle) => (
                    <div
                      key={handle}
                      className="element-layer__handle"
                      data-handle={handle}
                      style={{
                        ...handlePosition(handle),
                        width: handleSizePx,
                        height: handleSizePx,
                        marginLeft: -handleSizePx / 2,
                        marginTop: -handleSizePx / 2,
                        borderWidth: handleBorderPx,
                        cursor: handleCursor(handle, element.frame.rotationDeg),
                      }}
                      title={RESIZE_HANDLE_TITLE}
                      onPointerDown={(event) => startResizeGesture(event, element.id, handle)}
                    />
                  ))
                : null}
              {showsTransformHandles(element, selected, selectedIds.length) ? (
                <>
                  <div
                    className="element-layer__rotate-stem"
                    style={{
                      left: '50%',
                      top: -rotateOffsetPx,
                      width: Math.max(handleBorderPx * 0.7, 0.4),
                      height: rotateOffsetPx,
                      marginLeft: -Math.max(handleBorderPx * 0.7, 0.4) / 2,
                    }}
                  />
                  <div
                    className="element-layer__rotate"
                    role="button"
                    aria-label={`Rotate ${elementDisplayName(element)} element, ${Math.round(normaliseAngle(element.frame.rotationDeg ?? 0))} degrees`}
                    title="Drag to rotate. Hold Shift to snap to 15°."
                    style={{
                      left: '50%',
                      top: -rotateOffsetPx,
                      width: handleBasePx,
                      height: handleBasePx,
                      marginLeft: -handleBasePx / 2,
                      marginTop: -handleBasePx / 2,
                      borderWidth: handleBorderPx,
                    }}
                    onPointerDown={(event) => startRotateGesture(event, element.id)}
                  />
                </>
              ) : null}
              {readout ? (
                <div className="element-layer__size" aria-hidden="true">
                  {readout}
                </div>
              ) : null}
              {selected && ruleOff ? (
                <div className="element-layer__rule" aria-hidden="true">
                  <EyeOff size={10} strokeWidth={2.25} />
                </div>
              ) : null}
              {selected && element.locked ? (
                <div
                  className="element-layer__lock"
                  title={`Locked. Unlock with ${formatShortcut('mod+l', PLATFORM)} to move or resize.`}
                  aria-hidden="true"
                >
                  <Lock size={10} strokeWidth={2.25} />
                </div>
              ) : null}
            </div>
          );
        })}

      {guides.map((guide, index) => (
        <div
          key={index}
          className={`element-layer__guide element-layer__guide--${guide.orientation}`}
          style={
            guide.orientation === 'vertical'
              ? {
                  left: guide.positionMm * MM_TO_PX,
                  top: 0,
                  bottom: 0,
                }
              : {
                  top: guide.positionMm * MM_TO_PX,
                  left: 0,
                  right: 0,
                }
          }
        />
      ))}

      {rotating ? (
        <div
          className="element-layer__angle"
          role="status"
          style={{
            left: rotating.xMm * MM_TO_PX,
            top: rotating.yMm * MM_TO_PX,
            transform: `translate(${14 * invZoom}px, ${10 * invZoom}px) scale(${invZoom})`,
          }}
        >
          {Math.round(rotating.angleDeg)}°
        </div>
      ) : null}

      {editingElement ? (
        <InlineTextEditor
          nodeId={nodeId}
          element={editingElement}
          labelFill={data.background.fill}
          onClose={() => setEditingTextId(null)}
        />
      ) : null}
    </div>
  );
}
