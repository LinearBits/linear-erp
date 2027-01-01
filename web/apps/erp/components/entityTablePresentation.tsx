import { useCallback, useMemo } from 'react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import {
  recordStatus,
  type ErpEntityAction,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { boardMovesByEdit, columnTotals } from '@erp/kit/entityViews';
import { formatMoneyTotal } from '@erp/kit/format';
import { isSortable } from '@erp/kit/sortFields';
import { updateEntity } from '@erp-platform/api/client';
import { undoableEdit } from '@erp/hooks/undoableEdit';
import { useErpUndoActions } from '@erp/hooks/useErpUndo';
import { ArchivedBadge } from './ArchivedRibbon';
import type { DataTableColumn } from './DataTable';
import type { ErpBoardColumn } from './ErpBoard';
import { FieldValue, type FieldValueContext } from './FieldValue';
import { PendingApprovalLink } from './PendingApprovalLink';
import { BooleanCellToggle, SpreadsheetCell } from './SpreadsheetCell';
import { errorText, NUMERIC, OTHER_BOARD_STATUS } from './useEntityTableParams';

const ARCHIVED = { kind: 'archived', label: 'Archived', tone: 'warn' } as const;

interface UseEntityTablePresentationArgs {
  surface: ErpEntitySurface;
  mode: 'table' | 'cards' | 'board';
  statusKey: string;
  statusOptions: readonly NonNullable<ErpEntityField['options']>[number][];
  groupField: ErpEntityField | null;
  shownFields: readonly ErpEntityField[];
  rows: readonly ErpRecord[];
  boardRows: readonly ErpRecord[];
  hasBoardData: boolean;
  boardTotal: number;
  hasResourceData: boolean;
  /** The rows are the previous page's, still on screen while the next one loads. */
  rowsHeld: boolean;
  page: number;
  effectivePageSize: number;
  total: number;
  statusCounts: readonly { readonly value: string; readonly count: number }[] | undefined;
  actions: readonly ErpEntityAction[];
  mayEdit: boolean;
  mayBulk: boolean;
  busyAction: string | null;
  fallbackCurrency: string | undefined;
  context: FieldValueContext;
  actionsFor: (record: ErpRecord) => readonly ErpEntityAction[];
  startAction: (record: ErpRecord, action: ErpEntityAction) => void;
  invalidateAfterWrite: () => void;
}

/** Builds table columns, row action buttons, Kanban board columns, page totals footer, and count summary. */
export function useEntityTablePresentation({
  surface,
  mode,
  statusKey,
  statusOptions,
  groupField,
  shownFields,
  rows,
  boardRows,
  hasBoardData,
  boardTotal,
  hasResourceData,
  rowsHeld,
  page,
  effectivePageSize,
  total,
  statusCounts,
  actions,
  mayEdit,
  mayBulk,
  busyAction,
  fallbackCurrency,
  context,
  actionsFor,
  startAction,
  invalidateAfterWrite,
}: UseEntityTablePresentationArgs) {
  const toast = useToast();
  const { pushUndo, versions } = useErpUndoActions();

  // A record waiting for its approval request links to it in place of the decisions it holds back.
  const actionButtons = useCallback(
    (record: ErpRecord, size: 'xs' | 'sm', off = false) => (
      <>
        {actionsFor(record).map((action) => (
          <Btn
            key={action.id}
            size={size}
            variant={action.danger ? 'danger' : 'ghost'}
            disabled={off || busyAction !== null}
            onClick={(event) => {
              event.stopPropagation();
              startAction(record, action);
            }}
          >
            {busyAction === `${String(record.id)}:${action.id}` ? 'Working…' : action.label}
          </Btn>
        ))}
        <PendingApprovalLink record={record} size={size} />
      </>
    ),
    [actionsFor, busyAction, startAction],
  );

  const columns = useMemo<DataTableColumn<ErpRecord>[]>(() => {
    const editableBooleans = shownFields.filter((f) => f.type === 'boolean' && !f.readOnly);
    const floatBooleanCluster = editableBooleans.length >= 2;
    const singleFloatingBoolKey =
      !floatBooleanCluster && editableBooleans.length === 1 && actions.length === 0
        ? editableBooleans[0]!.key
        : null;
    const regularFields = floatBooleanCluster
      ? shownFields.filter((f) => !(f.type === 'boolean' && !f.readOnly))
      : singleFloatingBoolKey
        ? [
            ...shownFields.filter((f) => f.key !== singleFloatingBoolKey),
            ...shownFields.filter((f) => f.key === singleFloatingBoolKey),
          ]
        : shownFields;

    return [
      ...regularFields.map((field, index) => ({
        key: field.key,
        header: field.label,
        align: NUMERIC.has(field.type) ? ('right' as const) : ('left' as const),
        sortable: isSortable(surface.entity, field.key),
        sticky: field.key === singleFloatingBoolKey ? ('right' as const) : undefined,
        render: (record: ErpRecord) => {
          const value =
            index === 0 && record.archived === true ? (
              <span className="inline-flex max-w-full items-center gap-1.5">
                <FieldValue field={field} record={record} context={context} />
                <ArchivedBadge state={ARCHIVED} />
              </span>
            ) : (
              <FieldValue field={field} record={record} context={context} />
            );
          return (
            <SpreadsheetCell
              surface={surface}
              field={field}
              record={record}
              mayEdit={mayEdit}
              rowsHeld={rowsHeld}
              onSaved={invalidateAfterWrite}
            >
              {value}
            </SpreadsheetCell>
          );
        },
      })),
      ...(floatBooleanCluster && actions.length === 0
        ? [
            {
              key: '__flags',
              header: 'Flags',
              sticky: 'right' as const,
              render: (record: ErpRecord) => (
                <span className="inline-flex flex-nowrap items-center gap-3">
                  {editableBooleans.map((flag) => (
                    <BooleanCellToggle
                      key={flag.key}
                      surface={surface}
                      field={flag}
                      record={record}
                      mayEdit={mayEdit}
                      rowsHeld={rowsHeld}
                      onSaved={invalidateAfterWrite}
                      showLabel
                    />
                  ))}
                </span>
              ),
            },
          ]
        : []),
      ...(actions.length
        ? [
            {
              key: '__actions',
              header: floatBooleanCluster ? 'Flags & actions' : 'Actions',
              headerHidden: !floatBooleanCluster,
              sticky: 'right' as const,
              render: (record: ErpRecord) => (
                <span className="inline-flex flex-nowrap items-center justify-end gap-2">
                  {floatBooleanCluster &&
                    editableBooleans.map((flag) => (
                      <BooleanCellToggle
                        key={flag.key}
                        surface={surface}
                        field={flag}
                        record={record}
                        mayEdit={mayEdit}
                        rowsHeld={rowsHeld}
                        onSaved={invalidateAfterWrite}
                        showLabel
                      />
                    ))}
                  {actionButtons(record, 'xs', rowsHeld)}
                </span>
              ),
            },
          ]
        : []),
    ];
  }, [
    actionButtons,
    actions.length,
    context,
    invalidateAfterWrite,
    mayEdit,
    rowsHeld,
    shownFields,
    surface,
  ]);

  // Board: drag (or "Move to") saves the status when the form owns it.
  const statusOptionOf = (value: string) => statusOptions.find((o) => o.value === value);
  const boardColumnOf = (record: ErpRecord) => {
    const value = recordStatus(surface, record);
    return statusOptionOf(value) ? value : OTHER_BOARD_STATUS;
  };
  const boardColumns: ErpBoardColumn[] = [];
  if (mode === 'board' && groupField) {
    const loadedByColumn = new Map<string, number>();
    for (const record of boardRows) {
      const column = boardColumnOf(record);
      loadedByColumn.set(column, (loadedByColumn.get(column) ?? 0) + 1);
    }
    for (const option of groupField.options ?? []) {
      const loaded = loadedByColumn.get(option.value) ?? 0;
      if (!loaded && option.selectable === false) continue;
      const counted = statusCounts?.find((count) => count.value === option.value)?.count;
      boardColumns.push({
        id: option.value,
        title: option.label,
        tone: option.tone ?? 'neutral',
        ...(counted !== undefined && counted > loaded
          ? { meta: `${loaded} of ${counted.toLocaleString()} shown` }
          : {}),
      });
    }
    if (loadedByColumn.has(OTHER_BOARD_STATUS)) {
      boardColumns.push({ id: OTHER_BOARD_STATUS, title: 'Other status' });
    }
  }
  const boardMoves = boardMovesByEdit(surface) && mayEdit && groupField !== null && !rowsHeld;
  const moveCard = async (record: ErpRecord, to: string) => {
    if (typeof record.id !== 'string') return;
    const recordId = record.id;
    const previousStatus = record[statusKey];
    try {
      const editedAt = record['updated_at'];
      const saved = await updateEntity(
        surface.entity,
        recordId,
        { [statusKey]: to },
        typeof editedAt === 'string' ? editedAt : undefined,
      );
      invalidateAfterWrite();
      const targetLabel = statusOptionOf(to)?.label ?? to;
      toast.push(`Moved to ${targetLabel}`, 'success');
      if (typeof previousStatus === 'string' && previousStatus !== to) {
        pushUndo({
          label: `Moved to ${targetLabel}`,
          ...undoableEdit({
            versions,
            entity: surface.entity,
            id: recordId,
            edited: record,
            saved,
            before: { [statusKey]: previousStatus },
            after: { [statusKey]: to },
            onWritten: invalidateAfterWrite,
          }),
        });
      }
    } catch (err) {
      toast.push(errorText(err, 'Could not move it.'), 'error');
    }
  };

  // Page totals: money per currency and quantities, for the rows on screen.
  const totals = useMemo(
    () => columnTotals(shownFields, rows, fallbackCurrency),
    [shownFields, rows, fallbackCurrency],
  );
  const totalText = (key: string) => {
    const column = totals.find((t) => t.key === key);
    if (!column) return null;
    const field = shownFields.find((f) => f.key === key);
    return column.sums
      .map((sum) =>
        field?.type === 'money'
          ? formatMoneyTotal(sum.value, sum.currency || fallbackCurrency)
          : sum.value.toLocaleString(undefined, { maximumFractionDigits: 8 }),
      )
      .join(' · ');
  };
  const footer =
    totals.length > 0 && rows.length > 1 ? (
      <tr className="sticky bottom-0 z-[2] border-t border-edge2 bg-panel">
        <th
          scope="row"
          className={cn(
            chromeText.xs,
            'px-[var(--erp-cell-x,0.75rem)] py-1.5 text-left text-[12px] font-semibold tracking-wide text-ink3 uppercase',
          )}
          colSpan={mayBulk ? 2 : 1}
        >
          {totalText(columns[0]?.key ?? '') ? (
            <>
              <span className="sr-only">Page total</span>
              {totalText(columns[0]?.key ?? '')}
            </>
          ) : (
            'Page total'
          )}
        </th>
        {columns.slice(1).map((column) => (
          <td
            key={column.key}
            className={cn(
              'whitespace-nowrap',
              column.align === 'right' && 'text-right tabular-nums',
            )}
          >
            {totalText(column.key)}
          </td>
        ))}
      </tr>
    ) : undefined;

  const from = rows.length === 0 ? 0 : page * effectivePageSize + 1;
  const to = Math.min(total, page * effectivePageSize + rows.length);
  const summaryText =
    mode === 'board'
      ? hasBoardData
        ? boardTotal > boardRows.length
          ? `${boardRows.length.toLocaleString()} of ${boardTotal.toLocaleString()}`
          : `${boardTotal.toLocaleString()} ${boardTotal === 1 ? 'record' : 'records'}`
        : ''
      : hasResourceData
        ? rows.length === 0
          ? 'No records'
          : `${from}–${to} of ${total.toLocaleString()}`
        : '';

  return {
    actionButtons,
    columns,
    boardColumnOf,
    boardColumns,
    boardMoves,
    moveCard,
    footer,
    summaryText,
  };
}
