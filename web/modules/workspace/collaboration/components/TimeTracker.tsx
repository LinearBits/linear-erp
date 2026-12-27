import { useEffect, useState, type FormEvent } from 'react';
import { ClockIcon, PlayIcon, PlusIcon, SquareIcon, Trash2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { createEntity, deleteEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { StatusDot } from '@erp/components/StatusDot';
import { Timestamp } from '@erp/components/Timestamp';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { countOf, formatCount } from '@erp/kit/format';
import { errorText, recordId, text } from '../lib/records';
import { accountLocalKey } from '@/lib/persistence/moduleState';

function formatElapsed(seconds: number): string {
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

const TIMER_PREFIX = 'erp.tasks.timer.v1:';

/** When the timer of this task was started in this browser, or null. */
function readTimer(key: string): number | null {
  try {
    const since = Number(window.localStorage.getItem(key));
    return Number.isFinite(since) && since > 0 && since <= Date.now() ? since : null;
  } catch {
    return null;
  }
}

/** Kept outside the page, so another tab of the sheet, a reload or a closed browser keeps it running. */
function keepTimer(key: string, since: number | null): void {
  try {
    if (since === null) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, String(since));
  } catch {
    // Storage unavailable (private mode): the timer runs while this stays open.
  }
}

function hoursOf(row: ErpRecord): number {
  const raw = row['hours'];
  const n = typeof raw === 'number' ? raw : typeof raw === 'string' ? Number(raw) : NaN;
  return Number.isFinite(n) ? n : 0;
}

/**
 * Per-task TimeLog tracker with live stopwatch and manual hour entry
 * (ported from archived linear-erp `TimeTracker.tsx`). Persists to `TimeLog`.
 */
export function TimeTracker({ taskId }: { readonly taskId: string }) {
  const can = useErpCan();
  const toast = useToast();
  const canCreate = can('timelogs:create') || can('tasks:edit');
  const canDelete = can('timelogs:delete');

  const [hours, setHours] = useState('');
  const [description, setDescription] = useState('');
  const [logDate, setLogDate] = useState(() => localIsoDay());
  const [saving, setSaving] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const timerKey = accountLocalKey(`${TIMER_PREFIX}${taskId}`);
  const [runningSince, setRunningSince] = useState<number | null>(() => readTimer(timerKey));
  const [elapsedSec, setElapsedSec] = useState(() =>
    runningSince === null ? 0 : Math.max(1, Math.floor((Date.now() - runningSince) / 1000)),
  );

  useEffect(() => {
    if (runningSince === null) return undefined;
    const tick = window.setInterval(() => {
      setElapsedSec(Math.max(1, Math.floor((Date.now() - runningSince) / 1000)));
    }, 1000);
    return () => window.clearInterval(tick);
  }, [runningSince]);

  const enabled = useErpBootstrap().data?.enabledModules;
  const hrOn = !enabled || enabled.size === 0 || enabled.has('hr');
  const logs = useErpResource(hrOn ? `entity:TimeLog:task:${taskId}` : null, (signal) =>
    listEntities('TimeLog', {
      size: 100,
      sort: '-log_date',
      filter: { task_id: taskId },
      fields: ['id', 'hours', 'description', 'log_date', 'user_name', 'created_at'],
      signal,
    }),
  );

  const rows: readonly ErpRecord[] = logs.data?.items ?? [];
  const totalHours = rows.reduce((sum, row) => sum + hoursOf(row), 0);

  const stopTimer = () => {
    if (runningSince === null) return;
    const secs = Math.max(60, Math.floor((Date.now() - runningSince) / 1000));
    const computedHours = Math.max(0.25, Math.round((secs / 3600) * 4) / 4);
    setHours(String(computedHours));
    setRunningSince(null);
    keepTimer(timerKey, null);
    setElapsedSec(0);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const numeric = Number(hours);
    if (!Number.isFinite(numeric) || numeric <= 0 || saving || !canCreate) return;
    setSaving(true);
    try {
      await createEntity('TimeLog', {
        task_id: taskId,
        hours: numeric,
        description: description.trim() || undefined,
        log_date: logDate ? `${logDate}T12:00:00Z` : undefined,
      });
      setHours('');
      setDescription('');
      invalidateErpResources('entity:TimeLog:');
      invalidateErpResources('entity:Task:');
      logs.reload();
      toast.push(`Logged ${numeric}h`, 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not log time.'), 'error');
    } finally {
      setSaving(false);
    }
  };

  const remove = async (row: ErpRecord) => {
    const id = recordId(row);
    if (!id || !canDelete || busyId !== null) return;
    setBusyId(id);
    try {
      await deleteEntity('TimeLog', id);
      invalidateErpResources('entity:TimeLog:');
      logs.reload();
      toast.push('Time entry removed', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not remove time entry.'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/50 px-3 py-2">
        <span
          className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink2')}
        >
          <ClockIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          <span>
            {logs.data && logs.data.total > rows.length
              ? `Logged in the newest ${formatCount(rows.length)} of ${countOf(logs.data.total, 'entry', 'entries')}`
              : 'Total logged'}
          </span>
          <strong className="font-semibold text-ink tabular-nums">
            {totalHours.toFixed(2).replace(/\.00$/, '')}h
          </strong>
        </span>
        {canCreate && (
          <div className="flex items-center gap-2">
            {runningSince !== null && (
              <span
                className={cn(
                  chromeText.xs,
                  'inline-flex items-center gap-1.5 font-mono font-semibold text-[var(--eh-ink)] tabular-nums',
                )}
              >
                <StatusDot tone="good" size="sm" pulse label="Timer running" />
                {formatElapsed(elapsedSec)}
              </span>
            )}
            {runningSince === null ? (
              <Btn
                size="xs"
                variant="ghost"
                icon={<PlayIcon className="size-3" />}
                onClick={() => {
                  setElapsedSec(0);
                  const since = Date.now();
                  setRunningSince(since);
                  keepTimer(timerKey, since);
                }}
              >
                Start timer
              </Btn>
            ) : (
              <Btn
                size="xs"
                variant="danger"
                icon={<SquareIcon className="size-3" />}
                onClick={stopTimer}
              >
                Stop & fill
              </Btn>
            )}
          </div>
        )}
      </div>

      {canCreate && (
        <form
          onSubmit={(e) => void submit(e)}
          className="grid gap-2 rounded-[var(--radius)] border border-edge bg-panel p-2.5 sm:grid-cols-[5.5rem_8.5rem_1fr_auto] sm:items-end"
        >
          <Field label="Hours" dense required>
            <TextInput
              type="number"
              min="0.25"
              step="0.25"
              placeholder="1.5"
              value={hours}
              onChange={(e) => setHours(e.target.value)}
            />
          </Field>
          <Field label="Date" dense>
            <TextInput type="date" value={logDate} onChange={(e) => setLogDate(e.target.value)} />
          </Field>
          <Field label="Note" dense>
            <TextInput
              placeholder="What did you work on?"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </Field>
          <Btn
            type="submit"
            size="sm"
            variant="primary"
            loading={saving}
            disabled={!hours || Number(hours) <= 0}
            icon={<PlusIcon className="size-3.5" />}
          >
            Log
          </Btn>
        </form>
      )}

      {logs.data && logs.lastError && (
        <LoadFailed
          quiet
          what="the latest time logs"
          error={logs.lastError}
          onRetry={logs.reload}
        />
      )}
      {logs.loading && !logs.data ? (
        <div className="flex flex-col gap-1.5" aria-busy="true">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : logs.error && !logs.data ? (
        <LoadFailed what="the time logs" error={logs.error} onRetry={logs.reload} />
      ) : rows.length === 0 ? (
        <p className={cn(chromeText.sm, 'py-4 text-center text-ink3')}>
          No time logged on this task yet.
        </p>
      ) : (
        <ul
          aria-label="Time logs"
          className="divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel"
        >
          {rows.map((row) => {
            const id = recordId(row);
            const h = hoursOf(row);
            const note = text(row, 'description');
            const who = text(row, 'user_name');
            const when = text(row, 'log_date') || text(row, 'created_at');
            return (
              <li key={id} className="flex items-center justify-between gap-2 px-3 py-2">
                <div className="min-w-0 flex-1">
                  <p className={cn(chromeText.sm, 'font-medium text-ink')}>
                    <span className="font-semibold tabular-nums">{h}h</span>
                    {note && <span className="ms-2 text-ink2">{note}</span>}
                  </p>
                  <p className={cn(chromeText.xs, 'text-ink3')}>
                    {who && <span>{who} · </span>}
                    {when && <Timestamp value={when} show="date" />}
                  </p>
                </div>
                {canDelete && (
                  <button
                    tabIndex={busyId === id ? -1 : 0}
                    type="button"
                    disabled={busyId === id}
                    aria-label="Remove time entry"
                    onClick={() => void remove(row)}
                    className={cn(
                      focusRing,
                      'grid size-6 shrink-0 place-items-center rounded text-ink3 hover:bg-badbg hover:text-bad disabled:opacity-50',
                    )}
                  >
                    <Trash2Icon aria-hidden="true" className="size-3.5" />
                  </button>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
