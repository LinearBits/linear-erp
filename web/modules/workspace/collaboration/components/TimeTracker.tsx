import { useEffect, useState, type FormEvent } from 'react';
import { ClockIcon, PauseIcon, PlayIcon, PlusIcon, SquareIcon, Trash2Icon } from 'lucide-react';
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
import { isoDayOf, localDayOf, localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { createEntity, deleteEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { StatusDot } from '@erp/components/StatusDot';
import { Timestamp } from '@erp/components/Timestamp';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ConfirmDialog } from '@erp/components/Sheet';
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

type Timer = { readonly since: number } | { readonly pausedMs: number };

function elapsed(timer: Timer | null): number {
  if (!timer) return 0;
  return 'since' in timer ? Math.max(0, Date.now() - timer.since) : timer.pausedMs;
}

/** Running timers keep the original timestamp format. Paused timers store elapsed milliseconds. */
function readTimer(key: string): Timer | null {
  try {
    const raw = window.localStorage.getItem(key);
    if (raw?.startsWith('paused:')) {
      const pausedMs = Number(raw.slice(7));
      return Number.isSafeInteger(pausedMs) && pausedMs >= 0 ? { pausedMs } : null;
    }
    const since = Number(raw);
    return Number.isFinite(since) && since > 0 && since <= Date.now() ? { since } : null;
  } catch {
    return null;
  }
}

/** Kept outside the page, so another tab of the sheet, a reload or a closed browser keeps it running. */
function keepTimer(key: string, timer: Timer | null): void {
  try {
    if (timer === null) window.localStorage.removeItem(key);
    else
      window.localStorage.setItem(
        key,
        'since' in timer ? String(timer.since) : `paused:${timer.pausedMs}`,
      );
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
  const [pendingDelete, setPendingDelete] = useState<ErpRecord | null>(null);
  const [filterDate, setFilterDate] = useState('');
  const timerKey = accountLocalKey(`${TIMER_PREFIX}${taskId}`);
  const [timer, setTimer] = useState(() => readTimer(timerKey));
  const [elapsedSec, setElapsedSec] = useState(() => Math.floor(elapsed(timer) / 1000));
  const running = timer !== null && 'since' in timer;
  const changeTimer = (next: Timer | null) => {
    setTimer(next);
    setElapsedSec(Math.floor(elapsed(next) / 1000));
    keepTimer(timerKey, next);
  };

  useEffect(() => {
    const sync = (event: StorageEvent) => {
      if (event.key === timerKey || event.key === null) {
        const next = readTimer(timerKey);
        setTimer(next);
        setElapsedSec(Math.floor(elapsed(next) / 1000));
      }
    };
    window.addEventListener('storage', sync);
    return () => window.removeEventListener('storage', sync);
  }, [timerKey]);

  useEffect(() => {
    if (!running) return undefined;
    const tick = window.setInterval(() => setElapsedSec(Math.floor(elapsed(timer) / 1000)), 1000);
    return () => window.clearInterval(tick);
  }, [timer, running]);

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
  const visible = filterDate
    ? rows.filter(
        (row) => (isoDayOf(row['log_date']) ?? localDayOf(row['created_at'])) === filterDate,
      )
    : rows;
  const totalHours = visible.reduce((sum, row) => sum + hoursOf(row), 0);
  const numeric = Number(hours);
  const validHours = numeric > 0 && numeric <= 999999.99 && numeric === Number(numeric.toFixed(2));

  const stopTimer = () => {
    if (!timer) return;
    const secs = Math.floor(elapsed(timer) / 1000);
    const computedHours = Math.max(0.25, Math.round((secs / 3600) * 4) / 4);
    setHours(String(Number((computedHours + (validHours ? numeric : 0)).toFixed(2))));
    changeTimer(null);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!validHours || saving || !canCreate || !hrOn) return;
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
    if (!id || !canDelete || busyId !== null || !hrOn) return;
    setBusyId(id);
    try {
      await deleteEntity('TimeLog', id);
      setPendingDelete(null);
      invalidateErpResources('entity:TimeLog:');
      invalidateErpResources('entity:Task:');
      logs.reload();
      toast.push('Time entry removed', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not remove time entry.'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  if (!hrOn)
    return <p className={cn(chromeText.sm, 'text-ink2')}>Time logs require the HR module.</p>;
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/50 px-3 py-2">
        <span
          className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink2')}
        >
          <ClockIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          <span>
            {filterDate
              ? 'Loaded entries on selected date'
              : logs.data && logs.data.total > rows.length
                ? `Logged in the newest ${formatCount(rows.length)} of ${countOf(logs.data.total, 'entry', 'entries')}`
                : 'Total logged'}
          </span>
          <strong className="font-semibold text-ink tabular-nums">
            {totalHours.toFixed(2).replace(/\.00$/, '')}h
          </strong>
        </span>
        {canCreate && (
          <div className="flex items-center gap-2">
            {timer && (
              <span
                className={cn(
                  chromeText.xs,
                  'inline-flex items-center gap-1.5 font-mono font-semibold text-[var(--eh-ink)] tabular-nums',
                )}
              >
                <StatusDot
                  tone={running ? 'good' : 'warn'}
                  size="sm"
                  pulse={running}
                  label={running ? 'Timer running' : 'Timer paused'}
                />
                {formatElapsed(elapsedSec)}
              </span>
            )}
            {running ? (
              <Btn
                size="xs"
                variant="ghost"
                icon={<PauseIcon className="size-3" />}
                onClick={() => changeTimer({ pausedMs: elapsed(timer) })}
              >
                Pause
              </Btn>
            ) : (
              <Btn
                size="xs"
                variant="ghost"
                icon={<PlayIcon className="size-3" />}
                onClick={() => changeTimer({ since: Date.now() - elapsed(timer) })}
              >
                {timer ? 'Resume' : 'Start timer'}
              </Btn>
            )}
            {timer && (
              <Btn
                size="xs"
                variant="danger"
                icon={<SquareIcon className="size-3" />}
                disabled={saving || Boolean(hours && !validHours)}
                onClick={stopTimer}
              >
                {hours ? 'Stop & add' : 'Stop & fill'}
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
          <Field
            label="Hours"
            dense
            required
            error={
              hours && !validHours ? 'Enter positive hours with up to two decimals.' : undefined
            }
          >
            <TextInput
              type="number"
              min="0.01"
              max="999999.99"
              step="any"
              readOnly={saving}
              placeholder="1.5"
              value={hours}
              onChange={(e) => setHours(e.target.value)}
            />
          </Field>
          <Field label="Date" dense>
            <TextInput
              type="date"
              readOnly={saving}
              value={logDate}
              onChange={(e) => setLogDate(e.target.value)}
            />
          </Field>
          <Field label="Note" dense>
            <TextInput
              placeholder="What did you work on?"
              readOnly={saving}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </Field>
          <Btn
            type="submit"
            size="sm"
            variant="primary"
            loading={saving}
            disabled={!validHours}
            icon={<PlusIcon className="size-3.5" />}
          >
            Log
          </Btn>
          <div
            className="flex flex-wrap items-center gap-1 sm:col-span-full"
            role="group"
            aria-label="Add time"
          >
            {[
              { label: '+15 min', value: 0.25 },
              { label: '+30 min', value: 0.5 },
              { label: '+1 hour', value: 1 },
            ].map(({ label, value }) => (
              <Btn
                key={label}
                size="xs"
                type="button"
                variant="quiet"
                disabled={saving || Boolean(hours && !validHours)}
                onClick={() => setHours(String(Number((numeric + value).toFixed(2))))}
              >
                {label}
              </Btn>
            ))}
          </div>
        </form>
      )}

      {rows.length > 0 && (
        <div className="flex items-end gap-2">
          <Field label="Entries on" dense>
            <TextInput
              type="date"
              value={filterDate}
              onChange={(event) => setFilterDate(event.target.value)}
            />
          </Field>
          {filterDate && (
            <Btn size="xs" variant="quiet" onClick={() => setFilterDate('')}>
              All dates
            </Btn>
          )}
        </div>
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
      ) : visible.length === 0 ? (
        <p className={cn(chromeText.sm, 'py-4 text-center text-ink3')}>
          {filterDate ? 'No entries on this date.' : 'No time logged on this task yet.'}
        </p>
      ) : (
        <ul
          aria-label="Time logs"
          className="divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel"
        >
          {visible.map((row) => {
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
                    tabIndex={busyId !== null ? -1 : 0}
                    type="button"
                    disabled={busyId !== null}
                    aria-label="Remove time entry"
                    onClick={() => setPendingDelete(row)}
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
      <ConfirmDialog
        open={pendingDelete !== null && canDelete}
        title="Remove this time entry?"
        body={
          pendingDelete
            ? `${hoursOf(pendingDelete)}h · ${text(pendingDelete, 'description') || text(pendingDelete, 'log_date')}`
            : ''
        }
        confirmLabel="Remove"
        busy={busyId !== null}
        onConfirm={() => {
          if (pendingDelete) void remove(pendingDelete);
        }}
        onClose={() => setPendingDelete(null)}
      />
    </div>
  );
}
