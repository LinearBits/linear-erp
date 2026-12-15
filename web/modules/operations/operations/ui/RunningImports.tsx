import { useEffect, useRef, useState } from 'react';
import { Btn, chromeText, cn, ConfirmDialog, Meter, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatPercent } from '@erp/kit/format';
import { updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { importPercent, isStale, recordNumber, recordText } from '../lib/importMonitor';
import { ImportStatus, PanelEmpty, PanelLink, PanelSkeleton } from './PanelParts';

/**
 * What a screen reader hears when imports start or finish: only a change in how
 * many run is said, not every progress tick of the poll.
 */
function useCountChange(count: number | null): string {
  const [said, setSaid] = useState('');
  const last = useRef<number | null>(null);
  useEffect(() => {
    if (count === null) {
      setSaid('');
      return;
    }
    if (last.current !== null && last.current !== count) {
      setSaid(
        count === 0 ? 'No import is running now.' : `${countOf(count, 'import')} running now.`,
      );
    }
    last.current = count;
  }, [count]);
  return said;
}

/**
 * Imports still running, each with its progress bar, row and batch counts,
 * and (once it has not moved for 15 minutes) a way to mark it cancelled.
 */
export function RunningImports({
  running,
  loading,
  error,
  onRetry,
}: {
  readonly running: readonly ErpRecord[];
  readonly loading: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [busyId, setBusyId] = useState<string | null>(null);
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const canCancel = can('importhistory:edit');
  const announcement = useCountChange(loading || error !== null ? null : running.length);
  const rootRef = useRef<HTMLDivElement>(null);
  const rescueAfterCancel = useFocusRescue(rootRef, {
    fallback: () =>
      rootRef.current?.querySelector<HTMLElement>('ul, a[href], button:not([disabled])'),
  });

  const cancel = async (record: ErpRecord) => {
    const id = typeof record.id === 'string' ? record.id : '';
    if (!id) return;
    setBusyId(id);
    try {
      await updateEntity('ImportHistory', id, {
        status: 'cancelled',
        completed_at: new Date().toISOString(),
      });
      invalidateErpResources('entity:ImportHistory:');
      rescueAfterCancel();
      toast.push('Import marked cancelled', 'success');
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'Could not cancel it.',
        'error',
      );
    } finally {
      setBusyId(null);
      setConfirmId(null);
    }
  };

  const confirming =
    running.find((r) => confirmId !== null && String(r.id ?? '') === confirmId && isStale(r)) ??
    null;
  const confirmingName = confirming ? recordText(confirming, 'file_name') || 'this import' : '';

  return (
    <>
      <p role="status" className="sr-only">
        {announcement}
      </p>
      <div ref={rootRef}>
        {error ? (
          <LoadFailed
            title="The running imports could not load"
            error={error}
            onRetry={onRetry}
            bare
          />
        ) : loading ? (
          <PanelSkeleton label="Loading running imports" rows={2} />
        ) : running.length === 0 ? (
          <PanelEmpty>
            {'No import is running. '}
            <PanelLink to={erpModulePath('operations', 'import-wizard')}>Import a file</PanelLink>
          </PanelEmpty>
        ) : (
          <ul aria-label="Running imports" tabIndex={-1} className="divide-y divide-edge">
            {running.map((record) => {
              const percent = importPercent(record);
              const stale = isStale(record);
              const id = String(record.id ?? '');
              const failed = recordNumber(record, 'failed_records');
              const batches = recordNumber(record, 'total_batches');
              return (
                <li
                  key={id}
                  className="flex flex-col gap-1.5 px-[var(--erp-panel-pad,0.75rem)] py-2.5"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span className={cn(chromeText.sm, 'min-w-0 truncate font-medium text-ink')}>
                      {recordText(record, 'file_name') || 'Import'}
                    </span>
                    <span className={cn(chromeText.xs, 'text-ink3')}>
                      {recordText(record, 'entity_label')}
                    </span>
                    <ImportStatus record={record} />
                    <span className={cn(chromeText.xs, 'erp-num ms-auto text-ink2')}>
                      {formatPercent(percent, 0)}
                    </span>
                  </div>
                  <Meter
                    value={percent}
                    max={100}
                    tone={stale ? 'warn' : 'accent'}
                    height={6}
                    label={`${formatPercent(percent, 0)} imported`}
                  />
                  <p
                    className={cn(
                      chromeText.xs,
                      'flex flex-wrap items-center gap-x-3 gap-y-1 text-ink3 tabular-nums',
                    )}
                  >
                    <span>{`${formatCount(recordNumber(record, 'processed_records'))} of ${countOf(recordNumber(record, 'total_records'), 'row')}`}</span>
                    {batches > 0 && (
                      <span>{`Batch ${formatCount(recordNumber(record, 'current_batch'))} of ${formatCount(batches)}`}</span>
                    )}
                    <span>{`${formatCount(failed)} left out`}</span>
                    {stale && <span className="text-warn">No progress for 15 minutes</span>}
                    {stale && canCancel && (
                      <Btn
                        size="xs"
                        variant="danger"
                        data-print="hide"
                        loading={busyId === id}
                        onClick={() => setConfirmId(id)}
                      >
                        Mark cancelled
                      </Btn>
                    )}
                  </p>
                </li>
              );
            })}
          </ul>
        )}
      </div>
      <ConfirmDialog
        open={confirming !== null}
        title={`Mark ${confirmingName} cancelled?`}
        body="It stops counting as running. Rows it already brought in stay imported."
        confirmLabel="Mark cancelled"
        cancelLabel="Leave it running"
        busy={busyId !== null}
        onConfirm={() => {
          if (confirming) void cancel(confirming);
        }}
        onClose={() => setConfirmId(null)}
      />
    </>
  );
}
