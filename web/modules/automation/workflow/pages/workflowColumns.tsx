import { GitForkIcon, PlayIcon, Share2Icon, StarIcon, Trash2Icon } from 'lucide-react';
import type { ReactNode } from 'react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { DataTableColumn } from '@erp/components/DataTable';
import { LogicFlowButton, LogicFlowLink } from '@erp/components/LogicFlowButton';
import { TableSwitch } from '@erp/components/TableSwitch';
import { Timestamp } from '@erp/components/Timestamp';
import { workflowRunPath } from '@erp/components/automationPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { listedWords } from '../lib/publication';
import { recordTitle } from '../lib/valueChoices';
import type { WorkflowSummary } from '../lib/workflowApi';
import type { WorkflowRow } from '../lib/workflowList';
import { MANUAL_EVENT } from '../lib/stepKinds';
import { RunStatusChip } from '../components/RunStatusChip';
import { WhenCell } from '../components/WhenCell';
import { WorkflowRowMenu } from '../components/WorkflowCards';

const NONE = <span className="text-ink3">—</span>;

function LastRunCell({
  workflowId,
  workflowName,
  lastRun,
  recent,
}: Pick<WorkflowSummary, 'lastRun' | 'recent'> & {
  readonly workflowId: string;
  readonly workflowName: string;
}) {
  if (!lastRun) return <span className="text-ink3">Never</span>;
  return (
    <span className="flex min-w-0 flex-col items-start gap-0.5">
      <span onClick={(event) => event.stopPropagation()}>
        <LogicFlowLink
          target={{ kind: 'workflow', id: workflowId, runId: lastRun.id, title: workflowName }}
          fallbackTo={workflowRunPath(lastRun.id)}
          className={cn(focusRing, 'inline-flex items-center gap-1.5 rounded-full')}
        >
          <RunStatusChip status={lastRun.status} />
          <span className={cn(chromeText.xs, 'text-ink3')}>
            <Timestamp value={lastRun.at} show="relative" />
            {lastRun.test && ', a test'}
          </span>
          <span className="sr-only">See the run</span>
        </LogicFlowLink>
      </span>
      {recent.failed > 0 && (
        <span className={cn(chromeText.xs, 'text-bad')}>
          {`${formatCount(recent.failed)} of ${countOf(recent.runs, 'run')} failed this week`}
        </span>
      )}
    </span>
  );
}

function RowAction({
  label,
  title,
  icon,
  onRun,
}: {
  readonly label: string;
  readonly title: string;
  readonly icon: ReactNode;
  readonly onRun: () => void;
}) {
  return (
    <Btn
      variant="quiet"
      size="xs"
      aria-label={label}
      title={title}
      icon={icon}
      onClick={(event) => {
        event.stopPropagation();
        onRun();
      }}
    />
  );
}

const startsByHand = (row: WorkflowRow) =>
  row.enabled && (row.trigger === '' || row.trigger === MANUAL_EVENT);

export interface WorkflowColumnsContext {
  readonly moduleTitle: (module: string) => string;
  readonly toggling: string | null;
  readonly selected?: ReadonlySet<string> | undefined;
  readonly pinned?: ReadonlySet<string> | undefined;
  readonly may: {
    readonly create?: boolean;
    readonly edit: boolean;
    readonly delete: boolean;
    readonly run: boolean;
  };
  readonly onSelect?: ((id: string, checked: boolean) => void) | undefined;
  readonly onPin?: ((id: string) => void) | undefined;
  readonly onToggle: (row: WorkflowRow, enabled: boolean) => void;
  readonly onRun: (row: WorkflowRow) => void;
  readonly onDuplicate?: ((row: WorkflowRow) => void) | undefined;
  readonly onExport?: ((row: WorkflowRow) => void) | undefined;
  readonly onRename?: ((row: WorkflowRow) => void) | undefined;
  readonly onCopyLink?: ((row: WorkflowRow) => void) | undefined;
  readonly onViewRuns?: ((row: WorkflowRow) => void) | undefined;
  readonly onShare: (row: WorkflowRow) => void;
  readonly onDelete: (row: WorkflowRow) => void;
}

export function workflowColumns({
  moduleTitle,
  toggling,
  selected,
  pinned,
  may,
  onSelect,
  onPin,
  onToggle,
  onRun,
  onDuplicate,
  onExport,
  onRename,
  onCopyLink,
  onViewRuns,
  onShare,
  onDelete,
}: WorkflowColumnsContext): DataTableColumn<WorkflowRow>[] {
  const fullMay = { create: Boolean(may.create), edit: may.edit, delete: may.delete };
  return [
    {
      key: 'name',
      header: 'Name',
      sortable: true,
      render: (row) => {
        const isPinned = pinned?.has(row.id) === true;
        return (
          <span className="flex min-w-0 items-center gap-2">
            {onSelect && (
              <input
                type="checkbox"
                aria-label={`Select ${row.name}`}
                checked={selected?.has(row.id) === true}
                onClick={(event) => event.stopPropagation()}
                onChange={(event) => onSelect(row.id, event.target.checked)}
                className="size-3.5 shrink-0 rounded border-edge accent-accent"
              />
            )}
            {onPin && (
              <button
                tabIndex={0}
                type="button"
                aria-label={isPinned ? `Unpin ${row.name}` : `Pin ${row.name}`}
                aria-pressed={isPinned}
                onClick={(event) => {
                  event.stopPropagation();
                  onPin(row.id);
                }}
                className={cn(
                  'shrink-0 rounded p-0.5 hover:bg-panel2',
                  isPinned ? 'text-warn' : 'text-ink3/50 hover:text-ink',
                )}
              >
                <StarIcon className={cn('size-3', isPinned && 'fill-current')} aria-hidden="true" />
              </button>
            )}
            <span className="flex min-w-0 flex-col">
              <span className="truncate font-medium text-ink">{row.name}</span>
              {row.description && (
                <span className={cn(chromeText.xs, 'truncate text-ink3')}>{row.description}</span>
              )}
            </span>
          </span>
        );
      },
    },
    { key: 'starts', header: 'Starts', render: (row) => row.starts },
    {
      key: 'record',
      header: 'Record',
      render: (row) => (row.recordType ? recordTitle(row.recordType) : NONE),
    },
    {
      key: 'app',
      header: 'App',
      render: (row) => (row.module ? moduleTitle(row.module) : NONE),
    },
    {
      key: 'publication',
      header: 'Version',
      render: (row) => {
        const words = listedWords(row);
        return (
          <span title={words.detail || undefined}>
            <Chip tone={words.tone} icon={null}>
              {words.label}
            </Chip>
          </span>
        );
      },
    },
    {
      key: 'enabled',
      header: 'Enabled',
      className: 'erp-switch-column',
      render: (row) => (
        <TableSwitch
          checked={row.enabled}
          busy={toggling === row.id}
          disabled={!may.edit || !row.canChange}
          label={`${row.name} runs by itself`}
          onChange={(next) => onToggle(row, next)}
        />
      ),
    },
    {
      key: 'lastRun',
      header: 'Last run',
      render: (row) => (
        <LastRunCell
          workflowId={row.id}
          workflowName={row.name}
          lastRun={row.lastRun}
          recent={row.recent}
        />
      ),
    },
    {
      key: 'updatedAt',
      header: 'Updated',
      sortable: true,
      render: (row) => <WhenCell value={row.updatedAt} show="relative" />,
    },
    {
      key: 'actions',
      header: 'Actions',
      headerHidden: true,
      align: 'right',
      render: (row) => (
        <span className="inline-flex items-center gap-0.5" data-print="hide">
          <LogicFlowButton
            target={{ kind: 'workflow', id: row.id, title: row.name }}
            variant="quiet"
            size="xs"
            label={`View ${row.name} flow`}
            title="View flow"
            icon={<GitForkIcon aria-hidden="true" className="size-3.5" />}
          >
            {null}
          </LogicFlowButton>
          {may.run && startsByHand(row) && (
            <RowAction
              label={`Run ${row.name} now`}
              title="Run now"
              icon={<PlayIcon aria-hidden="true" className="size-3.5" />}
              onRun={() => onRun(row)}
            />
          )}
          {may.edit && row.canShare && (
            <RowAction
              label={`Share ${row.name}`}
              title="Share"
              icon={<Share2Icon aria-hidden="true" className="size-3.5" />}
              onRun={() => onShare(row)}
            />
          )}
          {may.delete && row.canChange && (
            <RowAction
              label={`Delete ${row.name}`}
              title="Delete"
              icon={<Trash2Icon aria-hidden="true" className="size-3.5" />}
              onRun={() => onDelete(row)}
            />
          )}
          {onDuplicate && onExport && onRename && onCopyLink && onViewRuns && (
            <WorkflowRowMenu
              row={row}
              may={fullMay}
              onDuplicate={onDuplicate}
              onExport={onExport}
              onRename={onRename}
              onCopyLink={onCopyLink}
              onViewRuns={onViewRuns}
              onShare={onShare}
              onDelete={onDelete}
            />
          )}
        </span>
      ),
    },
  ];
}
