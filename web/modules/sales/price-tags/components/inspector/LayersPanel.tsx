import { useEffect, useId, useMemo, useRef, useState } from 'react';
import type {
  FocusEvent as ReactFocusEvent,
  KeyboardEvent as ReactKeyboardEvent,
  MouseEvent as ReactMouseEvent,
  PointerEvent as ReactPointerEvent,
} from 'react';
import { EyeIcon, EyeOffIcon, LockIcon, LockOpenIcon } from 'lucide-react';
import type { LabelElement } from '../../lib/types';
import { isTypingTarget } from '../../lib/typingTarget';
import { useProjectStore } from '../../store/projectStore';
import { pluralize } from '../editor/editorChrome';
import { IconButton, InlineNameInput, InspectorSection, openSection } from './controls';
import { ELEMENT_ICONS, SHAPE_ICONS } from './ElementInspectorShared';
import {
  dropChangesOrder,
  dropGapFor,
  insertionIndexForGap,
  layerRows,
  rangeAnchor,
  rowDragStep,
  selectionAfterRowSelect,
  selectionInRowOrder,
} from './layersModel';
import type { LayerRow, PendingRowDrag, RowSelectModifiers } from './layersModel';
import type { JSX } from 'react';

const EMPTY_ELEMENTS: readonly LabelElement[] = [];
const LAYERS_SECTION_ID = 'layers';
const PHONE_QUERY = '(max-width: 860px)';
const DRAG_THRESHOLD_PX = 4;
const AUTOSCROLL_EDGE_PX = 24;
const AUTOSCROLL_STEP_PX = 8;
const LAST_COLUMN = 2;

type Column = 0 | 1 | 2;

/** The phone properties drawer is short, so the list starts collapsed there. */
function layersOpenByDefault(): boolean {
  if (typeof window === 'undefined' || !window.matchMedia) return true;
  return !window.matchMedia(PHONE_QUERY).matches;
}

function cssId(id: string): string {
  return typeof CSS !== 'undefined' && CSS.escape ? CSS.escape(id) : id;
}

function rowElements(grid: HTMLElement): HTMLElement[] {
  return Array.from(grid.querySelectorAll<HTMLElement>('[role="row"]'));
}

function cellAt(
  grid: HTMLElement | null,
  rowId: string | undefined,
  column: Column,
): HTMLElement | null {
  if (!grid || rowId === undefined) return null;
  const cell = grid.querySelector<HTMLElement>(
    `[data-layer-id="${cssId(rowId)}"] [data-column="${column}"]`,
  );
  if (!cell || column === 0) return cell;
  return cell.querySelector<HTMLElement>('button') ?? cell;
}

/** Scrolls only the list, so the properties panel never jumps. */
function revealRow(grid: HTMLElement, rowId: string): void {
  const row = grid.querySelector<HTMLElement>(`[data-layer-id="${cssId(rowId)}"]`);
  if (!row) return;
  const top = row.offsetTop;
  const bottom = top + row.offsetHeight;
  if (top < grid.scrollTop) grid.scrollTop = top;
  else if (bottom > grid.scrollTop + grid.clientHeight) grid.scrollTop = bottom - grid.clientHeight;
}

/** Opens the Layers section and moves keyboard focus into the list. */
export function revealLayersPanel(): void {
  openSection(LAYERS_SECTION_ID, layersOpenByDefault());
  if (typeof window === 'undefined') return;
  window.requestAnimationFrame(() =>
    window.requestAnimationFrame(() => {
      document
        .querySelector<HTMLElement>(
          '.layers-grid [data-column][tabindex="0"], .layers-grid [data-column] [tabindex="0"]',
        )
        ?.focus();
    }),
  );
}

export function LayersPanel({ nodeId }: { nodeId: string }): JSX.Element | null {
  const elements = useProjectStore(
    (state) => state.nodes.find((node) => node.id === nodeId)?.data.elements,
  );
  const selectedIds = useProjectStore((state) => state.selectedElementIds);
  const rows = useMemo(() => layerRows(elements ?? EMPTY_ELEMENTS), [elements]);
  const selectedCount = selectionInRowOrder(rows, selectedIds).length;
  const summary =
    selectedCount > 0
      ? `${pluralize(rows.length, 'layer')} · ${selectedCount} selected`
      : pluralize(rows.length, 'layer');

  if (!elements) return null;
  return (
    <div className="layers-panel">
      <InspectorSection
        id={LAYERS_SECTION_ID}
        title="Layers"
        defaultOpen={layersOpenByDefault()}
        summary={summary}
      >
        {rows.length === 0 ? (
          <p className="layers-panel__empty">
            No elements yet. Add text, prices or images from the Create panel.
          </p>
        ) : (
          <LayerGrid nodeId={nodeId} rows={rows} selectedIds={selectedIds} />
        )}
      </InspectorSection>
    </div>
  );
}

interface DragState extends PendingRowDrag {
  rowId: string;
  moving: string[] | null;
}

interface LayerGridProps {
  nodeId: string;
  rows: LayerRow[];
  selectedIds: string[];
}

function LayerGrid({ nodeId, rows, selectedIds }: LayerGridProps): JSX.Element {
  const setSelected = useProjectStore((state) => state.setSelectedElements);
  const stepElements = useProjectStore((state) => state.stepElements);
  const moveElementsToIndex = useProjectStore((state) => state.moveElementsToIndex);
  const toggleLocked = useProjectStore((state) => state.toggleElementsLocked);
  const toggleHidden = useProjectStore((state) => state.toggleElementsHidden);
  const updateElement = useProjectStore((state) => state.updateElement);
  const removeElements = useProjectStore((state) => state.removeElements);

  const gridRef = useRef<HTMLDivElement>(null);
  const hintId = useId();
  const [focus, setFocus] = useState<{ rowId: string | null; column: Column }>({
    rowId: null,
    column: 0,
  });
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [drop, setDrop] = useState<{ top: number } | null>(null);
  const [draggingIds, setDraggingIds] = useState<readonly string[]>([]);
  const anchorRef = useRef<string | null>(null);
  const pendingFocus = useRef(false);
  const refocusAfterRename = useRef(false);
  const drag = useRef<DragState | null>(null);
  const stopWatchingRelease = useRef<(() => void) | null>(null);
  const suppressClick = useRef(false);
  const rowsRef = useRef(rows);
  rowsRef.current = rows;

  const selected = useMemo(() => new Set(selectedIds), [selectedIds]);
  const byFocus = rows.findIndex((row) => row.id === focus.rowId);
  const bySelection = rows.findIndex((row) => selected.has(row.id));
  const focusIndex = byFocus >= 0 ? byFocus : Math.max(bySelection, 0);
  const focusRow = rows[focusIndex];

  const moveFocus = (rowId: string, column: Column) => {
    pendingFocus.current = true;
    setFocus({ rowId, column });
  };

  useEffect(() => {
    if (!pendingFocus.current) return;
    pendingFocus.current = false;
    cellAt(gridRef.current, focusRow?.id, focus.column)?.focus();
  });

  const selectionKey = selectedIds.join('|');
  useEffect(() => {
    const grid = gridRef.current;
    if (!grid || grid.contains(document.activeElement)) return;
    const first = rowsRef.current.find((row) => selectedIds.includes(row.id));
    if (!first) return;
    setFocus((current) => (current.rowId === first.id ? current : { rowId: first.id, column: 0 }));
    revealRow(grid, first.id);
    // Keyed by the selection's ids, not the array's identity on each render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectionKey]);

  const select = (rowId: string, modifiers: RowSelectModifiers = {}) => {
    const next = selectionAfterRowSelect(rows, selectedIds, anchorRef.current, rowId, modifiers);
    anchorRef.current = modifiers.range
      ? rangeAnchor(rows, selectedIds, anchorRef.current, rowId)
      : rowId;
    setSelected(next);
  };

  const finishRename = (rowId: string) => {
    setRenamingId(null);
    if (refocusAfterRename.current) {
      refocusAfterRename.current = false;
      moveFocus(rowId, 0);
    }
  };

  const onGridFocus = (event: ReactFocusEvent<HTMLDivElement>) => {
    const target = event.target as HTMLElement;
    const cell = target.closest<HTMLElement>('[data-column]');
    const row = target.closest<HTMLElement>('[data-layer-id]');
    if (!cell || !row) return;
    const rowId = row.dataset.layerId ?? null;
    const column = Number(cell.dataset.column) as Column;
    setFocus((current) =>
      current.rowId === rowId && current.column === column ? current : { rowId, column },
    );
  };

  const onKeyDown = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    if (isTypingTarget(event.target) || !focusRow) return;
    const mod = event.metaKey || event.ctrlKey;
    const onButton = event.target instanceof HTMLElement && event.target.tagName === 'BUTTON';

    const goTo = (index: number) => {
      event.preventDefault();
      const target = rows[Math.min(Math.max(index, 0), rows.length - 1)];
      if (!mod) select(target!.id, { range: event.shiftKey });
      moveFocus(target!.id, focus.column);
    };

    switch (event.key) {
      case 'ArrowUp':
      case 'ArrowDown': {
        if (event.altKey) {
          event.preventDefault();
          const ids = selected.has(focusRow.id)
            ? selectionInRowOrder(rows, selectedIds)
            : [focusRow.id];
          stepElements(nodeId, ids, event.key === 'ArrowUp' ? 'up' : 'down');
          moveFocus(focusRow.id, focus.column);
          return;
        }
        goTo(focusIndex + (event.key === 'ArrowUp' ? -1 : 1));
        return;
      }
      case 'Home':
        goTo(0);
        return;
      case 'End':
        goTo(rows.length - 1);
        return;
      case 'ArrowLeft':
      case 'ArrowRight': {
        event.preventDefault();
        const step = event.key === 'ArrowRight' ? 1 : -1;
        const column = Math.min(Math.max(focus.column + step, 0), LAST_COLUMN) as Column;
        moveFocus(focusRow.id, column);
        return;
      }
      case 'Enter':
      case ' ':
        if (onButton) return;
        event.preventDefault();
        select(focusRow.id, { range: event.shiftKey, toggle: mod });
        return;
      case 'F2':
        event.preventDefault();
        setRenamingId(focusRow.id);
        return;
      case 'Delete':
      case 'Backspace': {
        event.preventDefault();
        const ids = selected.has(focusRow.id) ? selectedIds : [focusRow.id];
        const after =
          rows.slice(focusIndex).find((row) => !ids.includes(row.id)) ??
          [...rows].reverse().find((row) => !ids.includes(row.id));
        removeElements(nodeId, [...ids]);
        if (after) moveFocus(after.id, 0);
        return;
      }
      case 'Escape':
        if (drag.current?.moving) {
          event.preventDefault();
          event.stopPropagation();
          resetDrag();
        }
        return;
      default:
    }
  };

  const onRowClick = (event: ReactMouseEvent<HTMLDivElement>, rowId: string) => {
    if (suppressClick.current) {
      suppressClick.current = false;
      return;
    }
    const target = event.target as HTMLElement;
    if (target.closest('button, input')) return;
    select(rowId, {
      range: event.shiftKey,
      toggle: event.metaKey || event.ctrlKey,
    });
    setFocus({ rowId, column: 0 });
  };

  const gapTop = (grid: HTMLElement, gap: number): number => {
    const elements = rowElements(grid);
    if (elements.length === 0) return 0;
    if (gap < elements.length) return elements[gap]!.offsetTop;
    const last = elements[elements.length - 1];
    return last!.offsetTop + last!.offsetHeight;
  };

  const currentElements = (): readonly LabelElement[] =>
    useProjectStore.getState().nodes.find((node) => node.id === nodeId)?.data.elements ??
    EMPTY_ELEMENTS;

  const resetDrag = () => {
    stopWatchingRelease.current?.();
    drag.current = null;
    setDrop(null);
    setDraggingIds([]);
  };

  useEffect(() => () => stopWatchingRelease.current?.(), []);

  // The rows only capture the pointer once a drag starts, so a press released
  // outside the list is ended here instead of lingering until the next hover.
  const watchRelease = (pointerId: number) => {
    stopWatchingRelease.current?.();
    const onRelease = (event: PointerEvent) => {
      if (event.pointerId !== pointerId) return;
      if (drag.current?.pointerId === pointerId) resetDrag();
      else stop();
    };
    const stop = () => {
      window.removeEventListener('pointerup', onRelease);
      window.removeEventListener('pointercancel', onRelease);
      stopWatchingRelease.current = null;
    };
    window.addEventListener('pointerup', onRelease);
    window.addEventListener('pointercancel', onRelease);
    stopWatchingRelease.current = stop;
  };

  const onRowPointerDown = (event: ReactPointerEvent<HTMLDivElement>, rowId: string) => {
    suppressClick.current = false;
    if (event.button !== 0 || renamingId !== null) return;
    if ((event.target as HTMLElement).closest('button, input')) return;
    drag.current = {
      pointerId: event.pointerId,
      rowId,
      startY: event.clientY,
      moving: null,
    };
    watchRelease(event.pointerId);
  };

  const onRowPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    const state = drag.current;
    const grid = gridRef.current;
    const step = rowDragStep(state, event, DRAG_THRESHOLD_PX);
    if (step === 'reset') resetDrag();
    if (step !== 'drag' || !state || !grid) return;
    if (!state.moving) {
      if (selected.has(state.rowId)) {
        state.moving = selectionInRowOrder(rows, selectedIds);
      } else {
        state.moving = [state.rowId];
        anchorRef.current = state.rowId;
        setSelected([state.rowId]);
      }
      try {
        event.currentTarget.setPointerCapture(event.pointerId);
      } catch {
        // Synthetic or stale pointers cannot be captured; the drag still works.
      }
      setDraggingIds(state.moving);
    }
    const bounds = grid.getBoundingClientRect();
    if (event.clientY < bounds.top + AUTOSCROLL_EDGE_PX) grid.scrollTop -= AUTOSCROLL_STEP_PX;
    else if (event.clientY > bounds.bottom - AUTOSCROLL_EDGE_PX)
      grid.scrollTop += AUTOSCROLL_STEP_PX;
    const boxes = rowElements(grid).map((row) => {
      const rect = row.getBoundingClientRect();
      return { top: rect.top, height: rect.height };
    });
    const gap = dropGapFor(event.clientY, boxes);
    setDrop(
      dropChangesOrder(currentElements(), state.moving, gap) ? { top: gapTop(grid, gap) } : null,
    );
  };

  const onRowPointerUp = (event: ReactPointerEvent<HTMLDivElement>) => {
    const state = drag.current;
    if (!state || state.pointerId !== event.pointerId) return;
    const grid = gridRef.current;
    const moving = state.moving;
    resetDrag();
    if (!moving) return;
    suppressClick.current = true;
    try {
      event.currentTarget.releasePointerCapture(event.pointerId);
    } catch {
      // Already released.
    }
    if (!grid) return;
    const boxes = rowElements(grid).map((row) => {
      const rect = row.getBoundingClientRect();
      return { top: rect.top, height: rect.height };
    });
    const gap = dropGapFor(event.clientY, boxes);
    const elements = currentElements();
    if (!dropChangesOrder(elements, moving, gap)) return;
    moveElementsToIndex(nodeId, moving, insertionIndexForGap(elements, moving, gap));
  };

  const onRowPointerCancel = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (drag.current?.pointerId === event.pointerId) resetDrag();
  };

  return (
    <>
      <p id={hintId} className="sr-only">
        Front of the stack first. Arrow keys move through layers, Shift extends the selection, Alt
        with Up or Down moves the selected layers, F2 renames.
      </p>
      <div
        ref={gridRef}
        className={`layers-grid${draggingIds.length > 0 ? ' is-dragging' : ''}`}
        role="grid"
        aria-label="Layers"
        aria-describedby={hintId}
        aria-multiselectable="true"
        aria-rowcount={rows.length}
        aria-colcount={LAST_COLUMN + 1}
        onFocus={onGridFocus}
        onKeyDown={onKeyDown}
      >
        {rows.map((row, rowIndex) => {
          const isSelected = selected.has(row.id);
          const isFocusRow = row.id === focusRow?.id;
          const tabIndexFor = (column: Column) => (isFocusRow && focus.column === column ? 0 : -1);
          const Icon =
            row.type === 'shape' && row.shape ? SHAPE_ICONS[row.shape] : ELEMENT_ICONS[row.type];
          const status = [row.locked ? 'locked' : null, row.hidden ? 'hidden' : null]
            .filter(Boolean)
            .join(', ');
          const classes = ['layers-grid__row'];
          if (isSelected) classes.push('is-selected');
          if (row.hidden) classes.push('is-hidden');
          if (row.locked) classes.push('is-locked');
          if (draggingIds.includes(row.id)) classes.push('is-moving');
          return (
            <div
              key={row.id}
              role="row"
              aria-rowindex={rowIndex + 1}
              aria-selected={isSelected}
              data-layer-id={row.id}
              className={classes.join(' ')}
              onClick={(event) => onRowClick(event, row.id)}
              onDoubleClick={(event) => {
                if ((event.target as HTMLElement).closest('button')) return;
                setRenamingId(row.id);
              }}
              onPointerDown={(event) => onRowPointerDown(event, row.id)}
              onPointerMove={onRowPointerMove}
              onPointerUp={onRowPointerUp}
              onPointerCancel={onRowPointerCancel}
            >
              <div
                role="gridcell"
                data-column="0"
                className="layers-grid__name"
                tabIndex={tabIndexFor(0)}
                onKeyDownCapture={(event) => {
                  if (renamingId === row.id && (event.key === 'Enter' || event.key === 'Escape'))
                    refocusAfterRename.current = true;
                }}
              >
                <span className="layers-grid__icon" aria-hidden="true">
                  <Icon size={14} />
                </span>
                {renamingId === row.id ? (
                  <InlineNameInput
                    className="layers-grid__rename"
                    autoFocus
                    value={row.name}
                    placeholder={row.name}
                    ariaLabel={`Rename ${row.name}`}
                    onCommit={(next) => {
                      if (next !== row.name)
                        updateElement(
                          nodeId,
                          row.id,
                          { name: next || undefined },
                          `name:${row.id}`,
                        );
                    }}
                    onDone={() => finishRename(row.id)}
                  />
                ) : (
                  <span className="layers-grid__label" title={row.name}>
                    {row.name}
                  </span>
                )}
                {status ? <span className="sr-only">, {status}</span> : null}
              </div>
              <div role="gridcell" data-column="1" className="layers-grid__action">
                <IconButton
                  ghost
                  title={`Lock ${row.name}`}
                  tooltip={`${row.locked ? 'Unlock' : 'Lock'} ${row.name}`}
                  active={row.locked}
                  tabIndex={tabIndexFor(1)}
                  onClick={() => toggleLocked(nodeId, [row.id])}
                >
                  {row.locked ? <LockIcon size={13} /> : <LockOpenIcon size={13} />}
                </IconButton>
              </div>
              <div role="gridcell" data-column="2" className="layers-grid__action">
                <IconButton
                  ghost
                  title={`Hide ${row.name}`}
                  tooltip={`${row.hidden ? 'Show' : 'Hide'} ${row.name}`}
                  active={row.hidden}
                  tabIndex={tabIndexFor(2)}
                  onClick={() => toggleHidden(nodeId, [row.id])}
                >
                  {row.hidden ? <EyeOffIcon size={13} /> : <EyeIcon size={13} />}
                </IconButton>
              </div>
            </div>
          );
        })}
        {drop ? (
          <div className="layers-grid__drop" style={{ top: drop.top }} aria-hidden="true" />
        ) : null}
      </div>
    </>
  );
}
