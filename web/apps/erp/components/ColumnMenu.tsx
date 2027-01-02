import { useState, type DragEvent } from 'react';
import { ArrowDownIcon, ArrowUpIcon, GripVerticalIcon, PinIcon, RotateCcwIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import type { ErpEntityField } from '@erp/kit/entity';

/** Applies saved user column order + pinned column priority while preserving any new schema fields. */
export function applyColumnLayout(
  allColumns: readonly ErpEntityField[],
  hidden: ReadonlySet<string>,
  order: readonly string[] | undefined,
  pinned: string | undefined,
): {
  readonly orderedColumns: readonly ErpEntityField[];
  readonly shownFields: readonly ErpEntityField[];
  readonly pinnedCount: number;
} {
  const byKey = new Map(allColumns.map((col) => [col.key, col]));
  const ordered: ErpEntityField[] = [];
  const seen = new Set<string>();
  if (order?.length) {
    for (const key of order) {
      const col = byKey.get(key);
      if (col && !seen.has(key)) {
        ordered.push(col);
        seen.add(key);
      }
    }
  }
  for (const col of allColumns) {
    if (!seen.has(col.key)) {
      ordered.push(col);
      seen.add(col.key);
    }
  }
  if (!order?.length) {
    const isSwitch = (field: ErpEntityField) => field.type === 'boolean' && !field.readOnly;
    ordered.sort((a, b) => Number(isSwitch(a)) - Number(isSwitch(b)));
  }

  let visible = ordered.filter((field) => !hidden.has(field.key));
  if (visible.length === 0 && ordered[0]) visible = [ordered[0]];
  let pinnedCount = 0;
  if (pinned) {
    const idx = visible.findIndex((field) => field.key === pinned);
    if (idx >= 0) {
      pinnedCount = 1;
      if (idx > 0) {
        const [pinCol] = visible.splice(idx, 1);
        if (pinCol) visible = [pinCol, ...visible];
      }
    }
  }
  return { orderedColumns: ordered, shownFields: visible, pinnedCount };
}

export interface ColumnMenuProps {
  readonly columns: readonly ErpEntityField[];
  readonly shownColumns: readonly ErpEntityField[];
  readonly pinnedColumn?: string | undefined;
  readonly hasCustomLayout: boolean;
  readonly hasHiddenColumns: boolean;
  readonly onToggle: (key: string) => void;
  readonly onReorder: (orderedKeys: readonly string[]) => void;
  readonly onPin: (key: string | undefined) => void;
  readonly onShowAll: () => void;
  readonly onResetLayout: () => void;
}

/**
 * Supabase-Studio-style column manager: search filter, visibility checkboxes,
 * drag-and-drop & keyboard reordering, freeze/pin first column, and reset
 * (ported from archived linear-erp `ColumnMenu`, G06-G08 / SP-32 / A3-09).
 */
export function ColumnMenu({
  columns,
  shownColumns,
  pinnedColumn,
  hasCustomLayout,
  hasHiddenColumns,
  onToggle,
  onReorder,
  onPin,
  onShowAll,
  onResetLayout,
}: ColumnMenuProps) {
  const [query, setQuery] = useState('');
  const [draggingKey, setDraggingKey] = useState<string | null>(null);
  const needle = query.trim().toLocaleLowerCase();
  const matching = columns.filter((field) => field.label.toLocaleLowerCase().includes(needle));
  const canReorder = !needle && columns.length > 1;

  const move = (sourceKey: string, targetIndex: number) => {
    const keys = columns.map((c) => c.key);
    const from = keys.indexOf(sourceKey);
    if (from < 0 || targetIndex < 0 || targetIndex >= keys.length || from === targetIndex) return;
    const next = [...keys];
    const [moved] = next.splice(from, 1);
    if (!moved) return;
    next.splice(targetIndex, 0, moved);
    onReorder(next);
  };

  const handleDragStart = (event: DragEvent, key: string) => {
    setDraggingKey(key);
    event.dataTransfer.setData('text/plain', key);
    event.dataTransfer.effectAllowed = 'move';
  };

  const handleDrop = (event: DragEvent, targetKey: string) => {
    event.preventDefault();
    const sourceKey = event.dataTransfer.getData('text/plain') || draggingKey;
    setDraggingKey(null);
    if (!sourceKey || sourceKey === targetKey) return;
    const targetIdx = columns.findIndex((c) => c.key === targetKey);
    if (targetIdx >= 0) move(sourceKey, targetIdx);
  };

  return (
    <fieldset data-testid="column-menu" className="flex w-64 max-w-full flex-col gap-1">
      <legend className="heading-meta px-1.5 pb-1 text-foreground-lighter">Columns</legend>
      {columns.length > 4 && (
        <input
          type="search"
          aria-label="Find a column"
          placeholder="Find a column"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          className={cn(
            INPUT_CLS,
            'border-border-control bg-field hover:border-border-control-hover',
          )}
        />
      )}
      <ul className="flex max-h-64 flex-col gap-0.5 overflow-y-auto" role="list">
        {matching.map((field, index) => {
          const shown = shownColumns.some((column) => column.key === field.key);
          const last = shown && shownColumns.length === 1;
          const pinned = pinnedColumn === field.key;
          return (
            <li
              key={field.key}
              draggable={canReorder}
              onDragStart={(e) => canReorder && handleDragStart(e, field.key)}
              onDragOver={(e) => canReorder && e.preventDefault()}
              onDrop={(e) => canReorder && handleDrop(e, field.key)}
              onDragEnd={() => setDraggingKey(null)}
              className={cn(
                'flex items-center gap-1 rounded px-1 py-0.5 hover:bg-surface-200',
                draggingKey === field.key && 'opacity-50',
              )}
            >
              {canReorder && (
                <GripVerticalIcon
                  aria-hidden="true"
                  className="size-3 shrink-0 cursor-grab text-ink3"
                />
              )}
              <label
                className={cn(
                  chromeText.sm,
                  'flex min-w-0 flex-1 cursor-pointer items-center gap-2 py-0.5',
                  last && 'cursor-not-allowed opacity-60',
                )}
              >
                <input
                  type="checkbox"
                  checked={shown}
                  disabled={last}
                  onChange={() => onToggle(field.key)}
                  className="accent-[var(--eh)]"
                />
                <span className="truncate">{field.label}</span>
              </label>
              {canReorder && (
                <span className="inline-flex shrink-0 items-center">
                  <button
                    tabIndex={0}
                    type="button"
                    disabled={index === 0}
                    onClick={() => move(field.key, index - 1)}
                    aria-label={`Move ${field.label} up`}
                    title="Move up"
                    className={cn(
                      focusRing,
                      'rounded p-0.5 text-ink3 hover:bg-panel hover:text-ink disabled:opacity-30',
                    )}
                  >
                    <ArrowUpIcon aria-hidden="true" className="size-3" />
                  </button>
                  <button
                    tabIndex={0}
                    type="button"
                    disabled={index === matching.length - 1}
                    onClick={() => move(field.key, index + 1)}
                    aria-label={`Move ${field.label} down`}
                    title="Move down"
                    className={cn(
                      focusRing,
                      'rounded p-0.5 text-ink3 hover:bg-panel hover:text-ink disabled:opacity-30',
                    )}
                  >
                    <ArrowDownIcon aria-hidden="true" className="size-3" />
                  </button>
                </span>
              )}
              <button
                tabIndex={!shown ? -1 : 0}
                type="button"
                disabled={!shown}
                aria-pressed={pinned}
                aria-label={pinned ? `Unpin ${field.label}` : `Pin ${field.label} left`}
                title={pinned ? 'Unpin column' : 'Pin column left'}
                onClick={() => onPin(pinned ? undefined : field.key)}
                className={cn(
                  focusRing,
                  'shrink-0 rounded p-0.5 transition-colors hover:bg-panel disabled:opacity-30',
                  pinned ? 'text-[var(--eh-ink)]' : 'text-ink3 hover:text-ink',
                )}
              >
                <PinIcon aria-hidden="true" className="size-3" />
              </button>
            </li>
          );
        })}
      </ul>
      {matching.length === 0 && (
        <p role="status" className={cn(chromeText.xs, 'px-1.5 py-1 text-ink3')}>
          No columns match “{query.trim()}”.
        </p>
      )}
      {(hasHiddenColumns || hasCustomLayout) && (
        <div className="flex items-center justify-between gap-2 border-t border-border-muted pt-1">
          {hasHiddenColumns ? (
            <button
              tabIndex={0}
              type="button"
              onClick={onShowAll}
              className={cn(
                chromeText.xs,
                focusRing,
                'rounded px-1.5 py-1 text-start font-medium text-[var(--eh-ink)] hover:bg-surface-200',
              )}
            >
              Show all columns
            </button>
          ) : (
            <span />
          )}
          {hasCustomLayout && (
            <button
              tabIndex={0}
              type="button"
              onClick={onResetLayout}
              className={cn(
                chromeText.xs,
                focusRing,
                'inline-flex items-center gap-1 rounded px-1.5 py-1 text-ink3 hover:bg-surface-200 hover:text-ink',
              )}
            >
              <RotateCcwIcon aria-hidden="true" className="size-3" />
              Reset
            </button>
          )}
        </div>
      )}
    </fieldset>
  );
}
