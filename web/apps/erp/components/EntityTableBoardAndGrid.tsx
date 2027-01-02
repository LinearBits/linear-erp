import { useRef, useState, type ReactNode } from 'react';
import type { LucideIcon } from 'lucide-react';
import { Btn, chromeText, cn, Notice, useToast } from '@linearbits/sdk/ui';
import {
  isFieldEditable,
  isRecordLocked,
  type ErpEntityAction,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import type { ErpFilterValue } from '@erp/kit/entityViews';
import { useCellCopyShortcut } from '@erp/hooks/useCellCopyShortcut';
import { usePinnedTableColumns } from '@erp/hooks/usePinnedTableColumns';
import { DataTable, type DataTableColumn, type SortValue } from './DataTable';
import { ArchivedOnlyEmpty, archivedOnlyTitle } from './ArchivedOnlyEmpty';
import { ArchivedBadge } from './ArchivedRibbon';
import { EntityBulkBar } from './EntityBulkBar';
import { EntityFirstVisit } from './EntityFirstVisit';
import { EntityReview, type EntityReviewControls } from './EntityReview';
import { ErpBoard, type ErpBoardColumn } from './ErpBoard';
import { FieldValue, type FieldValueContext } from './FieldValue';
import { GridFooter } from './GridFooter';
import { GroupedEntityTable } from './GroupedEntityTable';
import { noMatchesEmpty } from './HubParts';
import { LoadingOpacity } from './LoadingOpacity';
import { MobileEntityCardList, useIsNarrowViewport } from './MobileEntityCardList';
import { RowContextMenu, type RowContextMenuState } from './RowContextMenu';
import { useColumnWidths } from './useColumnWidths';
import { useTableGridNav } from './useTableGridNav';
import { OTHER_BOARD_STATUS, PAGE_SIZE, PAGE_SIZES } from './useEntityTableParams';
import { writeTextToClipboard } from './CopyButton';

/**
 * A list that would not load. A 403 is the role, not a fault: say so, with
 * nothing to retry; anything else can be tried again.
 */
export function LoadErrorNotice({
  title,
  error,
  status,
  onRetry,
}: {
  readonly title: string;
  readonly error: string;
  readonly status: number | null;
  readonly onRetry: () => void;
}) {
  if (status === 403) {
    return (
      <Notice
        className="mb-3"
        badge="No access"
        badgeTone="default"
        title={`Your role cannot see ${title.toLowerCase()}`}
        description="Ask a workspace admin for access if you need it."
      />
    );
  }
  return (
    <Notice
      className="mb-3"
      badge="Error"
      badgeTone="warning"
      title={`Could not load ${title.toLowerCase()}`}
      description={error}
      actions={
        <Btn variant="ghost" onClick={onRetry}>
          Try again
        </Btn>
      }
    />
  );
}

const ignore = () => undefined;

interface EntityTableBoardAndGridProps {
  surface: ErpEntitySurface;
  icon: LucideIcon;
  mode: 'table' | 'cards' | 'board';
  review?: EntityReviewControls | undefined;
  explicitView?: boolean | undefined;
  groupField: ErpEntityField | null;
  groupByField?: ErpEntityField | null | undefined;
  shownFields?: readonly ErpEntityField[] | undefined;
  pinnedCount?: number | undefined;
  isStatusFiltered?: boolean | undefined;
  /** No record exists at all, whatever the status, search or filters. */
  firstVisit?: boolean | undefined;
  /** The list is empty because every record in it is archived. */
  allArchived?: boolean | undefined;
  /** Lists the archived records too; absent when the list is not empty because of them. */
  onShowArchived?: (() => void) | undefined;
  /**
   * The rows or cards are the previous page's, still on screen while the next
   * one loads: nothing here opens, ticks or acts on them.
   */
  rowsHeld?: boolean | undefined;
  boardLoading: boolean;
  boardHasData: boolean;
  boardError: string | null;
  boardErrorStatus: number | null;
  boardColumns: readonly ErpBoardColumn[];
  boardRows: readonly ErpRecord[];
  boardMoves: boolean;
  boardCardFields: readonly ErpEntityField[];
  statusOptions: readonly NonNullable<ErpEntityField['options']>[number][];
  resourceLoading: boolean;
  resourceError: string | null;
  resourceErrorStatus: number | null;
  columns: DataTableColumn<ErpRecord>[];
  rows: readonly ErpRecord[];
  sort: SortValue;
  footer: ReactNode;
  cursorKey: string | null;
  mayBulk: boolean;
  selected: ReadonlySet<string>;
  selectedRows: readonly ErpRecord[];
  bulkActions: readonly ErpEntityAction[];
  bulkDeletable: boolean;
  bulkBusy: string | null;
  exporting: boolean;
  q: string;
  filters: Record<string, ErpFilterValue>;
  statusLabel: string | undefined;
  mayCreate: boolean;
  page: number;
  pageSize: number;
  pageCount: number;
  total: number;
  context: FieldValueContext;
  canEditRecord?: ((record: ErpRecord) => boolean) | undefined;
  canDuplicateRecord?: boolean | undefined;
  canDeleteRecord?: ((record: ErpRecord) => boolean) | undefined;
  actionsFor?: ((record: ErpRecord) => readonly ErpEntityAction[]) | undefined;
  onReloadResource: () => void;
  onReloadBoard: () => void;
  onOpenDetail: (record: ErpRecord) => void;
  onEditRecord?: ((record: ErpRecord) => void) | undefined;
  onDuplicateRecord?: ((record: ErpRecord) => void) | undefined;
  onOpenAutomations?: ((record: ErpRecord) => void) | undefined;
  onRunRowAction?: ((record: ErpRecord, action: ErpEntityAction) => void) | undefined;
  onDeleteRecord?: ((record: ErpRecord) => void) | undefined;
  onOpenCreate: () => void;
  onSort: (sort: SortValue) => void;
  onToggleRow: (key: string, index: number, range: boolean) => void;
  onToggleAll: () => void;
  onBoardMove: (record: ErpRecord, to: string) => Promise<void>;
  onBoardColumnOf: (record: ErpRecord) => string;
  onRecordTitle: (record: ErpRecord) => string;
  onClearSearch: () => void;
  /** Leaves the open status tab for every record; absent on the All tab. */
  onShowAll?: (() => void) | undefined;
  onStartBulkAction: (action: ErpEntityAction) => void;
  onBulkDelete: () => void;
  onExportSelected: () => void;
  onClearSelection: () => void;
  onPageSizeChange: (size: number) => void;
  onPageChange: (page: number) => void;
}

/** Main data body: board view or paginated data table, bulk action bar, and pager. */
export function EntityTableBoardAndGrid({
  surface,
  icon: Icon,
  mode,
  review,
  explicitView = false,
  groupField,
  groupByField = null,
  shownFields = [],
  pinnedCount = 0,
  isStatusFiltered = false,
  firstVisit = false,
  allArchived = false,
  onShowArchived,
  rowsHeld = false,
  boardLoading,
  boardHasData,
  boardError,
  boardErrorStatus,
  boardColumns,
  boardRows,
  boardMoves,
  boardCardFields,
  statusOptions,
  resourceLoading,
  resourceError,
  resourceErrorStatus,
  columns,
  rows,
  sort,
  footer,
  cursorKey,
  mayBulk,
  selected,
  selectedRows,
  bulkActions,
  bulkDeletable,
  bulkBusy,
  exporting,
  q,
  filters,
  statusLabel,
  mayCreate,
  page,
  pageSize,
  pageCount,
  total,
  context,
  canEditRecord,
  canDuplicateRecord = false,
  canDeleteRecord,
  actionsFor,
  onReloadResource,
  onReloadBoard,
  onOpenDetail: openDetail,
  onEditRecord,
  onDuplicateRecord,
  onOpenAutomations,
  onRunRowAction,
  onDeleteRecord,
  onOpenCreate,
  onSort,
  onToggleRow: toggleRow,
  onToggleAll: toggleAll,
  onBoardMove,
  onBoardColumnOf,
  onRecordTitle,
  onClearSearch,
  onShowAll,
  onStartBulkAction,
  onBulkDelete,
  onExportSelected,
  onClearSelection,
  onPageSizeChange,
  onPageChange,
}: EntityTableBoardAndGridProps) {
  const toast = useToast();
  const isNarrow = useIsNarrowViewport();
  const [contextMenu, setContextMenu] = useState<RowContextMenuState | null>(null);
  const tableWrapRef = useRef<HTMLDivElement>(null);
  const cellCopy = useCellCopyShortcut(() => toast.push('Copied cell value', 'success'));
  const isFiltered = Boolean(q || Object.keys(filters).length > 0 || isStatusFiltered);
  const columnKeys = columns.filter((column) => !column.headerHidden).map((column) => column.key);
  const columnSig = `${columnKeys.join(',')}:${rows.length}:${mode}:${groupByField?.key ?? ''}`;
  usePinnedTableColumns(tableWrapRef, pinnedCount, mayBulk, columnSig);
  useColumnWidths(tableWrapRef, columnKeys, columnSig, mayBulk);
  useTableGridNav(tableWrapRef, mode === 'table' && !rowsHeld);
  const effectiveMode: 'table' | 'cards' | 'board' =
    mode === 'table' && !explicitView && isNarrow ? 'cards' : mode;
  const onOpenDetail = rowsHeld ? ignore : openDetail;
  const onToggleRow = rowsHeld ? ignore : toggleRow;
  const onToggleAll = rowsHeld ? ignore : toggleAll;
  const openContextMenu = (record: ErpRecord, x: number, y: number) => {
    if (!rowsHeld) setContextMenu({ record, x, y });
  };
  if (rowsHeld && contextMenu) setContextMenu(null);
  const copyRecordLink = (record: ErpRecord) => {
    const url = new URL(window.location.href);
    if (typeof record.id === 'string') url.searchParams.set('record', record.id);
    void writeTextToClipboard(url.toString()).then((ok) =>
      ok ? toast.push('Link copied', 'success') : toast.push('Could not copy the link.', 'error'),
    );
  };

  return (
    <>
      {resourceError && (
        <LoadErrorNotice
          title={surface.title}
          error={resourceError}
          status={resourceErrorStatus}
          onRetry={onReloadResource}
        />
      )}

      {firstVisit ? (
        <EntityFirstVisit
          surface={surface}
          icon={Icon}
          onCreate={mayCreate ? onOpenCreate : undefined}
          onReload={mode === 'board' ? onReloadBoard : onReloadResource}
        />
      ) : mode === 'board' && groupField && allArchived ? (
        <ArchivedOnlyEmpty
          icon={Icon}
          plural={surface.title.toLowerCase()}
          onShow={onShowArchived}
        />
      ) : mode === 'board' && groupField ? (
        <>
          {boardError && (
            <LoadErrorNotice
              title={surface.title}
              error={boardError}
              status={boardErrorStatus}
              onRetry={onReloadBoard}
            />
          )}
          <ErpBoard
            label={`${surface.title} by ${groupField.label.toLowerCase()}`}
            loading={boardLoading && !boardHasData}
            busy={rowsHeld}
            columns={boardColumns}
            items={boardRows}
            itemKey={(record) => String(record.id)}
            columnOf={onBoardColumnOf}
            onMove={boardMoves ? onBoardMove : undefined}
            canMove={(record, to) =>
              !isRecordLocked(surface, record) &&
              to !== OTHER_BOARD_STATUS &&
              statusOptions.find((o) => o.value === to)?.selectable !== false &&
              isFieldEditable(surface, groupField, record)
            }
            emptyColumn="None"
            renderCard={(record) => (
              <>
                <button
                  tabIndex={0}
                  type="button"
                  onClick={() => onOpenDetail(record)}
                  className={cn(
                    chromeText.sm,
                    'block w-full truncate text-start font-medium text-ink hover:text-[var(--eh-ink)] focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none',
                  )}
                >
                  {onRecordTitle(record)}
                </button>
                {record.archived === true && (
                  <ArchivedBadge
                    className="mt-1"
                    state={{ kind: 'archived', label: 'Archived', tone: 'warn' }}
                  />
                )}
                {boardCardFields.length > 0 && (
                  <dl className={cn(chromeText.xs, 'mt-1 flex flex-col gap-0.5 text-ink2')}>
                    {boardCardFields.map((field) => (
                      <div key={field.key} className="flex min-w-0 items-center gap-1.5">
                        <dt className="sr-only">{field.label}</dt>
                        <dd className="min-w-0 truncate">
                          <FieldValue field={field} record={record} context={context} />
                        </dd>
                      </div>
                    ))}
                  </dl>
                )}
              </>
            )}
          />
        </>
      ) : review && rows.length > 0 ? (
        <LoadingOpacity loading={resourceLoading}>
          <EntityReview
            {...review}
            surface={surface}
            rows={rows}
            shownFields={shownFields}
            context={context}
            cursorKey={cursorKey}
            selected={selected}
            mayBulk={mayBulk}
            onToggleRow={onToggleRow}
            recordTitle={onRecordTitle}
            onOpenDetail={onOpenDetail}
            onMenu={openContextMenu}
          />
        </LoadingOpacity>
      ) : effectiveMode === 'cards' && (rows.length > 0 || resourceLoading) ? (
        <LoadingOpacity loading={resourceLoading && rows.length > 0}>
          <MobileEntityCardList
            surface={surface}
            rows={rows}
            shownFields={shownFields}
            loading={resourceLoading && rows.length === 0}
            context={context}
            mayBulk={mayBulk}
            selected={selected}
            recordTitle={onRecordTitle}
            onToggleRow={onToggleRow}
            onOpenDetail={onOpenDetail}
            onRowContextMenu={openContextMenu}
          />
        </LoadingOpacity>
      ) : groupByField && rows.length > 0 ? (
        <LoadingOpacity loading={resourceLoading}>
          <div
            className={cn('erp-studio-grid', rows.length > 80 && 'erp-studio-grid--virtual')}
            data-virtualized={rows.length > 80 ? 'true' : undefined}
            ref={tableWrapRef}
            onMouseOver={cellCopy.onMouseOver}
            onMouseLeave={cellCopy.onMouseLeave}
          >
            <GroupedEntityTable
              label={surface.title}
              groupByField={groupByField}
              columns={columns}
              shownFields={shownFields}
              rows={rows}
              context={context}
              cursorKey={cursorKey}
              mayBulk={mayBulk}
              selected={selected}
              footer={footer}
              onToggleRow={onToggleRow}
              onOpenDetail={onOpenDetail}
              onRowContextMenu={openContextMenu}
            />
          </div>
        </LoadingOpacity>
      ) : (
        <LoadingOpacity loading={resourceLoading && rows.length > 0}>
          <div
            className={cn('erp-studio-grid', rows.length > 80 && 'erp-studio-grid--virtual')}
            data-virtualized={rows.length > 80 ? 'true' : undefined}
            ref={tableWrapRef}
            onMouseOver={cellCopy.onMouseOver}
            onMouseLeave={cellCopy.onMouseLeave}
            onContextMenu={(event) => {
              const tr = (event.target as HTMLElement | null)?.closest<HTMLElement>(
                'tr[data-row-key]',
              );
              const key = tr?.getAttribute('data-row-key');
              if (!key) return;
              const match = rows.find((r, i) => String(r.id ?? i) === key);
              if (!match) return;
              event.preventDefault();
              openContextMenu(match, event.clientX, event.clientY);
            }}
          >
            <DataTable
              label={surface.title}
              columns={columns}
              rows={rows}
              rowKey={(record, index) => String(record.id ?? index)}
              loading={resourceLoading && rows.length === 0}
              failed={resourceError !== null}
              sort={sort}
              onSort={onSort}
              onRowActivate={onOpenDetail}
              footer={footer}
              activeKey={cursorKey}
              selection={mayBulk ? { selected, onToggle: onToggleRow, onToggleAll } : undefined}
              empty={
                q || Object.keys(filters).length > 0
                  ? noMatchesEmpty({
                      query: q,
                      onClear: onClearSearch,
                      clearLabel:
                        Object.keys(filters).length > 0 ? 'Clear filters' : 'Clear search',
                    })
                  : {
                      icon: (
                        <span className="erp-chip erp-chip--solid size-11">
                          <Icon aria-hidden="true" className="size-5" />
                        </span>
                      ),
                      title: allArchived
                        ? archivedOnlyTitle(surface.title.toLowerCase())
                        : statusLabel
                          ? `No ${statusLabel.toLowerCase()} ${surface.title.toLowerCase()}`
                          : `No ${surface.title.toLowerCase()} yet`,
                      ...(allArchived
                        ? onShowArchived
                          ? {
                              action: (
                                <Btn variant="quiet" onClick={onShowArchived}>
                                  Show archived
                                </Btn>
                              ),
                            }
                          : {}
                        : onShowAll
                          ? {
                              action: (
                                <Btn variant="quiet" onClick={onShowAll}>
                                  Show all {surface.title.toLowerCase()}
                                </Btn>
                              ),
                            }
                          : {}),
                    }
              }
            />
          </div>
        </LoadingOpacity>
      )}

      {mode !== 'board' && (
        <EntityBulkBar
          count={selectedRows.length}
          noun={surface.noun}
          actions={bulkActions}
          canDelete={bulkDeletable}
          busy={bulkBusy ?? (exporting ? 'Exporting…' : null)}
          onAction={onStartBulkAction}
          onDelete={onBulkDelete}
          onExport={onExportSelected}
          onClear={onClearSelection}
        />
      )}

      {mode !== 'board' && !firstVisit && (
        <GridFooter
          shownCount={rows.length}
          total={total}
          selectedCount={selectedRows.length}
          isFiltered={isFiltered}
          onResetFilters={onClearSearch}
          page={page}
          pageSize={pageSize}
          pageSizes={PAGE_SIZES}
          pageCount={pageCount}
          label={surface.title}
          showPageSize={total > 0 || pageSize !== PAGE_SIZE}
          onPageSizeChange={onPageSizeChange}
          onPageChange={onPageChange}
        />
      )}

      <RowContextMenu
        state={contextMenu}
        recordTitle={contextMenu ? onRecordTitle(contextMenu.record) : ''}
        canEdit={Boolean(contextMenu && canEditRecord?.(contextMenu.record) && onEditRecord)}
        canDuplicate={Boolean(contextMenu && canDuplicateRecord && onDuplicateRecord)}
        canDelete={Boolean(contextMenu && canDeleteRecord?.(contextMenu.record) && onDeleteRecord)}
        actions={contextMenu && actionsFor ? actionsFor(contextMenu.record) : []}
        onOpen={onOpenDetail}
        onEdit={(r) => onEditRecord?.(r)}
        onDuplicate={(r) => onDuplicateRecord?.(r)}
        onCopyLink={copyRecordLink}
        onAutomations={(r) => onOpenAutomations?.(r)}
        onRunAction={(r, a) => onRunRowAction?.(r, a)}
        onDelete={(r) => onDeleteRecord?.(r)}
        onClose={() => setContextMenu(null)}
      />
    </>
  );
}
