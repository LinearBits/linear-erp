import { useCallback, useMemo, useRef, useState } from 'react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { useStore, useStoreApi } from '@xyflow/react';
import { EyeOffIcon, LockIcon } from 'lucide-react';
import type { Frame, LabelData, LabelElement } from '../../lib/types';
import { MM_TO_PX } from '../../lib/units';
import {
  RESIZE_HANDLES,
  type ResizeHandle,
  type SnapGuide,
  isAspectLocked,
  moveGroupWithModifiers,
  normaliseAngle,
  resizeWithModifiers,
  rotationFromDrag,
  snapTargets,
  snapThresholdMm,
  type GestureSnap,
  type SnapTargets,
} from '../../lib/snapping';
import { usePointerDragMm } from './useElementDrag';
import { isRestoringFocus } from '../../hooks/useModalDialog';
import { useProjectStore, type HistorySnapshot } from '../../store/projectStore';
import { formatShortcut } from '../editor/editorChrome';
import { elementDisplayName } from '../inspector/inspectorMath';
import {
  cloneDragBase,
  duplicateDragReady,
  elementReadout,
  framesAtBase,
  handleCursor,
  handlePosition,
  lockMenuTitles,
  PLATFORM,
  RESIZE_HANDLE_TITLE,
  ROTATE_OFFSET_PX,
  ROTATE_SNAP_DEG,
  selectionAfterFocus,
  selectionAfterPointerDown,
  shiftPressSelection,
  showsTransformHandles,
  snapBypassed,
  snapCandidateFrames,
  stackMenuItems,
} from './elementLayerModel';
import { openElementContextMenu, openLabelContextMenu } from './elementLayerMenus';
import { InlineTextEditor } from './InlineTextEditor';
import './contextMenu.css';

export {
  cloneDragBase,
  duplicateDragReady,
  elementReadout,
  framesAtBase,
  handleCursor,
  lockMenuTitles,
  selectionAfterFocus,
  selectionAfterPointerDown,
  shiftPressSelection,
  showsTransformHandles,
  snapBypassed,
  snapCandidateFrames,
  stackMenuItems,
};

interface ElementLayerProps {
  nodeId: string;
  data: LabelData;
  /** Elements a showWhen rule hides for the bound product; drawn as ghosts. */
  ruleHiddenIds?: readonly string[] | undefined;
}

export function ElementLayer({ nodeId, data, ruleHiddenIds }: ElementLayerProps) {
  const runtime = useAppRuntime();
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
        openLabelContextMenu({ event, nodeId, data, at: pointerToMm(event), runtime });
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
              onContextMenu={(event) =>
                openElementContextMenu({
                  event,
                  nodeId,
                  data,
                  selectedIds,
                  setSelected,
                  elementId: element.id,
                  runtime,
                })
              }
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
                    tabIndex={0}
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
                  <EyeOffIcon size={10} strokeWidth={2.25} />
                </div>
              ) : null}
              {selected && element.locked ? (
                <div
                  className="element-layer__lock"
                  title={`Locked. Unlock with ${formatShortcut('mod+l', PLATFORM)} to move or resize.`}
                  aria-hidden="true"
                >
                  <LockIcon size={10} strokeWidth={2.25} />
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
