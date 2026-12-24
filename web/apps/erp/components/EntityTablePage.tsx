import { useCallback, useEffect, useEffectEvent, useId, useMemo, useRef, useState } from 'react';
import { useLocation, useNavigationType } from 'react-router-dom';
import type { LucideIcon } from 'lucide-react';
import { useModuleScreen } from '@linearbits/sdk/ui';
import {
  isRecordLocked,
  recordStatus,
  tableFields,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { boardField, cardFields } from '@erp/kit/entityViews';
import { getEntity, getEntityLifecycle, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useNeverUsed } from './useNeverUsed';
import { useReviewResource } from './useReviewResource';
import { useActionAvailable } from '@erp/hooks/useErpActionContext';
import { useErpPrefs } from '@erp/hooks/useErpPrefs';
import { applyColumnLayout } from './ColumnMenu';
import { usePendingApprovalRows } from '@erp/hooks/usePendingApprovals';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useRoleSurface } from '@erp/hooks/useRoleView';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { archiveRecordAction } from './entityActions';
import { buildSheetPagination } from './EditPaginationBar';
import { useSurfaceCounts } from './entityCounts';
import { EntityTableBoardAndGrid } from './EntityTableBoardAndGrid';
import { EntityTableSheets } from './EntityTableSheets';
import { EntityTableToolbar } from './EntityTableToolbar';
import { useEntityTablePresentation } from './entityTablePresentation';
import { ErpPage } from './ErpPage';
import type { FieldValueContext } from './FieldValue';
import { usePageKeys } from './pageKeys';
import { RefreshButton } from './RefreshButton';
import { useEntityTableBulkAndExport } from './useEntityTableBulkAndExport';
import {
  ALL,
  BOARD_SIZE,
  resolveRecordTitle,
  tableReadFields,
  useEntityTableParams,
} from './useEntityTableParams';
import { useEntityTableSheetActions } from './useEntityTableSheetActions';

/** Shared list, review, board, record sheets and permission-checked actions. */
export function EntityTablePage({
  surface: declared,
  moduleTitle,
  icon,
}: {
  readonly surface: ErpEntitySurface;
  readonly moduleTitle: string;
  readonly icon: LucideIcon;
}) {
  const surface = useRoleSurface(declared);
  const can = useErpCan();
  const formId = useId();
  const searchRef = useRef<HTMLInputElement>(null);
  const filterTrigger = useCallback(
    () =>
      searchRef.current
        ?.closest('.erp-page')
        ?.querySelector<HTMLElement>('button[title="Filter the list"]') ?? searchRef.current,
    [],
  );
  const statusKey = surface.statusField ?? 'status';
  const statusOptions = useMemo(
    () => surface.fields.find((f) => f.key === statusKey)?.options ?? [],
    [surface, statusKey],
  );
  const tabValues = useMemo(
    () =>
      surface.statusTabs?.length && !(surface.baseFilter && statusKey in surface.baseFilter)
        ? [
            ...surface.statusTabs.filter((value) => statusOptions.some((o) => o.value === value)),
            ALL,
          ]
        : [],
    [surface.statusTabs, statusOptions, surface.baseFilter, statusKey],
  );
  const view = useEntityTableParams(surface, tabValues);
  const { status, sort, page, pageSize, q, filters, listFilters, mode } = view;
  const locationKey = useLocation().key;
  const isHistoryNavigation = useNavigationType() === 'POP';
  const counts = useSurfaceCounts(surface, {
    q,
    enabled: tabValues.length > 0 || mode === 'board',
    filters: listFilters,
  });
  const tabs = useMemo(
    () =>
      tabValues.map((value) => {
        if (value === ALL) return { value: ALL, label: 'All', count: counts.data?.total };
        const option = statusOptions.find((o) => o.value === value);
        return {
          value,
          label: option?.label ?? value,
          tone: option?.tone ?? ('neutral' as const),
          count: counts.data?.statuses.find((s) => s.value === value)?.count,
        };
      }),
    [tabValues, statusOptions, counts.data],
  );
  const prefs = useErpPrefs();
  const screen = useModuleScreen();
  const surfaceKey = `${screen?.moduleId ?? moduleTitle}/${surface.id}`;
  const hidden = useMemo(
    () => new Set(prefs.hiddenColumns[surfaceKey] ?? []),
    [prefs.hiddenColumns, surfaceKey],
  );
  const baseColumns = useMemo(() => tableFields(surface), [surface]);
  const { orderedColumns, shownFields, pinnedCount } = useMemo(
    () =>
      applyColumnLayout(
        baseColumns,
        hidden,
        prefs.columnOrder[surfaceKey],
        prefs.pinnedColumns[surfaceKey],
      ),
    [baseColumns, hidden, prefs.columnOrder, prefs.pinnedColumns, surfaceKey],
  );
  const [query, setQuery] = useState(q);
  const [composing, setComposing] = useState(false);
  const [searchSource, setSearchSource] = useState({ q, locationKey });
  if (searchSource.q !== q || (isHistoryNavigation && searchSource.locationKey !== locationKey)) {
    setSearchSource({ q, locationKey });
    if (query.trim() !== q) setQuery(q);
  }

  const applyDebouncedQuery = useEffectEvent((value: string) => view.setQuery(value));
  useEffect(() => {
    if (composing || query.trim() === q) return;
    const timer = window.setTimeout(() => applyDebouncedQuery(query), 250);
    return () => window.clearTimeout(timer);
  }, [composing, query, q, searchSource]);

  const commitQuery = (value: string) => {
    setQuery(value);
    if (value.trim() !== q) view.setQuery(value);
  };

  const prefix = `entity:${surface.entity}:`;
  const invalidateAfterWrite = () => {
    invalidateErpResources(prefix);
    for (const extra of surface.invalidates ?? []) invalidateErpResources(extra);
  };

  const filter = useMemo(
    () => ({ ...listFilters, ...(status ? { [statusKey]: status } : {}), ...surface.baseFilter }),
    [surface.baseFilter, listFilters, status, statusKey],
  );
  const listFields = useMemo(() => tableReadFields(surface, statusKey), [surface, statusKey]);

  const tableKey = `${prefix}${surface.id}:${JSON.stringify(filter)}:${page}:${pageSize}:${sort ?? ''}:${q}`;
  const resource = useReviewResource(
    mode !== 'board' ? tableKey : null,
    (signal) =>
      listEntities(surface.entity, {
        page: page + 1,
        size: pageSize,
        q,
        sort,
        searchFields: surface.searchFields,
        filter,
        fields: listFields,
        signal,
      }),
    // The review layout acts on its first row at once, so it waits for the new page.
    { keepPrevious: view.layout === 'review' ? undefined : `${surface.entity}:${surface.id}` },
  );
  const listedRows = useMemo(() => resource.data?.items ?? [], [resource.data]);
  const total = resource.data?.total ?? 0;
  const effectivePageSize = resource.data?.size || pageSize;
  const pageCount = Math.max(1, Math.ceil(total / effectivePageSize));

  // A delete or status change can empty the last page: step back to the new last one.
  const clampPage = useEffectEvent((value: number) => view.setPage(value));
  useEffect(() => {
    if (resource.data && !resource.loading && page >= pageCount) clampPage(pageCount - 1);
  }, [resource.data, resource.loading, page, pageCount]);

  // The board shows every status at once: one larger read, filters and search still apply.
  const groupField = useMemo(() => boardField(surface), [surface]);
  const boardFilter = useMemo(
    () => ({ ...listFilters, ...surface.baseFilter }),
    [surface.baseFilter, listFilters],
  );
  const boardCardFields = useMemo(() => cardFields(surface), [surface]);
  const board = useReviewResource(
    mode === 'board' && groupField
      ? `${prefix}${surface.id}:board:${JSON.stringify(boardFilter)}:${sort ?? ''}:${q}`
      : null,
    (signal) =>
      listEntities(surface.entity, {
        page: 1,
        size: BOARD_SIZE,
        q,
        sort,
        searchFields: surface.searchFields,
        filter: boardFilter,
        fields: [
          ...new Set([
            ...listFields,
            statusKey,
            'updated_at',
            ...boardCardFields.map((f) => f.key),
          ]),
        ],
        signal,
      }),
    { keepPrevious: `${surface.entity}:${surface.id}:board` },
  );
  const listedBoardRows = useMemo(() => board.data?.items ?? [], [board.data]);
  const listResource = mode === 'board' ? board : resource;
  // Rows of the page or filter just left, on screen until the new ones arrive: to read, not to act on.
  const rowsHeld = listResource.previous === true;

  const mayCreateInForm = surface.allowCreate === true && can(`${surface.resource}:create`);
  const mayCreate =
    (surface.allowCreate === true || surface.createPage !== undefined) &&
    can(`${surface.resource}:create`);
  const mayEdit = surface.allowEdit === true && can(`${surface.resource}:update`);
  const hasDeletePermission = can(`${surface.resource}:delete`);
  const hasArchivePermission = can(`${surface.resource}:update`);
  const lifecycle = useReviewResource(
    surface.allowDelete && (hasDeletePermission || hasArchivePermission)
      ? `entity-lifecycle:${surface.entity}`
      : null,
    (signal) => getEntityLifecycle(surface.entity, signal),
  );
  const mayDelete = hasDeletePermission && lifecycle.data?.can_delete === true;
  const configuredActions = surface.actions ?? [];
  const defaultArchive =
    hasArchivePermission &&
    lifecycle.data?.can_delete === false &&
    lifecycle.data.archivable &&
    !configuredActions.some((action) => action.id === 'archive')
      ? archiveRecordAction(surface.entity, surface.noun)
      : null;
  const actions = (
    defaultArchive ? [...configuredActions, defaultArchive] : configuredActions
  ).filter((action) => can(action.permission ?? `${surface.resource}:edit`));
  const batchActions = actions.filter(
    (action) => !action.input && action.reason?.required !== true,
  );
  const mayBulk = defaultArchive !== null || configuredActions.length > 0 || mayDelete;
  const canEditRecord = (record: ErpRecord) => mayEdit && !isRecordLocked(surface, record);
  const canRemoveRecord = (record: ErpRecord) =>
    !isRecordLocked(surface, record) &&
    (!surface.deletableIn || surface.deletableIn.includes(recordStatus(surface, record)));
  const canDeleteRecord = (record: ErpRecord) => mayDelete && canRemoveRecord(record);

  const sheets = useEntityTableSheetActions({
    surface,
    prefix,
    screenModuleId: screen?.moduleId,
    linkedRecord: view.record,
    wantsNew: view.wantsNew,
    mayCreate,
    setRecordParam: view.setRecord,
    clearNewParam: view.clearNew,
    invalidateAfterWrite,
  });

  const openId = sheets.sheet.kind !== 'closed' ? sheets.sheet.record?.id : undefined;
  const fullRecord = useReviewResource(openId ? `${prefix}record:${openId}` : null, (signal) =>
    getEntity(surface.entity, openId ?? '', signal),
  );
  const loadedRecord =
    sheets.sheet.kind !== 'closed' && sheets.sheet.record
      ? (fullRecord.data ?? sheets.sheet.record)
      : null;
  // Rows marked with the approval request each waits for, when an action waits for one.
  const approvals = usePendingApprovalRows(surface, listedRows, listedBoardRows, loadedRecord);
  const { rows, boardRows, openRecord } = approvals;
  const recordLoading = fullRecord.loading && !fullRecord.data;
  const recordUnavailable = !fullRecord.data && fullRecord.error !== null;
  const labelRows = useMemo(() => {
    const shown = mode === 'board' ? boardRows : rows;
    return openRecord ? [...shown, openRecord] : shown;
  }, [mode, boardRows, rows, openRecord]);
  const refLabels = useRefLabels(surface.fields, labelRows);
  const fallbackCurrency = useErpCurrency();
  const context = useMemo<FieldValueContext>(
    () => ({ refLabels, fallbackCurrency }),
    [refLabels, fallbackCurrency],
  );

  const statusLabel = statusOptions.find((o) => o.value === status)?.label;
  const actionAvailable = useActionAvailable();
  const statusActionsFor = (record: ErpRecord) => {
    const current = recordStatus(surface, record);
    return actions.filter(
      (a) =>
        (!a.from || a.from.includes(current)) &&
        (a !== defaultArchive || (record.archived !== true && canRemoveRecord(record))),
    );
  };
  const actionsFor = (record: ErpRecord) =>
    statusActionsFor(record).filter((action) => actionAvailable(action, record));
  const recordTitle = (record: ErpRecord) => resolveRecordTitle(surface, record, context);

  const bulk = useEntityTableBulkAndExport({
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
  });

  // `/` search, and in the table `j`/`k` move a cursor, `Enter` opens, `x` ticks (`n` is NewButton's).
  const tableRows = mode === 'table' && rows.length > 0 && !rowsHeld;
  const reviewing = view.layout === 'review';
  const cursorIndex = reviewing ? Math.max(0, bulk.cursor) : bulk.cursor;
  const cursorRow = mode === 'table' && !rowsHeld ? rows[cursorIndex] : undefined;
  const moveCursor = (step: 1 | -1) =>
    bulk.setCursorKey((current) => {
      const index = current === null ? (reviewing ? 0 : -1) : bulk.rowKeys.indexOf(current);
      return (
        bulk.rowKeys[index < 0 ? 0 : Math.min(rows.length - 1, Math.max(0, index + step))] ?? null
      );
    });
  const tickCursor = (range: boolean) =>
    mayBulk && cursorRow && bulk.rowKeys[cursorIndex] !== undefined
      ? bulk.toggleRow(bulk.rowKeys[cursorIndex], cursorIndex, range)
      : false;
  usePageKeys(
    {
      '/': () => searchRef.current?.focus(),
      j: () => (tableRows ? moveCursor(1) : false),
      k: () => (tableRows ? moveCursor(-1) : false),
      Enter: () => (cursorRow ? sheets.openDetail(cursorRow) : false),
      x: () => tickCursor(false),
      X: () => tickCursor(true),
    },
    sheets.sheet.kind === 'closed',
  );

  const presentation = useEntityTablePresentation({
    surface,
    mode,
    statusKey,
    statusOptions,
    groupField,
    shownFields,
    rows,
    boardRows,
    hasBoardData: Boolean(board.data) && !rowsHeld,
    boardTotal: board.data?.total ?? 0,
    hasResourceData: Boolean(resource.data) && !rowsHeld,
    rowsHeld,
    page,
    effectivePageSize,
    total,
    statusCounts: counts.data?.statuses,
    actions,
    mayEdit,
    mayBulk,
    busyAction: sheets.busyAction,
    fallbackCurrency,
    context,
    actionsFor,
    startAction: sheets.startAction,
    invalidateAfterWrite,
  });

  const everListed = mode !== 'board' && status ? counts.data?.total : listResource.data?.total;
  const empty =
    everListed === 0 &&
    listResource.data?.total === 0 &&
    !rowsHeld &&
    !listResource.error &&
    !q &&
    Object.keys(filters).length === 0;
  const { neverUsed: firstVisit, allArchived, checking } = useNeverUsed(surface, prefix, empty);
  const activeGroupByField = view.groupByFields.find((f) => f.key === view.groupBy) ?? null;
  const sheetPagination = buildSheetPagination(
    mode === 'board' ? boardRows : rows,
    openRecord,
    sheets.stepToRecord,
  );

  return (
    <ErpPage
      icon={icon}
      eyebrow={moduleTitle}
      title={surface.title}
      description={surface.description}
      actions={
        <RefreshButton
          loading={listResource.loading}
          onClick={() => {
            listResource.reload();
            if (reviewing && cursorRow?.id)
              invalidateErpResources(`${prefix}record:${cursorRow.id}`);
            counts.reload();
            approvals.reload();
          }}
        />
      }
    >
      <EntityTableToolbar
        surface={surface}
        surfaceKey={surfaceKey}
        tabs={tabs}
        status={status}
        mode={view.layout}
        hasBoard={Boolean(groupField)}
        groupBy={view.groupBy}
        groupByFields={view.groupByFields}
        query={query}
        q={q}
        filters={filters}
        filterFields={view.filterFields}
        boardFilter={boardFilter}
        filter={filter}
        searchRef={searchRef}
        filterTrigger={filterTrigger}
        searchFor={view.searchFor}
        summaryText={presentation.summaryText}
        allColumns={orderedColumns}
        shownFields={shownFields}
        hidden={hidden}
        exporting={bulk.exporting}
        emptyExport={mode === 'board' ? boardRows.length === 0 : total === 0}
        onStatusChange={view.setStatus}
        onQueryChange={setQuery}
        onCompositionStart={() => setComposing(true)}
        onCompositionEnd={(value) => {
          setQuery(value);
          setComposing(false);
        }}
        onCommitQuery={commitQuery}
        onFilterChange={view.setFilter}
        onClearFilters={view.clearFilters}
        onGroupByChange={view.setGroupBy}
        onModeChange={view.setMode}
        onApplySavedSearch={view.applySearch}
        onOpenAutomations={() => sheets.setAutomationsTarget({})}
        onExportCsv={bulk.exportCsv}
        onCreate={mayCreate && !firstVisit ? sheets.openCreate : undefined}
        createShortcut={sheets.sheet.kind === 'closed'}
      />

      <EntityTableBoardAndGrid
        surface={surface}
        icon={icon}
        mode={mode}
        explicitView={view.explicitView}
        review={
          reviewing
            ? { onSelect: bulk.setCursorKey, actions: presentation.actionButtons }
            : undefined
        }
        groupField={groupField}
        groupByField={activeGroupByField}
        shownFields={shownFields}
        pinnedCount={pinnedCount}
        isStatusFiltered={status !== view.defaultStatus}
        firstVisit={firstVisit}
        allArchived={allArchived}
        boardLoading={board.loading}
        rowsHeld={rowsHeld}
        boardHasData={Boolean(board.data)}
        boardError={board.error}
        boardErrorStatus={board.errorStatus}
        boardColumns={presentation.boardColumns}
        boardRows={boardRows}
        boardMoves={presentation.boardMoves}
        boardCardFields={boardCardFields}
        statusOptions={statusOptions}
        resourceLoading={resource.loading || checking}
        resourceError={resource.error}
        resourceErrorStatus={resource.errorStatus}
        columns={presentation.columns}
        rows={rows}
        sort={sort}
        footer={presentation.footer}
        cursorKey={bulk.cursorKey}
        mayBulk={mayBulk}
        selected={bulk.selected}
        selectedRows={bulk.selectedRows}
        bulkActions={bulk.bulkActions}
        bulkDeletable={bulk.bulkDeletable}
        bulkBusy={bulk.bulkBusy}
        exporting={bulk.exporting}
        q={q}
        filters={filters}
        statusLabel={statusLabel}
        mayCreate={mayCreate}
        page={page}
        pageSize={pageSize}
        pageCount={pageCount}
        total={total}
        context={context}
        canEditRecord={canEditRecord}
        canDuplicateRecord={mayCreateInForm}
        canDeleteRecord={canDeleteRecord}
        actionsFor={actionsFor}
        onReloadResource={resource.reload}
        onReloadBoard={board.reload}
        onOpenDetail={sheets.openDetail}
        onEditRecord={sheets.openEdit}
        onDuplicateRecord={sheets.openDuplicate}
        onOpenAutomations={(r) =>
          sheets.setAutomationsTarget({
            recordId: typeof r.id === 'string' ? r.id : undefined,
            recordLabel: recordTitle(r),
            record: r,
          })
        }
        onRunRowAction={sheets.startAction}
        onDeleteRecord={sheets.setPendingDelete}
        onOpenCreate={sheets.openCreate}
        onSort={view.setSort}
        onToggleRow={bulk.toggleRow}
        onToggleAll={bulk.toggleAll}
        onBoardMove={presentation.moveCard}
        onBoardColumnOf={presentation.boardColumnOf}
        onRecordTitle={recordTitle}
        onClearSearch={view.clearSearchAndFilters}
        onShowAll={status ? () => view.setStatus(ALL) : undefined}
        onStartBulkAction={bulk.startBulkAction}
        onBulkDelete={() => bulk.setBulkConfirm({ action: null })}
        onExportSelected={() => void bulk.exportCsv(bulk.selectedRows)}
        onClearSelection={bulk.clearSelection}
        onPageSizeChange={view.setPageSize}
        onPageChange={view.setPage}
      />

      <EntityTableSheets
        surface={surface}
        sheet={sheets.sheet}
        openRecord={openRecord}
        fullRecordHasData={Boolean(fullRecord.data)}
        fullRecordError={fullRecord.error}
        fullRecordErrorStatus={fullRecord.errorStatus}
        recordLoading={recordLoading}
        recordUnavailable={recordUnavailable}
        busyAction={sheets.busyAction}
        reason={sheets.reason}
        actionValue={sheets.actionValue}
        saving={sheets.saving}
        formId={formId}
        formError={sheets.formError}
        formDirtyCount={sheets.formDirtyCount}
        mayCreateInForm={mayCreateInForm}
        context={context}
        unsavedPrompt={sheets.unsaved.prompt}
        bulkConfirm={bulk.bulkConfirm}
        selectedCount={bulk.selectedRows.length}
        bulkBusy={bulk.bulkBusy}
        automationsTarget={sheets.automationsTarget}
        pendingDelete={sheets.pendingDelete}
        deleting={sheets.deleting}
        eligibleActions={openRecord ? actionsFor(openRecord) : []}
        pagination={sheetPagination}
        recordTitle={recordTitle}
        canDeleteRecord={canDeleteRecord}
        canEditRecord={canEditRecord}
        actionButtons={presentation.actionButtons}
        onCloseSheet={sheets.closeSheet}
        onSetSheet={sheets.setSheet}
        onBackToRecord={sheets.backToRecord}
        onSetReason={sheets.setReason}
        onSetActionValue={sheets.setActionValue}
        onSetFormDirty={sheets.setFormDirty}
        onClearRecordParam={() => view.setRecord(null)}
        onReloadFullRecord={fullRecord.reload}
        onStartAction={sheets.startAction}
        onRunAction={sheets.runAction}
        onSaveForm={sheets.save}
        onRequestDelete={sheets.setPendingDelete}
        onCloseDelete={() => {
          if (!sheets.deleting) sheets.setPendingDelete(null);
        }}
        onConfirmDelete={sheets.confirmDelete}
        onRunBulk={bulk.runBulk}
        onCloseBulkConfirm={() => {
          if (!bulk.bulkBusy) bulk.setBulkConfirm(null);
        }}
        onSetAutomationsTarget={sheets.setAutomationsTarget}
      />
    </ErpPage>
  );
}
