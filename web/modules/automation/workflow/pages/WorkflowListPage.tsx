import {
  ActivityIcon,
  CableIcon,
  LayoutGridIcon,
  LayoutTemplateIcon,
  ListIcon,
  SlidersHorizontalIcon,
  UploadIcon,
  WorkflowIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyStatePresentational, Notice } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpDialog } from '@erp/components/ErpDialog';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { StudioStatBar } from '@erp/components/StudioStatBar';
import { countOf, showingOf } from '@erp/kit/format';
import { connectionsPath, runsPath } from '../lib/paths';
import { START_KINDS } from '../lib/startEvents';
import { recordTitle } from '../lib/valueChoices';
import { isWorkflowSort, type WorkflowStateFilter } from '../lib/workflowList';
import { FilterSelect } from '../components/FilterSelect';
import { TextLink } from '../components/links';
import { RunNow } from '../components/RunNow';
import { ShareSheet } from '../components/ShareSheet';
import { WorkflowBulkBar } from '../components/WorkflowBulkBar';
import { WorkflowCards } from '../components/WorkflowCards';
import { WorkflowImportSheet } from '../components/WorkflowImportSheet';
import { WorkflowRenameSheet } from '../components/WorkflowRenameSheet';
import { NewWorkflowSheet } from './NewWorkflowSheet';

import { useWorkflowList } from './useWorkflowList';

const VIEW_OPTIONS = [
  { value: 'table', label: 'Table', icon: ListIcon },
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
] as const;

export default function WorkflowListPage() {
  const {
    can,
    moduleTitle,
    resource,
    waiting,
    catalog,
    query,
    setQuery,
    state,
    setState,
    sort,
    setSort,
    app,
    setApp,
    record,
    setRecord,
    start,
    setStart,
    owner,
    setOwner,
    attention,
    setAttention,
    view,
    setView,
    setFiltersOpen,
    setSelected,
    importOpen,
    setImportOpen,
    renaming,
    setRenaming,
    shortcutsOpen,
    setShortcutsOpen,
    bulkBusy,
    confirmBulkDelete,
    setConfirmBulkDelete,
    toggling,
    pendingDelete,
    setPendingDelete,
    deleting,
    sharing,
    setSharing,
    running,
    setRunning,
    mayCreate,
    mayEdit,
    mayDelete,
    adding,
    open,
    pinnedSet,
    togglePin,
    all,
    counts,
    rows,
    liveSelected,
    secondaryCount,
    showMoreFilters,
    resourceError,
    waitingError,
    ready,
    canDelete,
    canShare,
    canRun,
    apps,
    records,
    owners,
    waitingCount,
    healthyPct,
    stateOptions,
    listRef,
    searchRef,
    narrowed,
    firstVisit,
    showAll,
    activeKey,
    toggle,
    duplicate,
    exportOne,
    copyLink,
    rename,
    importWorkflows,
    bulkToggle,
    bulkExport,
    bulkDelete,
    remove,
    toggleSelect,
    viewRuns,
    sharedMay,
    columns,
  } = useWorkflowList();
  return (
    <ErpPage
      size="full"
      icon={WorkflowIcon}
      eyebrow="Automation"
      title="Workflows"
      description="Automations triggered by records, schedules, or manual runs."
      actions={
        <>
          <ButtonLink
            to={connectionsPath(record)}
            variant="quiet"
            icon={<CableIcon aria-hidden="true" className="size-3.5" />}
          >
            Connections
          </ButtonLink>
          <ButtonLink
            to={runsPath({ record })}
            variant="quiet"
            icon={<ActivityIcon aria-hidden="true" className="size-3.5" />}
          >
            View runs
          </ButtonLink>
          <ButtonLink
            to={erpModulePath('workflow', 'templates')}
            variant="quiet"
            icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
          >
            Templates
          </ButtonLink>
          {mayCreate && (
            <Btn
              size="sm"
              variant="quiet"
              icon={<UploadIcon aria-hidden="true" className="size-3.5" />}
              onClick={() => setImportOpen(true)}
            >
              Import JSON
            </Btn>
          )}
          <RefreshButton
            loading={resource.loading || waiting.loading}
            onClick={() => {
              resource.reload();
              waiting.reload();
            }}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack tight>
        {waitingCount > 0 && (
          <Notice
            compact
            badge="Waiting"
            badgeTone="warning"
            title={
              waitingCount === 1
                ? 'A version of a workflow waits for approval'
                : `Versions of ${countOf(waitingCount, 'workflow')} wait for approval`
            }
            description="What runs now keeps running until then."
            actions={
              can('workflowlogic:view') ? (
                <ButtonLink size="xs" to={erpModulePath('workflow', 'logic-changes')}>
                  See what waits
                </ButtonLink>
              ) : undefined
            }
          />
        )}
        {waitingError && (
          <RefreshFailed
            quiet
            what="the versions that wait for approval"
            error={waitingError}
            onRetry={waiting.reload}
          />
        )}
        {resource.data && (
          <StudioStatBar
            label="Workflow status"
            items={[
              {
                id: 'all',
                label: 'Total',
                value: counts.all,
                icon: WorkflowIcon,
                active: state === 'all' && !attention,
                onClick: () => {
                  setState('all');
                  setAttention(null);
                },
              },
              {
                id: 'on',
                label: 'On',
                value: counts.on,
                tone: counts.on > 0 ? 'good' : 'neutral',
                active: state === 'on',
                onClick: () => setState('on'),
              },
              {
                id: 'off',
                label: 'Off',
                value: counts.off,
                active: state === 'off',
                onClick: () => setState('off'),
              },
              {
                id: 'failing',
                label: 'Last run failed',
                value: counts.failing,
                tone: counts.failing > 0 ? 'bad' : 'neutral',
                active: state === 'failing',
                onClick: () => setState('failing'),
              },
              {
                id: 'waiting',
                label: 'Awaiting approval',
                value: waitingCount,
                tone: waitingCount > 0 ? 'warn' : 'neutral',
                active: attention === 'waiting',
                onClick: () => setAttention(attention === 'waiting' ? null : 'waiting'),
              },
              {
                id: 'health',
                label: 'Healthy',
                value: `${healthyPct}%`,
                tone: healthyPct === 100 ? 'good' : 'warn',
              },
            ]}
          />
        )}
        <ErpToolbar
          label="Find workflows"
          sticky
          stickyFrom="lg"
          print="params"
          start={
            <>
              <SearchField
                label="Search workflows"
                printLabel="Search"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                inputRef={searchRef}
                className="w-full max-w-xs"
                slashFocus
              />
              <Segments<WorkflowStateFilter>
                label="Workflow state"
                options={stateOptions}
                value={state}
                onChange={setState}
              />
              <Btn
                size="xs"
                variant={showMoreFilters ? 'primary' : 'ghost'}
                icon={<SlidersHorizontalIcon className="size-3" aria-hidden="true" />}
                onClick={() => setFiltersOpen((v) => !v)}
              >
                {secondaryCount > 0 ? `Filters (${secondaryCount})` : 'Filters'}
              </Btn>
            </>
          }
          end={
            <>
              {resource.data && (
                <span role="status" className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                  {showingOf(rows.length, all.length, 'workflow')}
                </span>
              )}
              <ViewToggle
                label="Workflow layout"
                options={VIEW_OPTIONS}
                value={view}
                onChange={setView}
              />
              {mayCreate && <NewButton noun="workflow" onClick={adding.begin} />}
            </>
          }
        />
        {showMoreFilters && (
          <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2/50 px-3 py-2">
            <div className="flex w-full flex-wrap items-center gap-1 border-b border-edge pb-2">
              <Btn
                size="xs"
                variant={!start && !attention ? 'primary' : 'quiet'}
                onClick={() => {
                  setStart(null);
                  setAttention(null);
                }}
              >
                All
              </Btn>
              <Btn
                size="xs"
                variant={attention === 'failed' ? 'primary' : 'quiet'}
                onClick={() => setAttention(attention === 'failed' ? null : 'failed')}
              >
                Needs attention
              </Btn>
              <Btn
                size="xs"
                variant={start === 'manual' ? 'primary' : 'quiet'}
                onClick={() => setStart(start === 'manual' ? null : 'manual')}
              >
                Manual
              </Btn>
              <Btn
                size="xs"
                variant={start === 'schedule' ? 'primary' : 'quiet'}
                onClick={() => setStart(start === 'schedule' ? null : 'schedule')}
              >
                Scheduled
              </Btn>
              <Btn
                size="xs"
                variant={start === 'event' ? 'primary' : 'quiet'}
                onClick={() => setStart(start === 'event' ? null : 'event')}
              >
                Event-driven
              </Btn>
            </div>
            <FilterSelect
              label="App"
              everything="All apps"
              value={app}
              current={app && moduleTitle(app)}
              options={apps}
              onChange={(next) => {
                setApp(next || null);
                setRecord(null);
              }}
            />
            <FilterSelect
              label="Record"
              everything="All records"
              value={record}
              current={record && recordTitle(record)}
              options={records}
              onChange={(next) => setRecord(next || null)}
            />
            <FilterSelect
              label="Starts"
              everything="Any trigger"
              value={start}
              current={start}
              options={START_KINDS.map(({ value, label }) => [value, label])}
              onChange={(next) => setStart(next || null)}
            />
            <FilterSelect
              label="Owner"
              everything="Any owner"
              value={owner}
              current={owner}
              options={owners}
              onChange={(next) => setOwner(next || null)}
            />
            <FilterSelect
              label="Review"
              everything="All workflows"
              value={attention}
              current={attention}
              options={[
                ['failed', 'Failed this week'],
                ['waiting', 'Awaiting approval'],
              ]}
              onChange={(next) =>
                setAttention(next === 'waiting' || next === 'failed' ? next : null)
              }
            />
            {narrowed && (
              <Btn size="xs" variant="quiet" onClick={showAll}>
                Clear all
              </Btn>
            )}
          </div>
        )}
        <WorkflowBulkBar
          count={liveSelected.size}
          busy={bulkBusy}
          mayEdit={ready && mayEdit}
          mayDelete={ready && mayDelete}
          onEnable={() => void bulkToggle(true)}
          onDisable={() => void bulkToggle(false)}
          onExport={() => void bulkExport()}
          onDelete={() => setConfirmBulkDelete(true)}
          onClear={() => setSelected(new Set())}
        />
        {catalog.error && !catalog.data && all.length > 0 && (
          <RefreshFailed
            quiet
            what="which app each workflow belongs to"
            error={catalog.error}
            onRetry={catalog.reload}
          />
        )}
        {resourceError && !resource.data ? (
          <LoadFailed
            title="Workflows could not be loaded"
            error={resourceError}
            onRetry={resource.reload}
          />
        ) : (
          <div ref={listRef} className="contents">
            {resourceError && (
              <RefreshFailed
                quiet
                what="the latest workflows"
                error={resourceError}
                onRetry={resource.reload}
              />
            )}
            {firstVisit ? (
              <EmptyStatePresentational
                icon={WorkflowIcon}
                title={mayCreate ? 'Create your first workflow' : 'No workflows yet'}
                description="A workflow sends a notification, files a task, or calls an API when something happens."
              >
                {mayCreate && <NewButton noun="workflow" shortcut={false} onClick={adding.begin} />}
                <TextLink to={erpModulePath('workflow', 'templates')}>
                  Start from a template
                </TextLink>
              </EmptyStatePresentational>
            ) : view === 'cards' && !resource.loading ? (
              rows.length === 0 ? (
                <div className="p-6 text-center text-sm text-ink3">
                  No workflow matches this filter.{' '}
                  <button
                    tabIndex={0}
                    type="button"
                    className="font-medium text-accent underline"
                    onClick={showAll}
                  >
                    Clear filters
                  </button>
                </div>
              ) : (
                <WorkflowCards
                  rows={rows}
                  selected={liveSelected}
                  pinned={pinnedSet}
                  toggling={toggling}
                  may={sharedMay}
                  onSelect={toggleSelect}
                  onPin={togglePin}
                  onOpen={open}
                  onToggle={(row, enabled) => void toggle(row, enabled)}
                  onRun={setRunning}
                  onDuplicate={(row) => void duplicate(row)}
                  onExport={(row) => void exportOne(row)}
                  onRename={setRenaming}
                  onCopyLink={(row) => void copyLink(row)}
                  onViewRuns={viewRuns}
                  onShare={setSharing}
                  onDelete={setPendingDelete}
                />
              )
            ) : (
              <div className="erp-stacked-records">
                <DataTable
                  label="Workflows"
                  columns={columns}
                  rows={rows}
                  rowKey={(row) => row.id}
                  loading={resource.loading}
                  failed={Boolean(resource.error)}
                  onRowActivate={(row) => open(row.id)}
                  activeKey={activeKey}
                  sort={sort || undefined}
                  onSort={(next) => setSort(isWorkflowSort(next) ? next : '')}
                  empty={
                    narrowed
                      ? noMatchesEmpty({
                          query,
                          onClear: showAll,
                          ...(query.trim() ? {} : { title: 'No workflow matches this filter' }),
                          hint: 'Try a different search or clear the filters.',
                        })
                      : { icon: <WorkflowIcon />, title: 'No workflows to show' }
                  }
                />
              </div>
            )}
          </div>
        )}
      </ErpStack>
      {adding.start && mayCreate && (
        <NewWorkflowSheet {...adding.start} onCreated={open} onClose={adding.close} />
      )}
      <WorkflowImportSheet
        open={importOpen}
        busy={bulkBusy}
        onImport={importWorkflows}
        onClose={() => setImportOpen(false)}
      />
      <WorkflowRenameSheet
        key={renaming?.id ?? ''}
        workflow={renaming}
        busy={bulkBusy}
        onRename={rename}
        onClose={() => setRenaming(null)}
      />
      <RunNow workflow={canRun ? running : null} onClose={() => setRunning(null)} />
      <ShareSheet workflow={canShare ? sharing : null} onClose={() => setSharing(null)} />
      <ConfirmDialog
        open={Boolean(canDelete)}
        title={`Delete ${pendingDelete?.name ?? 'workflow'}?`}
        body="Nothing starts it any more and it leaves this list."
        confirmLabel="Delete workflow"
        busy={deleting}
        onConfirm={() => void remove()}
        onClose={() => setPendingDelete(null)}
      />
      <ConfirmDialog
        open={confirmBulkDelete}
        title={`Delete ${countOf(liveSelected.size, 'workflow')}?`}
        body="Nothing starts them any more and they leave this list."
        confirmLabel="Delete selected"
        tone="danger"
        busy={bulkBusy}
        onConfirm={() => void bulkDelete()}
        onClose={() => setConfirmBulkDelete(false)}
      />
      <ErpDialog
        open={shortcutsOpen}
        onClose={() => setShortcutsOpen(false)}
        size="small"
        title="Workflow shortcuts"
      >
        <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2')}>
          <dt className="font-mono font-semibold text-ink">n</dt>
          <dd className="m-0 text-ink2">New workflow</dd>
          <dt className="font-mono font-semibold text-ink">/</dt>
          <dd className="m-0 text-ink2">Focus search</dd>
          <dt className="font-mono font-semibold text-ink">j / k</dt>
          <dd className="m-0 text-ink2">Move between rows</dd>
          <dt className="font-mono font-semibold text-ink">Enter</dt>
          <dd className="m-0 text-ink2">Open selected workflow</dd>
          <dt className="font-mono font-semibold text-ink">?</dt>
          <dd className="m-0 text-ink2">Show this help</dd>
        </dl>
      </ErpDialog>
    </ErpPage>
  );
}
