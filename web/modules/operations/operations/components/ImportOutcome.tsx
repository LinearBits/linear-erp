import { useState } from 'react';
import { DownloadIcon, PlayIcon, SquareIcon, Undo2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Meter, Notice } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatDate, formatList, showingOf } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { downloadCsv } from '../lib/download';
import { IMPORT_TARGETS } from '../lib/importCatalog';
import { recordNumber } from '../lib/importMonitor';
import {
  canGoOn,
  isWorking,
  notesOf,
  rowsKept,
  rowsLeft,
  runFigures,
  runProgress,
  type ImportNote,
  type ImportRun,
} from '../lib/importRun';
import { useImportRun } from '../lib/useImportRun';
import { PanelSkeleton, RefreshFailed } from './PanelParts';

const ISSUE_COLUMNS: DataTableColumn<ImportNote>[] = [
  {
    key: 'line',
    header: 'Line',
    align: 'right',
    render: (r) => <span className="erp-num">{r.line}</span>,
  },
  { key: 'message', header: 'What the server says', render: (r) => r.message },
];

/** Shown at most, so a file of thousands of bad rows stays quick to draw. */
const MAX_ISSUES = 200;

/** Lines of the file with something to say about each, in a titled section; nothing when there are none. */
export function IssueTable({
  id,
  title,
  issues,
}: {
  readonly id: string;
  readonly title: string;
  readonly issues: readonly ImportNote[];
}) {
  if (issues.length === 0) return null;
  return (
    <ErpSection
      id={id}
      title={title}
      count={issues.length}
      description={
        issues.length > MAX_ISSUES
          ? `${showingOf(MAX_ISSUES, issues.length, 'row')}: the first ones in the file.`
          : undefined
      }
    >
      <DataTable
        label={title}
        columns={ISSUE_COLUMNS}
        rows={issues.slice(0, MAX_ISSUES)}
        rowKey={(r, i) => `${r.line}-${i}`}
        empty={{ title: 'None' }}
      />
    </ErpSection>
  );
}

const HEADING: Readonly<Record<ImportRun['status'], string>> = {
  draft: 'Not started',
  pending: 'Waiting to start…',
  in_progress: 'Importing…',
  completed: 'Import finished',
  partial: 'Import finished',
  failed: 'Import stopped',
  cancelled: 'Import stopped',
  rolling_back: 'Undoing…',
  rolled_back: 'Import undone',
};

function outcomeTitle(run: ImportRun, one: string, many: string): string {
  const { created, updated, undone, kept } = run.counts;
  if (run.status === 'rolled_back') {
    return undone > 0
      ? `${countOf(undone, one, many)} taken back`
      : `${countOf(kept, one, many)} could not be taken back`;
  }
  const parts = [
    ...(created > 0 ? [`${countOf(created, one, many)} added`] : []),
    ...(updated > 0 ? [`${countOf(updated, one, many)} changed`] : []),
  ];
  return parts.length ? formatList(parts) : 'Nothing was imported';
}

function outcomeText(run: ImportRun): string {
  const { skipped, refused, kept } = run.counts;
  const left = rowsLeft(run);
  const out: string[] = [];
  if (run.problem) out.push(run.problem);
  if (run.status === 'rolled_back') {
    if (kept > 0) {
      out.push(
        `${countOf(kept, 'record')} ${kept === 1 ? 'stays' : 'stay'}, for the reasons below.`,
      );
    } else if (!run.problem) out.push('Nothing of this import is left.');
    if (notesOf(run, 'undone').length > 0) {
      out.push('Records of this kind are never deleted, so they were archived.');
    }
    return out.join(' ');
  }
  if (left > 0) out.push(`${countOf(left, 'row')} ${left === 1 ? 'is' : 'are'} still to come.`);
  if (refused > 0) {
    out.push(
      refused === 1
        ? '1 row was left out. Fix it in the file and import just that row again.'
        : `${formatCount(refused)} rows were left out. Fix them in the file and import just those rows again.`,
    );
  }
  if (skipped > 0) {
    out.push(
      `${countOf(skipped, 'row')} ${skipped === 1 ? 'was' : 'were'} skipped: already there.`,
    );
  }
  if (out.length === 0) out.push('Every row went in.');
  if (run.can_undo && run.undo_until) {
    out.push(`You can undo it until ${formatDate(run.undo_until)}.`);
  }
  return out.join(' ');
}

/**
 * An import the server runs: its progress while it works, then how it went,
 * what was left out, and the ways on (go on, undo, see the records). `record`
 * is its line in the import history, for the figures once the rows are gone.
 */
export function ImportOutcome({
  id,
  record,
  historyLink = false,
  onRestart,
}: {
  readonly id: string;
  readonly record?: ErpRecord | undefined;
  readonly historyLink?: boolean | undefined;
  readonly onRestart?: (() => void) | undefined;
}) {
  const can = useErpCan();
  const { resource, run, busy, error, move } = useImportRun(id);
  const [confirming, setConfirming] = useState<'stop' | 'undo' | null>(null);

  const again = onRestart ? (
    <Btn variant="quiet" onClick={onRestart}>
      Import another file
    </Btn>
  ) : null;

  if (!run) {
    return resource.error ? (
      <ErpStack>
        <LoadFailed what="the import" error={resource.error} onRetry={resource.reload} />
        {again && <div>{again}</div>}
      </ErpStack>
    ) : (
      <PanelSkeleton label="Loading the import" />
    );
  }

  const target = IMPORT_TARGETS.find((t) => t.entity === run.entity);
  const one = target?.one ?? 'record';
  const many = (target?.label ?? 'records').toLowerCase();
  const working = isWorking(run);
  const undoing = run.status === 'rolling_back';
  const progress = runProgress(run);
  const mayStop = !undoing && (run.mine || can('importhistory:edit'));
  const problems = notesOf(run, 'refused');

  if (!rowsKept(run)) {
    return (
      <Notice
        title={HEADING[run.status]}
        description={`${record ? `${countOf(recordNumber(record, 'successful_records'), 'row')} imported, ${formatCount(recordNumber(record, 'failed_records'))} left out. ` : ''}What happened to each row is kept for 30 days, so this import can no longer be undone.`}
        actions={again}
      />
    );
  }

  return (
    <ErpStack>
      <RefreshFailed what="the progress" error={resource.lastError} onRetry={resource.reload} />
      {error && <ErpFormError>{error}</ErpFormError>}
      <ErpSection
        id="import-progress"
        title={HEADING[run.status]}
        collapsible={false}
        landmark
        padded
      >
        <ErpStack tight aria-live="polite">
          <Meter
            value={progress.total ? progress.done / progress.total : 1}
            max={1}
            tone={working ? 'accent' : run.status === 'completed' ? 'good' : 'warn'}
            height={8}
            label={`${formatCount(progress.done)} of ${countOf(progress.total, 'row')} done`}
          />
          <p className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>
            {`${formatCount(progress.done)} of ${countOf(progress.total, 'row')} done · ${runFigures(run)}`}
          </p>
          {working && (
            <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2 text-ink3')}>
              You can close this page: it goes on by itself, and the import monitor shows it.
              {mayStop && (
                <Btn
                  size="xs"
                  icon={<SquareIcon className="size-3" />}
                  disabled={busy !== null && busy !== 'cancelImport'}
                  loading={busy === 'cancelImport'}
                  onClick={() => setConfirming('stop')}
                >
                  Stop
                </Btn>
              )}
            </p>
          )}
        </ErpStack>
      </ErpSection>
      {!working && (
        <Notice
          badge={
            run.status === 'rolled_back'
              ? 'Undone'
              : run.status === 'completed'
                ? 'Done'
                : canGoOn(run)
                  ? 'Stopped'
                  : run.status === 'partial'
                    ? 'Partly'
                    : 'Failed'
          }
          badgeTone={
            run.status === 'completed' || (run.status === 'rolled_back' && run.counts.kept === 0)
              ? 'success'
              : 'warning'
          }
          title={outcomeTitle(run, one, many)}
          description={outcomeText(run)}
          actions={
            <span className="flex flex-wrap gap-2">
              {run.mine && canGoOn(run) && (
                <Btn
                  variant="primary"
                  icon={<PlayIcon className="size-3.5" />}
                  disabled={busy !== null && busy !== 'startImport'}
                  loading={busy === 'startImport'}
                  onClick={() => void move('startImport')}
                >
                  {`Import the other ${countOf(rowsLeft(run), 'row')}`}
                </Btn>
              )}
              {target && (
                <ButtonLink
                  to={erpModulePath(target.list[0], target.list[1])}
                  {...(run.mine && canGoOn(run) ? {} : { variant: 'primary' as const })}
                >
                  {`View ${many}`}
                </ButtonLink>
              )}
              {historyLink && (
                <ButtonLink
                  to={`${erpModulePath('operations', 'imports')}?record=${encodeURIComponent(run.id)}`}
                >
                  Import record
                </ButtonLink>
              )}
              {problems.length > 0 && (
                <Btn
                  icon={<DownloadIcon className="size-3.5" />}
                  onClick={() =>
                    downloadCsv(
                      `${run.entity_label || 'Import'} import problems`,
                      ['Line', 'Problem'],
                      problems.map((p) => [p.line, p.message]),
                    )
                  }
                >
                  Problems as CSV
                </Btn>
              )}
              {run.can_undo && (
                <Btn
                  icon={<Undo2Icon className="size-3.5" />}
                  disabled={busy !== null && busy !== 'undoImport'}
                  loading={busy === 'undoImport'}
                  onClick={() => setConfirming('undo')}
                >
                  {run.status === 'rolled_back' ? 'Try the rest again' : 'Undo import'}
                </Btn>
              )}
              {again}
            </span>
          }
        />
      )}
      {!working && (
        <>
          <IssueTable id="rows-left-out" title="Rows left out" issues={problems} />
          <IssueTable id="rows-kept" title="Records that stay" issues={notesOf(run, 'kept')} />
          <IssueTable id="rows-skipped" title="Rows skipped" issues={notesOf(run, 'skipped')} />
        </>
      )}
      <ConfirmDialog
        open={confirming === 'stop'}
        title="Stop this import?"
        body="Rows that are already in stay. You can let it go on later, or undo it."
        confirmLabel="Stop import"
        cancelLabel="Let it run"
        busy={busy !== null}
        onConfirm={() => void move('cancelImport').then(() => setConfirming(null))}
        onClose={() => setConfirming(null)}
      />
      <ConfirmDialog
        open={confirming === 'undo'}
        title="Undo this import?"
        body={`The ${many} it added are removed, and those it changed get their old values back. Any that were used or changed since stay as they are. This cannot be reversed, but you can import the file again.`}
        confirmLabel="Undo import"
        busy={busy !== null}
        onConfirm={() => void move('undoImport').then(() => setConfirming(null))}
        onClose={() => setConfirming(null)}
      />
    </ErpStack>
  );
}
