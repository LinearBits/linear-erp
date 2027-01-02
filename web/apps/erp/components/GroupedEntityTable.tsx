import { Fragment, useMemo, useState, type ReactNode } from 'react';
import { ChevronDownIcon, ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatFieldValue, type ErpEntityField, type ErpRecord } from '@erp/kit/entity';
import { formatGroupSubtotal, groupRecordsByField } from '@erp/kit/groupRows';
import type { DataTableColumn } from './DataTable';
import type { FieldValueContext } from './FieldValue';

/**
 * Collapsible grouped entity table with per-group record counts and
 * currency/quantity subtotals (ported from archived linear-erp `grouped-table.tsx`).
 */
export function GroupedEntityTable({
  label,
  groupByField,
  columns,
  shownFields,
  rows,
  context,
  cursorKey,
  mayBulk,
  selected,
  footer,
  onToggleRow,
  onOpenDetail,
  onRowContextMenu,
}: {
  readonly label: string;
  readonly groupByField: ErpEntityField;
  readonly columns: readonly DataTableColumn<ErpRecord>[];
  readonly shownFields: readonly ErpEntityField[];
  readonly rows: readonly ErpRecord[];
  readonly context: FieldValueContext;
  readonly cursorKey: string | null;
  readonly mayBulk: boolean;
  readonly selected: ReadonlySet<string>;
  readonly footer?: ReactNode;
  readonly onToggleRow: (key: string, index: number, range: boolean) => void;
  readonly onOpenDetail: (record: ErpRecord) => void;
  readonly onRowContextMenu?: ((record: ErpRecord, x: number, y: number) => void) | undefined;
}) {
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(() => new Set());

  const groups = useMemo(
    () =>
      groupRecordsByField(
        rows,
        groupByField,
        (row) => formatFieldValue(groupByField, row, context),
        shownFields,
        context.fallbackCurrency,
      ),
    [rows, groupByField, context, shownFields],
  );

  const toggleGroup = (key: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const rowIndexById = useMemo(() => {
    const map = new Map<string, number>();
    rows.forEach((row, index) => map.set(String(row.id ?? index), index));
    return map;
  }, [rows]);

  const fieldByKey = useMemo(() => new Map(shownFields.map((f) => [f.key, f])), [shownFields]);

  return (
    <div
      role="region"
      aria-label={`${label} grouped by ${groupByField.label}`}
      className="erp-table overflow-x-auto rounded-[var(--radius)] border border-edge bg-panel"
    >
      <table className="w-full border-collapse text-start">
        <thead>
          <tr className="border-b border-edge bg-panel2/70">
            {mayBulk && <th scope="col" className="w-9 px-2 py-2" aria-label="Select" />}
            {columns.map((col) => (
              <th
                key={col.key}
                scope="col"
                className={cn(
                  chromeText.xs,
                  'px-[var(--erp-cell-x,0.75rem)] py-2 font-semibold tracking-wide text-ink3 uppercase',
                  col.align === 'right' ? 'text-end' : 'text-start',
                  col.className,
                )}
              >
                {col.headerHidden ? <span className="sr-only">{col.header}</span> : col.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {groups.map((group) => {
            const isCollapsed = collapsed.has(group.key);
            const Chevron = isCollapsed ? ChevronRightIcon : ChevronDownIcon;
            return (
              <Fragment key={group.key}>
                <tr className="border-y border-edge/80 bg-panel2/55">
                  <th
                    scope="row"
                    colSpan={mayBulk ? 2 : 1}
                    className="px-[var(--erp-cell-x,0.75rem)] py-1.5 text-start"
                  >
                    <button
                      tabIndex={0}
                      type="button"
                      aria-expanded={!isCollapsed}
                      onClick={() => toggleGroup(group.key)}
                      className={cn(
                        chromeText.xs,
                        focusRing,
                        'inline-flex items-center gap-1.5 rounded font-semibold text-ink hover:text-[var(--eh-ink)]',
                      )}
                    >
                      <Chevron aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
                      <span>{group.label}</span>
                      <span className="rounded-full bg-[var(--eh-soft-2)] px-1.5 py-0.25 text-[12px] font-semibold text-[var(--eh-ink)] tabular-nums">
                        {group.rows.length}
                      </span>
                    </button>
                  </th>
                  {columns.slice(1).map((col) => {
                    const field = fieldByKey.get(col.key);
                    const sub = field
                      ? formatGroupSubtotal(group.totals, field, context.fallbackCurrency)
                      : null;
                    return (
                      <td
                        key={col.key}
                        className={cn(
                          chromeText.xs,
                          'px-[var(--erp-cell-x,0.75rem)] py-1.5 font-semibold text-ink2 whitespace-nowrap',
                          col.align === 'right' && 'text-end tabular-nums',
                        )}
                      >
                        {sub}
                      </td>
                    );
                  })}
                </tr>
                {!isCollapsed &&
                  group.rows.map((record, localIdx) => {
                    const key = String(record.id ?? `${group.key}-${localIdx}`);
                    const globalIdx = rowIndexById.get(key) ?? localIdx;
                    const isTicked = selected.has(key);
                    const isActive = cursorKey === key;
                    return (
                      <tr
                        key={key}
                        data-row-key={key}
                        data-active={isActive ? 'true' : undefined}
                        onClick={() => onOpenDetail(record)}
                        onContextMenu={
                          onRowContextMenu
                            ? (event) => {
                                event.preventDefault();
                                onRowContextMenu(record, event.clientX, event.clientY);
                              }
                            : undefined
                        }
                        className={cn(
                          'cursor-pointer border-b border-edge/50 transition-colors hover:bg-[var(--eh-soft)]',
                          isTicked && 'erp-row--ticked',
                        )}
                      >
                        {mayBulk && (
                          <td
                            className="w-9 px-2 py-[var(--erp-cell-y,0.45rem)]"
                            onClick={(e) => e.stopPropagation()}
                          >
                            <input
                              type="checkbox"
                              aria-label={`Select row ${globalIdx + 1}`}
                              checked={isTicked}
                              onChange={(e) =>
                                onToggleRow(
                                  key,
                                  globalIdx,
                                  (e.nativeEvent as MouseEvent).shiftKey === true,
                                )
                              }
                              className="erp-check accent-[var(--eh)]"
                            />
                          </td>
                        )}
                        {columns.map((col) => (
                          <td
                            key={col.key}
                            className={cn(
                              chromeText.sm,
                              'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.45rem)] text-ink',
                              col.align === 'right' && 'text-end tabular-nums',
                              col.className,
                            )}
                          >
                            {col.render(record)}
                          </td>
                        ))}
                      </tr>
                    );
                  })}
              </Fragment>
            );
          })}
        </tbody>
        {footer && <tfoot>{footer}</tfoot>}
      </table>
    </div>
  );
}
