import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type FocusEvent,
  type ReactNode,
} from 'react';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import {
  chromeText,
  cn,
  EmptyState,
  focusRing,
  SegmentedBarSvg,
  Skeleton,
  SpotIllustration,
  type SegmentedBarItem,
} from '@linearbits/sdk/ui';
import type { ErpTone } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { FOCUSABLE_SELECTOR } from '@linearbits/shared/ui/focusable';

export interface ErpBoardColumn {
  readonly id: string;
  readonly title: string;
  readonly tone?: ErpTone | undefined;
  /** Shown under the title: a total, a due count. */
  readonly meta?: string | undefined;
  /**
   * What an empty column shows instead of the board's `emptyColumn` text (a
   * `NoMatches` with a Clear when a filter hid every card of this stage).
   */
  readonly empty?: ReactNode;
}

const DRAG_TYPE = 'application/x-erp-board-card';

interface CardPlace {
  readonly key: string;
  readonly column: string;
}

function placeOf(target: EventTarget | null): CardPlace | null {
  const card = target instanceof Element ? target.closest<HTMLElement>('[data-board-card]') : null;
  const key = card?.dataset['boardCard'];
  const column = card?.dataset['cardColumn'];
  return key !== undefined && column !== undefined ? { key, column } : null;
}

function findIn(board: HTMLElement, attribute: string, value: string): HTMLElement | undefined {
  return Array.from(board.querySelectorAll<HTMLElement>(`[${attribute}]`)).find(
    (el) => el.getAttribute(attribute) === value,
  );
}

/** A card's first control (its title link, its Move-to menu), or the card itself. */
function focusCard(card: HTMLElement) {
  (card.querySelector<HTMLElement>(FOCUSABLE_SELECTOR) ?? card).focus();
}

/**
 * Where focus goes once the focused card has moved: the card in its new
 * column, or (when it left the board) the next card of its old column, then
 * the one before it, then the column itself.
 */
function refocusAfterMove(
  board: HTMLElement,
  card: CardPlace,
  before: ReadonlyMap<string, readonly string[]>,
  now: ReadonlyMap<string, readonly string[]>,
): CardPlace | null {
  const column = [...now].find(([, keys]) => keys.includes(card.key))?.[0];
  if (column === card.column) return card;
  if (column !== undefined) {
    const moved = findIn(board, 'data-board-card', card.key);
    if (moved) focusCard(moved);
    return { key: card.key, column };
  }
  const old = before.get(card.column) ?? [];
  const at = old.indexOf(card.key);
  const left = now.get(card.column) ?? [];
  const neighbour = [...old.slice(at + 1), ...old.slice(0, Math.max(at, 0)).reverse()].find((key) =>
    left.includes(key),
  );
  if (neighbour === undefined) {
    findIn(board, 'data-board-column', card.column)?.focus();
    return null;
  }
  const next = findIn(board, 'data-board-card', neighbour);
  if (next) focusCard(next);
  return { key: neighbour, column: card.column };
}

/**
 * A card's "Move to" row: the select only picks a stage, and the Move button
 * commits it, so browsing the options with the arrow keys never moves the card.
 */
function MoveTo({
  targets,
  onMove,
}: {
  readonly targets: readonly ErpBoardColumn[];
  readonly onMove: (column: string) => void;
}) {
  const [target, setTarget] = useState('');
  const chosen = targets.some((column) => column.id === target) ? target : '';
  return (
    <div data-print="hide" className="mt-1.5 flex items-center gap-1.5">
      <label className="flex min-w-0 flex-1 items-center gap-1.5">
        <span className={cn(chromeText.xs, 'text-ink3')}>Move to</span>
        <select
          aria-label="Move to another stage"
          className={cn(
            chromeText.xs,
            focusRing,
            'erp-board__move min-w-0 flex-1 rounded border border-border-control bg-field px-1 py-0.5 text-ink2 hover:border-border-control-hover',
          )}
          value={chosen}
          onChange={(event) => setTarget(event.target.value)}
        >
          <option value="">Choose…</option>
          {targets.map((column) => (
            <option key={column.id} value={column.id}>
              {column.title}
            </option>
          ))}
        </select>
      </label>
      <button
        tabIndex={!chosen ? -1 : 0}
        type="button"
        disabled={!chosen}
        className={cn(
          chromeText.xs,
          focusRing,
          'rounded border border-border-control bg-control px-1.5 py-0.5 font-medium text-ink2 transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-ink disabled:opacity-50',
        )}
        onClick={() => {
          if (!chosen) return;
          setTarget('');
          onMove(chosen);
        }}
      >
        Move
      </button>
    </div>
  );
}

/**
 * A kanban board: one column per status, cards grouped by `columnOf`. With
 * `onMove`, cards drag between columns, and each card's `moveTargets` let a
 * keyboard user move it from the card's own menu (pick a stage, then Move), so
 * dragging is never the only way. When the focused card moves (a drag, its Move-to menu, its own
 * buttons), focus follows it to its new column, or to the next card of its old
 * column when it left the board, instead of falling to the page.
 */
export function ErpBoard<Item>({
  label,
  columns,
  items,
  itemKey,
  columnOf,
  renderCard,
  onMove,
  canMove,
  loading = false,
  busy = false,
  emptyColumn = 'Nothing here',
  headingLevel = 3,
}: {
  readonly label: string;
  readonly columns: readonly ErpBoardColumn[];
  readonly items: readonly Item[];
  readonly itemKey: (item: Item) => string;
  readonly columnOf: (item: Item) => string;
  readonly renderCard: (item: Item) => ReactNode;
  /** Called after a drop on another column; reject by throwing (the card snaps back). */
  readonly onMove?: ((item: Item, toColumn: string) => void | Promise<void>) | undefined;
  /** Whether `item` may move to `toColumn` (allowed lifecycle steps). */
  readonly canMove?: ((item: Item, toColumn: string) => boolean) | undefined;
  readonly loading?: boolean;
  /** The cards are about to be replaced: dimmed, and not for the pointer. */
  readonly busy?: boolean;
  readonly emptyColumn?: string;
  /** Column title level: 3 inside a titled section (default), 2 straight on a page. */
  readonly headingLevel?: 2 | 3 | undefined;
}) {
  const ColumnHeading = headingLevel === 2 ? 'h2' : 'h3';
  const [dragging, setDragging] = useState<string | null>(null);
  const [over, setOver] = useState<string | null>(null);
  const foldStorageKey = `lb:board-fold:${label.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`;
  const [foldedCols, setFoldedCols] = useState<readonly string[]>(() => {
    try {
      const raw =
        typeof window !== 'undefined' ? window.localStorage.getItem(foldStorageKey) : null;
      if (!raw) return [];
      const parsed: unknown = JSON.parse(raw);
      return Array.isArray(parsed) ? parsed.filter((v): v is string => typeof v === 'string') : [];
    } catch {
      return [];
    }
  });
  const toggleFoldColumn = (colId: string) => {
    const next = foldedCols.includes(colId)
      ? foldedCols.filter((id) => id !== colId)
      : [...foldedCols, colId];
    setFoldedCols(next);
    try {
      window.localStorage.setItem(foldStorageKey, JSON.stringify(next));
    } catch {
      // Ignore storage errors
    }
  };
  const { byKey, cardsOf, keysOf } = useMemo(() => {
    const byKey = new Map<string, Item>();
    const cardsOf = new Map<string, Item[]>();
    const keysOf = new Map<string, string[]>();
    for (const { id } of columns) {
      cardsOf.set(id, []);
      keysOf.set(id, []);
    }
    for (const item of items) {
      const key = itemKey(item);
      const column = columnOf(item);
      byKey.set(key, item);
      cardsOf.get(column)?.push(item);
      keysOf.get(column)?.push(key);
    }
    return { byKey, cardsOf, keysOf };
  }, [columns, items, itemKey, columnOf]);
  const draggedItem = dragging ? byKey.get(dragging) : undefined;
  const boardSegments: readonly SegmentedBarItem[] = columns.map((column) => ({
    label: column.title,
    value: (cardsOf.get(column.id) ?? []).length,
    tone:
      column.tone === 'good' ||
      column.tone === 'warn' ||
      column.tone === 'bad' ||
      column.tone === 'accent'
        ? column.tone
        : 'default',
  }));
  const boardRef = useRef<HTMLDivElement>(null);
  const focused = useRef<CardPlace | null>(null);
  const placed = useRef<ReadonlyMap<string, readonly string[]>>(new Map());

  useLayoutEffect(() => {
    const before = placed.current;
    placed.current = keysOf;
    const board = boardRef.current;
    const card = focused.current;
    if (!board || !card) return;
    const active = document.activeElement;
    if (active && active !== document.body && active.isConnected) return;
    focused.current = refocusAfterMove(board, card, before, keysOf);
  });

  useEffect(() => {
    const onPointerDown = (event: PointerEvent) => {
      const target = event.target;
      const element =
        target instanceof Element ? target : target instanceof Node ? target.parentElement : null;
      if (!element || boardRef.current?.contains(element)) return;
      if (element.closest('[aria-modal="true"]')) return;
      focused.current = null;
    };
    document.addEventListener('pointerdown', onPointerDown, true);
    return () => document.removeEventListener('pointerdown', onPointerDown, true);
  }, []);

  const onFocus = (event: FocusEvent<HTMLElement>) => {
    if (event.currentTarget.contains(event.target)) focused.current = placeOf(event.target);
  };
  const onBlur = (event: FocusEvent<HTMLElement>) => {
    const next = event.relatedTarget;
    if (
      next instanceof Element &&
      !event.currentTarget.contains(next) &&
      !next.closest('[aria-modal="true"]')
    ) {
      focused.current = null;
    }
  };

  const allowed = (item: Item | undefined, column: string) =>
    item !== undefined &&
    columnOf(item) !== column &&
    onMove !== undefined &&
    (canMove ? canMove(item, column) : true);

  const onDrop = (event: DragEvent<HTMLElement>, column: string) => {
    event.preventDefault();
    const key = event.dataTransfer.getData(DRAG_TYPE) || dragging;
    setDragging(null);
    setOver(null);
    const item = key ? byKey.get(key) : undefined;
    if (item && allowed(item, column)) void onMove?.(item, column);
  };

  return (
    <div
      aria-busy={busy || undefined}
      className={cn(
        'flex min-h-0 flex-col gap-1.5 transition-opacity duration-150',
        busy && 'pointer-events-none opacity-50 select-none',
      )}
    >
      {columns.length > 1 && items.length > 0 && (
        <div
          data-print="hide"
          className="flex items-center justify-between gap-2 rounded-lg border border-border-default bg-surface-75 px-2.5 py-1"
        >
          <span className={cn(chromeText.xs, 'font-medium tabular-nums text-ink3')}>
            {formatCount(items.length)} across {columns.length} stages
          </span>
          <SegmentedBarSvg
            segments={boardSegments}
            width={132}
            height={5}
            title={`${label} stage distribution`}
          />
        </div>
      )}
      <div
        ref={boardRef}
        role="list"
        aria-label={label}
        onFocus={onFocus}
        onBlur={onBlur}
        className="erp-board flex min-h-0 gap-1.5 overflow-x-auto pb-1.5"
      >
        {columns.map((column) => {
          const cards = cardsOf.get(column.id) ?? [];
          const keys = keysOf.get(column.id) ?? [];
          const destinations = onMove ? columns.filter((c) => c.id !== column.id) : [];
          const droppable = draggedItem !== undefined && allowed(draggedItem, column.id);
          const folded = foldedCols.includes(column.id);
          return (
            <section
              role="listitem"
              key={column.id}
              aria-label={`${column.title}: ${cards.length}`}
              tabIndex={-1}
              data-board-column={column.id}
              data-tone={column.tone ?? 'neutral'}
              className={cn(
                focusRing,
                'erp-board__col flex shrink-0 flex-col rounded-[var(--radius)] border border-border-default bg-surface-75 transition-[width] duration-150 motion-reduce:transition-none',
                folded ? 'w-10 items-center' : 'w-60',
                droppable && 'erp-board__col--droppable',
                droppable && over === column.id && 'erp-board__col--over',
              )}
              onDragOver={(event) => {
                if (!droppable) return;
                event.preventDefault();
                event.dataTransfer.dropEffect = 'move';
                setOver(column.id);
              }}
              onDragLeave={() => setOver((current) => (current === column.id ? null : current))}
              onDrop={(event) => onDrop(event, column.id)}
            >
              {folded ? (
                <div className="flex flex-1 flex-col items-center gap-2 px-1 py-2">
                  <button
                    tabIndex={0}
                    type="button"
                    onClick={() => toggleFoldColumn(column.id)}
                    aria-expanded={false}
                    aria-label={`Expand ${column.title} column`}
                    title={`Expand ${column.title}`}
                    className={cn(
                      focusRing,
                      'grid size-6 place-items-center rounded text-ink3 hover:bg-panel hover:text-ink pointer-coarse:size-11',
                    )}
                  >
                    <ChevronRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
                  </button>
                  <span
                    aria-hidden="true"
                    className="erp-board__dot size-2 shrink-0 rounded-full"
                  />
                  <span
                    className={cn(
                      chromeText.xs,
                      'erp-board__count rounded-full px-1 font-semibold tabular-nums',
                    )}
                  >
                    {formatCount(cards.length)}
                  </span>
                  <ColumnHeading
                    className={cn(
                      chromeText.xs,
                      'mt-1 font-semibold text-ink2 [writing-mode:vertical-rl]',
                    )}
                  >
                    {column.title}
                  </ColumnHeading>
                </div>
              ) : (
                <>
                  <header className="erp-board__head flex items-center gap-1.5 px-2 py-1.5">
                    <span
                      aria-hidden="true"
                      className="erp-board__dot size-2 shrink-0 rounded-full"
                    />
                    <ColumnHeading
                      className={cn(
                        chromeText.xs,
                        'min-w-0 flex-1 truncate font-semibold text-ink',
                      )}
                    >
                      {column.title}
                    </ColumnHeading>
                    <span
                      className={cn(
                        chromeText.xs,
                        'erp-board__count rounded-full px-1.5 font-medium tabular-nums',
                      )}
                    >
                      {formatCount(cards.length)}
                    </span>
                    <button
                      tabIndex={0}
                      type="button"
                      data-print="hide"
                      onClick={() => toggleFoldColumn(column.id)}
                      aria-expanded={true}
                      aria-label={`Collapse ${column.title} column`}
                      title={`Collapse ${column.title}`}
                      className={cn(
                        focusRing,
                        'grid size-5 shrink-0 place-items-center rounded text-ink3 hover:bg-panel hover:text-ink pointer-coarse:size-11',
                      )}
                    >
                      <ChevronLeftIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
                    </button>
                  </header>
                  {column.meta && (
                    <p className={cn(chromeText.xs, '-mt-0.5 px-2 pb-1 text-ink3')}>
                      {column.meta}
                    </p>
                  )}
                  <ul className="flex min-h-14 flex-col gap-1 overflow-y-auto px-1.5 pb-1.5">
                    {loading && cards.length === 0 ? (
                      [0, 1].map((n) => (
                        <li key={n} aria-hidden="true">
                          <Skeleton className="h-14 w-full" />
                        </li>
                      ))
                    ) : cards.length === 0 ? (
                      column.empty === undefined || typeof column.empty === 'string' ? (
                        <li
                          className={cn(
                            chromeText.xs,
                            'flex flex-col items-center gap-1 px-1 py-2.5 text-center text-ink3',
                          )}
                        >
                          <SpotIllustration name="empty-board" size="sm" className="opacity-70" />
                          <span>{column.empty ?? emptyColumn}</span>
                        </li>
                      ) : (
                        <li className="min-w-0">{column.empty}</li>
                      )
                    ) : (
                      cards.map((item, index) => {
                        const key = keys[index]!;
                        const targets = canMove
                          ? destinations.filter((c) => canMove(item, c.id))
                          : destinations;
                        return (
                          <li
                            key={key}
                            tabIndex={-1}
                            data-board-card={key}
                            data-card-column={column.id}
                            draggable={targets.length > 0}
                            onDragStart={(event) => {
                              event.dataTransfer.setData(DRAG_TYPE, key);
                              event.dataTransfer.effectAllowed = 'move';
                              focused.current = { key, column: column.id };
                              setDragging(key);
                            }}
                            onDragEnd={() => {
                              setDragging(null);
                              setOver(null);
                            }}
                            className={cn(
                              focusRing,
                              'erp-board__card group relative rounded-[calc(var(--erp-card-radius)-2px)] border border-border-default bg-surface-100 p-2 transition-colors hover:border-[var(--eh-line,var(--border-control-hover))]',
                              targets.length > 0 && 'cursor-grab active:cursor-grabbing',
                              dragging === key && 'opacity-50',
                            )}
                          >
                            {renderCard(item)}
                            {targets.length > 0 && (
                              <MoveTo targets={targets} onMove={(to) => void onMove?.(item, to)} />
                            )}
                          </li>
                        );
                      })
                    )}
                  </ul>
                </>
              )}
            </section>
          );
        })}
        {!loading && columns.length === 0 && (
          <EmptyState
            illustration="empty-board"
            title="No stages to show"
            hint="This board has no columns yet."
          />
        )}
      </div>
    </div>
  );
}
