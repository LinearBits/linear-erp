import { useEffect, useMemo, useRef, useState } from 'react';
import { nounInSentence } from '@erp/kit/entity';
import { useToast } from '@linearbits/sdk/ui';
import { skippedNote } from '@erp/kit/actionRules';
import type { ErpEntityAction, ErpEntityField, ErpEntitySurface, ErpRecord } from '@erp/kit/entity';
import { csvFieldValue, csvFileName, toCsv, toTsv } from '@erp/kit/csv';
import { listEntities } from '@erp-platform/api/client';
import { useErpSession } from '@erp/hooks/useErpSession';
import { loadRefLabels, readLabelsOnly, refLabelPlan } from '@erp/hooks/useRefLabels';
import type { SortValue } from './DataTable';
import type { ExportFormat } from './DownloadResultsButton';
import type { FieldValueContext } from './FieldValue';
import { EXPORT_LIMIT, EXPORT_PAGE, errorText } from './useEntityTableParams';

interface UseEntityTableBulkAndExportArgs {
  surface: ErpEntitySurface;
  mode: 'table' | 'cards' | 'board';
  tableKey: string;
  rows: readonly ErpRecord[];
  shownFields: readonly ErpEntityField[];
  listFields: string[];
  q: string;
  sort: SortValue;
  filter: Record<string, unknown>;
  boardFilter: Record<string, unknown>;
  statusLabel?: string | undefined;
  context: FieldValueContext;
  mayBulk: boolean;
  batchActions: readonly ErpEntityAction[];
  /** The steps a record's status allows, before their `when`. */
  statusActionsFor: (record: ErpRecord) => readonly ErpEntityAction[];
  /** Whether a step's `when` offers it on a record now. */
  actionAvailable: (action: ErpEntityAction, record: ErpRecord) => boolean;
  canDeleteRecord: (record: ErpRecord) => boolean;
  recordTitle: (record: ErpRecord) => string;
  invalidateAfterWrite: () => void;
}

/** Manages row selection, cursor key state, batch actions, and CSV export. */
export function useEntityTableBulkAndExport({
  surface,
  mode,
  tableKey,
  rows,
  shownFields,
  listFields,
  q,
  sort,
  filter,
  boardFilter,
  statusLabel,
  context,
  mayBulk,
  batchActions,
  statusActionsFor,
  actionAvailable,
  canDeleteRecord,
  recordTitle,
  invalidateAfterWrite,
}: UseEntityTableBulkAndExportArgs) {
  const toast = useToast();
  const session = useErpSession();
  const workspaceEpoch = session.status === 'ready' ? session.epoch : 0;

  // Ticks for bulk actions belong to the rows on screen: a new page or filter clears them.
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => new Set());
  const lastTick = useRef<string | null>(null);
  const rowKeys = useMemo(() => rows.map((row, index) => String(row.id ?? index)), [rows]);
  const [cursorKey, setCursorKey] = useState<string | null>(null);
  const cursor = cursorKey === null ? -1 : rowKeys.indexOf(cursorKey);
  const selectionScope = mode === 'table' ? `${workspaceEpoch}:${tableKey}` : null;
  const selectionScopeRef = useRef(selectionScope);
  const [lastSelectionScope, setLastSelectionScope] = useState(selectionScope);
  if (lastSelectionScope !== selectionScope) {
    setLastSelectionScope(selectionScope);
    setSelected(new Set());
    setCursorKey(null);
  }
  useEffect(() => {
    selectionScopeRef.current = selectionScope;
    lastTick.current = null;
  }, [selectionScope]);
  useEffect(() => {
    const visible = new Set(rowKeys);
    if (lastTick.current !== null && !visible.has(lastTick.current)) lastTick.current = null;
    setSelected((current) => {
      if (current.size === 0) return current;
      const kept = [...current].filter((key) => visible.has(key));
      return kept.length === current.size ? current : new Set(kept);
    });
    setCursorKey((current) => (current !== null && !visible.has(current) ? null : current));
  }, [rowKeys]);
  useEffect(() => {
    if (!mayBulk) setSelected((current) => (current.size === 0 ? current : new Set()));
  }, [mayBulk]);

  const selectedRows = useMemo(
    () => rows.filter((_, index) => selected.has(rowKeys[index]!)),
    [rows, rowKeys, selected],
  );
  const toggleRow = (key: string, index: number, range: boolean) => {
    const anchor = lastTick.current === null ? -1 : rowKeys.indexOf(lastTick.current);
    setSelected((current) => {
      const next = new Set(current);
      const on = !current.has(key);
      if (range && anchor >= 0) {
        const [a, b] = [anchor, index].sort((x, y) => x - y) as [number, number];
        for (let i = a; i <= b; i += 1) {
          const k = rowKeys[i];
          if (k) {
            if (on) next.add(k);
            else next.delete(k);
          }
        }
      } else if (on) next.add(key);
      else next.delete(key);
      return next;
    });
    lastTick.current = key;
  };
  const clearSelection = () => {
    lastTick.current = null;
    setSelected(new Set());
  };
  const toggleAll = () => {
    lastTick.current = null;
    setSelected((current) =>
      rowKeys.length > 0 && rowKeys.every((k) => current.has(k)) ? new Set() : new Set(rowKeys),
    );
  };

  const [exporting, setExporting] = useState(false);
  const exportingRef = useRef(false);
  const exportCsv = async (selection?: readonly ErpRecord[], format: ExportFormat = 'csv') => {
    if (exportingRef.current) return;
    exportingRef.current = true;
    setExporting(true);
    try {
      const records: ErpRecord[] = [];
      let hasMore = !selection;
      for (let p = 1; hasMore && records.length < EXPORT_LIMIT; p += 1) {
        const batch = await listEntities(surface.entity, {
          page: p,
          size: EXPORT_PAGE,
          q,
          sort,
          searchFields: surface.searchFields,
          filter: mode === 'board' ? boardFilter : filter,
          fields: listFields,
          countMode: 'pending',
        });
        records.push(...batch.items);
        hasMore = batch.hasMore && batch.items.length > 0;
      }
      const exported = selection ?? records.slice(0, EXPORT_LIMIT);
      const suffix = selection
        ? ' selected'
        : mode === 'table' && statusLabel
          ? ` ${statusLabel}`
          : '';
      const labels = await loadRefLabels(refLabelPlan(shownFields, exported));
      const exportContext = {
        ...context,
        refLabels: readLabelsOnly(new Map([...context.refLabels, ...labels])),
      };
      const baseName = csvFileName(`${surface.title}${suffix}`).replace(/\.csv$/i, '');
      let blob: Blob;
      let downloadName: string;
      if (format === 'json') {
        const payload = exported.map((record) =>
          Object.fromEntries(
            shownFields.map((f) => [f.key, csvFieldValue(f, record, exportContext)]),
          ),
        );
        blob = new Blob([JSON.stringify(payload, null, 2)], {
          type: 'application/json;charset=utf-8',
        });
        downloadName = `${baseName}.json`;
      } else if (format === 'xlsx') {
        const mod = await import('exceljs');
        const Workbook = mod.Workbook ?? mod.default?.Workbook;
        if (!Workbook) throw new Error('Excel workbook engine is unavailable.');
        const workbook = new Workbook();
        const safeSheetName =
          surface.title
            .replace(/[\\/?*[\]:]/g, ' ')
            .trim()
            .slice(0, 31) || 'Export';
        const sheet = workbook.addWorksheet(safeSheetName, {
          views: [{ state: 'frozen', ySplit: 1 }],
        });
        const headers = shownFields.map((f) => f.label);
        const headerRow = sheet.addRow(headers);
        headerRow.font = { bold: true };
        for (const record of exported) {
          const cells = shownFields.map((f) => {
            const raw = csvFieldValue(f, record, exportContext);
            // Neutralize spreadsheet formula triggers on string values.
            return typeof raw === 'string' && /^[=+\-@\t\r]/.test(raw) ? `'${raw}` : raw;
          });
          sheet.addRow(cells);
        }
        const buffer = await workbook.xlsx.writeBuffer();
        blob = new Blob([buffer], {
          type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        });
        downloadName = `${baseName}.xlsx`;
      } else if (format === 'tsv') {
        const tsv = toTsv(
          shownFields.map((f) => f.label),
          exported.map((record) => shownFields.map((f) => csvFieldValue(f, record, exportContext))),
        );
        blob = new Blob(['\uFEFF', tsv], {
          type: 'text/tab-separated-values;charset=utf-8',
        });
        downloadName = `${baseName}.tsv`;
      } else {
        const csv = toCsv(
          shownFields.map((f) => f.label),
          exported.map((record) => shownFields.map((f) => csvFieldValue(f, record, exportContext))),
        );
        blob = new Blob(['\uFEFF', csv], { type: 'text/csv;charset=utf-8' });
        downloadName = `${baseName}.csv`;
      }
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = downloadName;
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast.push(
        hasMore || records.length > EXPORT_LIMIT
          ? `Exported the first ${EXPORT_LIMIT.toLocaleString()} rows (${format.toUpperCase()})`
          : `Exported ${exported.length.toLocaleString()} ${exported.length === 1 ? 'row' : 'rows'} (${format.toUpperCase()})`,
        'success',
      );
    } catch (err) {
      toast.push(errorText(err, 'Could not export.'), 'error');
    } finally {
      exportingRef.current = false;
      setExporting(false);
    }
  };

  const [bulkBusy, setBulkBusy] = useState<string | null>(null);
  const bulkRunningRef = useRef(false);
  const [bulkConfirm, setBulkConfirm] = useState<{
    readonly action: ErpEntityAction | null;
    /** Ticked rows the step's `when` leaves out. */
    readonly skipped?: number;
  } | null>(null);
  useEffect(() => setBulkConfirm(null), [selectionScope]);
  // A step every ticked row's status allows, offered when its `when` holds for one of them.
  const bulkActions =
    selectedRows.length > 0
      ? batchActions.filter(
          (action) =>
            selectedRows.every((record) =>
              statusActionsFor(record).some((a) => a.id === action.id),
            ) && selectedRows.some((record) => actionAvailable(action, record)),
        )
      : [];
  const bulkTargets = (action: ErpEntityAction | null | undefined) =>
    action ? selectedRows.filter((record) => actionAvailable(action, record)) : selectedRows;
  const bulkDeletable = selectedRows.length > 0 && selectedRows.every(canDeleteRecord);
  const runBulk = async (
    label: string,
    work: (record: ErpRecord) => Promise<unknown>,
    action?: ErpEntityAction | null,
  ) => {
    if (bulkRunningRef.current) return;
    bulkRunningRef.current = true;
    try {
      const targets = bulkTargets(action);
      const skipped = skippedNote(selectedRows.length - targets.length, action?.unavailableReason);
      const succeeded = new Set<string>();
      let done = 0;
      const failures: string[] = [];
      for (const [index, record] of targets.entries()) {
        setBulkBusy(`${label}: ${index + 1} of ${targets.length}…`);
        try {
          await work(record);
          succeeded.add(String(record.id));
          done += 1;
        } catch (err) {
          failures.push(`${recordTitle(record)}: ${errorText(err, 'failed')}`);
        }
      }
      invalidateAfterWrite();
      if (selectionScopeRef.current === selectionScope) {
        lastTick.current = null;
        setSelected((current) => new Set([...current].filter((key) => !succeeded.has(key))));
      }
      if (failures.length === 0)
        toast.push(
          `${label}: ${done} ${done === 1 ? nounInSentence(surface.noun) : 'records'}${skipped ? `. ${skipped}` : ''}`,
          'success',
        );
      else
        toast.push(
          `${label}: ${done} done, ${failures.length} not — ${failures[0]}${failures.length > 1 ? ` (+${failures.length - 1} more)` : ''}${skipped ? `. ${skipped}` : ''}`,
          'error',
        );
    } finally {
      bulkRunningRef.current = false;
      setBulkBusy(null);
      setBulkConfirm(null);
    }
  };
  const startBulkAction = (action: ErpEntityAction) => {
    const skipped = selectedRows.length - bulkTargets(action).length;
    // Rows it would leave out are said before it runs, not only after.
    if (action.confirm || action.danger || skipped > 0) setBulkConfirm({ action, skipped });
    else void runBulk(action.label, (record) => action.run(record, {}), action);
  };

  return {
    selected,
    rowKeys,
    cursorKey,
    setCursorKey,
    cursor,
    selectedRows,
    toggleRow,
    clearSelection,
    toggleAll,
    exporting,
    exportCsv,
    bulkBusy,
    bulkConfirm,
    setBulkConfirm,
    bulkActions,
    bulkDeletable,
    runBulk,
    startBulkAction,
  };
}
