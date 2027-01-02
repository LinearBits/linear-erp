import {
  ActivityIcon,
  CopyIcon,
  DownloadIcon,
  GitForkIcon,
  Link2Icon,
  MoreHorizontalIcon,
  PencilIcon,
  PlayIcon,
  Share2Icon,
  StarIcon,
  Trash2Icon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { ErpMenu } from '@erp/components/ErpMenu';
import { LogicFlowButton, LogicFlowLink } from '@erp/components/LogicFlowButton';
import { Timestamp } from '@erp/components/Timestamp';
import { workflowRunPath } from '@erp/components/automationPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { EnabledSwitch } from '../components/EnabledSwitch';
import { RunStatusChip } from '../components/RunStatusChip';
import { listedWords } from '../lib/publication';
import { MANUAL_EVENT } from '../lib/stepKinds';
import type { WorkflowRow } from '../lib/workflowList';

const startsByHand = (row: WorkflowRow) =>
  row.enabled && (row.trigger === '' || row.trigger === MANUAL_EVENT);

export function WorkflowRowMenu({
  row,
  may,
  onDuplicate,
  onExport,
  onRename,
  onCopyLink,
  onViewRuns,
  onShare,
  onDelete,
}: {
  readonly row: WorkflowRow;
  readonly may: { readonly create: boolean; readonly edit: boolean; readonly delete: boolean };
  readonly onDuplicate: (row: WorkflowRow) => void;
  readonly onExport: (row: WorkflowRow) => void;
  readonly onRename: (row: WorkflowRow) => void;
  readonly onCopyLink: (row: WorkflowRow) => void;
  readonly onViewRuns: (row: WorkflowRow) => void;
  readonly onShare: (row: WorkflowRow) => void;
  readonly onDelete: (row: WorkflowRow) => void;
}) {
  return (
    <span onClick={(event) => event.stopPropagation()}>
      <ErpMenu
        label={`More actions for ${row.name}`}
        align="end"
        icon={<MoreHorizontalIcon className="size-3.5" aria-hidden="true" />}
      >
        {(close) => (
          <div className="flex min-w-44 flex-col">
            <Btn
              size="sm"
              variant="quiet"
              className="justify-start"
              icon={<Link2Icon className="size-3.5" aria-hidden="true" />}
              onClick={() => {
                close();
                onCopyLink(row);
              }}
            >
              Copy link
            </Btn>
            <Btn
              size="sm"
              variant="quiet"
              className="justify-start"
              icon={<ActivityIcon className="size-3.5" aria-hidden="true" />}
              onClick={() => {
                close();
                onViewRuns(row);
              }}
            >
              View runs
            </Btn>
            {may.edit && row.canChange && (
              <Btn
                size="sm"
                variant="quiet"
                className="justify-start"
                icon={<PencilIcon className="size-3.5" aria-hidden="true" />}
                onClick={() => {
                  close();
                  onRename(row);
                }}
              >
                Rename
              </Btn>
            )}
            {may.create && (
              <Btn
                size="sm"
                variant="quiet"
                className="justify-start"
                icon={<CopyIcon className="size-3.5" aria-hidden="true" />}
                onClick={() => {
                  close();
                  onDuplicate(row);
                }}
              >
                Duplicate
              </Btn>
            )}
            <Btn
              size="sm"
              variant="quiet"
              className="justify-start"
              icon={<DownloadIcon className="size-3.5" aria-hidden="true" />}
              onClick={() => {
                close();
                onExport(row);
              }}
            >
              Export JSON
            </Btn>
            {may.edit && row.canShare && (
              <Btn
                size="sm"
                variant="quiet"
                className="justify-start"
                icon={<Share2Icon className="size-3.5" aria-hidden="true" />}
                onClick={() => {
                  close();
                  onShare(row);
                }}
              >
                Share
              </Btn>
            )}
            {may.delete && row.canChange && (
              <Btn
                size="sm"
                variant="danger"
                className="justify-start"
                icon={<Trash2Icon className="size-3.5" aria-hidden="true" />}
                onClick={() => {
                  close();
                  onDelete(row);
                }}
              >
                Delete
              </Btn>
            )}
          </div>
        )}
      </ErpMenu>
    </span>
  );
}

/** Compact card grid layout for workflows. */
export function WorkflowCards({
  rows,
  selected,
  pinned,
  toggling,
  may,
  onSelect,
  onPin,
  onOpen,
  onToggle,
  onRun,
  onDuplicate,
  onExport,
  onRename,
  onCopyLink,
  onViewRuns,
  onShare,
  onDelete,
}: {
  readonly rows: readonly WorkflowRow[];
  readonly selected: ReadonlySet<string>;
  readonly pinned: ReadonlySet<string>;
  readonly toggling: string | null;
  readonly may: {
    readonly create: boolean;
    readonly edit: boolean;
    readonly delete: boolean;
    readonly run: boolean;
  };
  readonly onSelect: (id: string, checked: boolean) => void;
  readonly onPin: (id: string) => void;
  readonly onOpen: (id: string) => void;
  readonly onToggle: (row: WorkflowRow, enabled: boolean) => void;
  readonly onRun: (row: WorkflowRow) => void;
  readonly onDuplicate: (row: WorkflowRow) => void;
  readonly onExport: (row: WorkflowRow) => void;
  readonly onRename: (row: WorkflowRow) => void;
  readonly onCopyLink: (row: WorkflowRow) => void;
  readonly onViewRuns: (row: WorkflowRow) => void;
  readonly onShare: (row: WorkflowRow) => void;
  readonly onDelete: (row: WorkflowRow) => void;
}) {
  return (
    <div
      aria-label="Workflow cards"
      className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4"
    >
      {rows.map((row) => {
        const isPinned = pinned.has(row.id);
        const isSelected = selected.has(row.id);
        const version = listedWords(row);
        return (
          <article
            key={row.id}
            onClick={() => onOpen(row.id)}
            className={cn(
              RADIUS_SHELL,
              'flex cursor-pointer flex-col gap-2 border bg-panel p-3 transition-colors hover:border-edge2 hover:bg-panel2/40',
              isSelected ? 'border-accent bg-accentbg/20' : 'border-edge',
            )}
          >
            <div className="flex items-start justify-between gap-2">
              <div className="flex min-w-0 items-center gap-2">
                <input
                  type="checkbox"
                  aria-label={`Select ${row.name}`}
                  checked={isSelected}
                  onClick={(event) => event.stopPropagation()}
                  onChange={(event) => onSelect(row.id, event.target.checked)}
                  className="size-3.5 rounded border-edge accent-accent"
                />
                <span
                  aria-hidden="true"
                  className={cn(
                    'size-2 shrink-0 rounded-full',
                    row.enabled ? 'bg-good' : 'bg-ink3/40',
                  )}
                />
                <h3 className={cn(chromeText.sm, 'm-0 truncate font-semibold text-ink')}>
                  {row.name}
                </h3>
              </div>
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
                  'rounded p-0.5 transition-colors hover:bg-panel2',
                  isPinned ? 'text-warn' : 'text-ink3 hover:text-ink',
                )}
              >
                <StarIcon
                  className={cn('size-3.5', isPinned && 'fill-current')}
                  aria-hidden="true"
                />
              </button>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <Chip tone="default" icon={null}>
                {row.starts}
              </Chip>
              <Chip tone={version.tone} icon={null}>
                {version.label}
              </Chip>
              {row.recent.failed > 0 && (
                <Chip tone="bad" icon={null}>
                  {`${formatCount(row.recent.failed)}/${countOf(row.recent.runs, 'run')} failed`}
                </Chip>
              )}
            </div>
            <div className="flex items-center justify-between gap-2 border-t border-edge pt-2">
              <span onClick={(event) => event.stopPropagation()} className="min-w-0 truncate">
                {row.lastRun ? (
                  <LogicFlowLink
                    target={{
                      kind: 'workflow',
                      id: row.id,
                      runId: row.lastRun.id,
                      title: row.name,
                    }}
                    fallbackTo={workflowRunPath(row.lastRun.id)}
                    className="inline-flex items-center gap-1.5"
                  >
                    <RunStatusChip status={row.lastRun.status} />
                    <span className={cn(chromeText.xs, 'text-ink3')}>
                      <Timestamp value={row.lastRun.at} show="relative" />
                    </span>
                  </LogicFlowLink>
                ) : (
                  <span className={cn(chromeText.xs, 'text-ink3')}>No runs yet</span>
                )}
              </span>
              <div className="flex items-center gap-1" onClick={(event) => event.stopPropagation()}>
                <EnabledSwitch
                  enabled={row.enabled}
                  busy={toggling === row.id}
                  disabled={!may.edit || !row.canChange}
                  label={`${row.name} runs by itself`}
                  onChange={(next) => onToggle(row, next)}
                />
                <LogicFlowButton
                  target={{ kind: 'workflow', id: row.id, title: row.name }}
                  variant="quiet"
                  size="xs"
                  label={`View ${row.name} flow`}
                  title="View flow"
                  icon={<GitForkIcon className="size-3.5" aria-hidden="true" />}
                >
                  {null}
                </LogicFlowButton>
                {may.run && startsByHand(row) && (
                  <Btn
                    variant="quiet"
                    size="xs"
                    aria-label={`Run ${row.name} now`}
                    icon={<PlayIcon className="size-3.5" aria-hidden="true" />}
                    onClick={() => onRun(row)}
                  />
                )}
                <WorkflowRowMenu
                  row={row}
                  may={may}
                  onDuplicate={onDuplicate}
                  onExport={onExport}
                  onRename={onRename}
                  onCopyLink={onCopyLink}
                  onViewRuns={onViewRuns}
                  onShare={onShare}
                  onDelete={onDelete}
                />
              </div>
            </div>
          </article>
        );
      })}
    </div>
  );
}
