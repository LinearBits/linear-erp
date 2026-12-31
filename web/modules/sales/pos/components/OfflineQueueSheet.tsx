import { useCallback, useEffect, useRef, useState } from 'react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import {
  AlertTriangleIcon,
  CheckCircle2Icon,
  CloudOffIcon,
  RefreshCwIcon,
  Trash2Icon,
  WifiIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatDateTime, formatMoney, countOf } from '@erp/kit/format';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { focusLanding, focusLost } from '@erp/components/focusRescue';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  listOfflineEntries,
  putOfflineEntry,
  removeOfflineEntry,
  requeueOfflineSale,
  syncOfflineEntries,
  syncSummary,
  kitchenStillOpen,
  syncableCount,
  unsyncedCount,
  type OfflineQueueEntry,
} from '../lib/offlineQueue';
import { discardOfflineSale, resolveOfflineReturn } from '../lib/posResolutionApi';
import { offlineEntryNeed } from '../lib/approval';
import { errorText } from '../lib/errors';
import { useFieldErrors } from './focusHelpers';
import { ManagerApproval } from './ManagerApproval';
import { invalidateSaleReads } from '../lib/saleReads';

const STATUS: Readonly<
  Record<
    OfflineQueueEntry['status'],
    { readonly label: string; readonly tone: 'good' | 'bad' | 'warn' | 'default' }
  >
> = {
  pending: { label: 'Waiting', tone: 'warn' },
  syncing: { label: 'Sending', tone: 'warn' },
  conflict: { label: 'Refused', tone: 'bad' },
  synced: { label: 'Sent', tone: 'good' },
  discarded: { label: 'Discarded', tone: 'default' },
};

/**
 * Inspects, replays, and resolves POS transactions queued in IndexedDB while
 * the terminal was offline. Conflicts are resolved via `discardOfflineSale`
 * or `resolveOfflineReturn` so the shift can close cleanly.
 */
export function OfflineQueueSheet({
  session,
  onClose,
  onCountChange,
}: {
  readonly session: ErpRecord;
  readonly onClose: () => void;
  readonly onCountChange?: ((pendingAndConflict: number) => void) | undefined;
}) {
  const runtime = useAppRuntime();
  const toast = useToast();
  const registerId = String(session['register_id'] ?? '');
  const sessionId = String(session.id ?? '');
  const [entries, setEntries] = useState<readonly OfflineQueueEntry[]>([]);
  const [syncing, setSyncing] = useState(false);
  const syncingRef = useRef(false);
  const [clearing, setClearing] = useState<OfflineQueueEntry | null>(null);
  const [clearingBusy, setClearingBusy] = useState(false);
  const clearingRef = useRef(false);
  const [resolving, setResolving] = useState<OfflineQueueEntry | null>(null);
  const [reason, setReason] = useState('');
  /** What a manager is being asked to allow for the entry in `resolving`. */
  const [asking, setAsking] = useState<'discard' | 'retry' | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [online, setOnline] = useState(() =>
    typeof navigator === 'undefined' ? true : navigator.onLine,
  );
  const fields = useFieldErrors<'reason'>();
  const listRef = useRef<HTMLUListElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  const { guard, prompt } = useUnsavedChanges(resolving !== null && reason.trim() !== '', {
    title: 'Drop this resolution?',
    body: 'The audit reason you typed is not kept.',
  });
  const synced = useRef(false);
  /** A row or the resolution panel left with focus inside it: focus the list instead. */
  const refocus = () =>
    window.requestAnimationFrame(() => {
      const target = listRef.current ?? bodyRef.current;
      if (target) focusLanding(target);
    });

  useEffect(() => {
    if (syncing || !synced.current) return;
    synced.current = false;
    const active = document.activeElement;
    const stranded = focusLost() || (active instanceof HTMLButtonElement && active.disabled);
    const target = listRef.current ?? bodyRef.current;
    if (stranded && target) focusLanding(target);
  }, [syncing]);

  const reload = useCallback(async () => {
    const list = await listOfflineEntries(registerId || undefined);
    setEntries(list);
    onCountChange?.(unsyncedCount(list));
  }, [registerId, onCountChange]);

  useEffect(() => {
    void reload().catch((err: unknown) =>
      setError(errorText(err, 'Could not read the offline sales.')),
    );
  }, [reload]);

  // Waiting entries also sync in the background while this sheet is open.
  useEffect(() => {
    const timer = window.setInterval(() => void reload().catch(() => undefined), 2_000);
    return () => window.clearInterval(timer);
  }, [reload]);

  useEffect(() => {
    const onOnline = () => setOnline(true);
    const onOffline = () => setOnline(false);
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);
    return () => {
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
    };
  }, []);

  const runSync = async () => {
    setError(null);
    try {
      const res = await syncOfflineEntries(registerId || undefined, runtime);
      await reload();
      if (res.synced > 0) {
        invalidateSaleReads();
      }
      if (res.synced > 0 || res.kitchenClosed || res.kitchenRefused) {
        invalidateErpResources('pos:kds:');
        invalidateErpResources('pos:hospitality-floor');
      }
      const summary = syncSummary(res);
      toast.push(summary.message, summary.tone);
      synced.current = true;
    } catch (err) {
      setError(errorText(err, 'Could not send the offline sales.'));
    }
  };

  const syncAll = async () => {
    if (syncingRef.current) return;
    syncingRef.current = true;
    setSyncing(true);
    try {
      await runSync();
    } finally {
      syncingRef.current = false;
      setSyncing(false);
    }
  };

  /** Sends a refused sale again with its own idempotency key; it cannot book twice. */
  const sendAgain = async (entry: OfflineQueueEntry) => {
    if (syncingRef.current) return;
    syncingRef.current = true;
    setSyncing(true);
    setError(null);
    try {
      try {
        await requeueOfflineSale(entry.id);
      } catch (err) {
        setError(errorText(err, 'Could not send this sale again.'));
        await reload();
        return;
      }
      await runSync();
    } finally {
      syncingRef.current = false;
      setSyncing(false);
    }
  };

  const confirmClear = async () => {
    if (!clearing || clearingRef.current) return;
    clearingRef.current = true;
    setClearingBusy(true);
    setError(null);
    try {
      await removeOfflineEntry(clearing.id);
      await reload();
      setClearing(null);
      refocus();
    } catch (err) {
      setError(errorText(err, 'Could not remove this offline record.'));
      setClearing(null);
    } finally {
      clearingRef.current = false;
      setClearingBusy(false);
    }
  };

  const askManager = (action: 'discard' | 'retry') => {
    if (!reason.trim()) return fields.fail('reason', 'Enter a reason for the audit trail.');
    fields.clear();
    setError(null);
    setAsking(action);
  };

  const resolveConflict = async (
    entry: OfflineQueueEntry,
    action: 'discard' | 'retry',
    approvalToken: string,
  ) => {
    setAsking(null);
    setSyncing(true);
    setError(null);
    try {
      if (entry.kind === 'sale') {
        const res = await discardOfflineSale({
          idempotencyKey: entry.idempotencyKey,
          approvalToken,
          amount: entry.amount,
          reason,
          registerId: entry.registerId || registerId,
          sessionId: entry.sessionId || sessionId,
        });
        await putOfflineEntry({
          ...entry,
          status: res.status === 'already_synced' ? 'synced' : 'discarded',
          syncedRecordId: res.saleId,
          syncedNumber: res.saleNumber,
          lastError: undefined,
        });
        toast.push(
          res.status === 'already_synced'
            ? 'Sale was already booked on the server'
            : 'Offline sale discarded',
          'success',
        );
      } else {
        const res = await resolveOfflineReturn({
          action,
          idempotencyKey: entry.idempotencyKey,
          approvalToken,
          reason,
          amount: entry.amount,
          saleId: entry.saleId,
          registerId: entry.registerId || registerId,
          sessionId: entry.sessionId || sessionId,
        });
        await putOfflineEntry({
          ...entry,
          status:
            res.status === 'already_synced'
              ? 'synced'
              : res.status === 'retry_approved'
                ? 'pending'
                : 'discarded',
          syncedRecordId: res.returnId,
          syncedNumber: res.returnNumber,
          lastError: undefined,
        });
        toast.push(
          res.status === 'retry_approved'
            ? 'Return approved for retry'
            : res.status === 'already_synced'
              ? 'Return was already synced'
              : 'Offline return discarded',
          'success',
        );
      }
      setResolving(null);
      setReason('');
      await reload();
      refocus();
    } catch (err) {
      setError(errorText(err, 'Could not resolve this offline entry.'));
    } finally {
      setSyncing(false);
    }
  };

  const pendingCount = syncableCount(entries);

  return (
    <Sheet
      open
      onClose={() => guard(onClose)}
      title="Offline sales"
      subtitle="Sales and refunds taken without a connection. They are sent by themselves once it is back."
      footer={
        <>
          <Btn variant="quiet" onClick={() => guard(onClose)}>
            Close
          </Btn>
          <Btn
            variant="primary"
            icon={<RefreshCwIcon className="size-3.5" />}
            loading={syncing}
            disabled={pendingCount === 0}
            onClick={() => void syncAll()}
          >
            {syncing
              ? 'Sending…'
              : pendingCount > 0
                ? `Send now (${formatCount(pendingCount)})`
                : 'All sent'}
          </Btn>
        </>
      }
    >
      <div ref={bodyRef} tabIndex={-1} className="flex flex-col gap-3 outline-none">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2">
          <span className={cn(chromeText.sm, 'flex items-center gap-2 text-ink')}>
            {online ? (
              <WifiIcon className="size-4 text-good" aria-hidden="true" />
            ) : (
              <CloudOffIcon className="size-4 text-warn" aria-hidden="true" />
            )}
            {online ? 'Connected' : 'No connection: kept on this device'}
          </span>
          <Chip tone={pendingCount > 0 ? 'warn' : 'good'} icon={null}>
            {pendingCount > 0 ? `${formatCount(pendingCount)} waiting` : 'All sent'}
          </Chip>
        </div>
        {error && <ErpFormError>{error}</ErpFormError>}
        {entries.length === 0 ? (
          <EmptyState
            className="py-8"
            icon={<CheckCircle2Icon />}
            title="Nothing was taken offline"
            hint="If the connection drops during a sale or a refund, the till keeps it here and sends it once, when the connection is back."
          />
        ) : (
          <ul
            ref={listRef}
            tabIndex={-1}
            aria-label="Offline sales"
            className="flex flex-col gap-2 outline-none"
          >
            {entries.map((entry) => (
              <li
                key={entry.id}
                className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className={cn(chromeText.sm, 'font-medium text-ink')}>
                    {entry.kind === 'sale' ? 'Sale' : 'Return'} · {entry.summary}
                  </span>
                  <Chip tone={STATUS[entry.status].tone} icon={null}>
                    {STATUS[entry.status].label}
                  </Chip>
                </div>
                <div className={cn(chromeText.xs, 'flex flex-wrap gap-x-3 text-ink3 tabular-nums')}>
                  <span>{formatMoney(entry.amount, entry.currency || undefined)}</span>
                  {entry.syncedNumber && <span>{entry.syncedNumber}</span>}
                  {entry.attempts > 1 && entry.status !== 'synced' && (
                    <span>{`Tried ${countOf(entry.attempts, 'time')}`}</span>
                  )}
                  <span>
                    {formatDateTime(entry.createdAt) ? <Timestamp value={entry.createdAt} /> : '—'}
                  </span>
                </div>
                {entry.lastError && (online || entry.status !== 'pending') && (
                  <p className={cn(chromeText.xs, 'flex items-start gap-1.5 text-bad')}>
                    <AlertTriangleIcon className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
                    {entry.lastError}
                  </p>
                )}
                <div className="flex flex-wrap gap-2">
                  {entry.status === 'conflict' && entry.kind === 'sale' && (
                    <Btn
                      size="xs"
                      variant="ghost"
                      icon={<RefreshCwIcon className="size-3" />}
                      disabled={syncing || resolving !== null}
                      onClick={() => void sendAgain(entry)}
                    >
                      Send again
                    </Btn>
                  )}
                  {entry.status === 'conflict' && (
                    <Btn
                      size="xs"
                      variant="danger"
                      disabled={syncing || resolving !== null}
                      onClick={() =>
                        guard(() => {
                          setResolving(entry);
                          setReason('');
                          setAsking(null);
                          fields.clear();
                        })
                      }
                    >
                      Resolve conflict
                    </Btn>
                  )}
                  {kitchenStillOpen(entry) && (
                    <p className={cn(chromeText.xs, 'me-auto text-warn')}>
                      Booked. Its kitchen tickets are still open: sync again to close them.
                    </p>
                  )}
                  {(entry.status === 'synced' || entry.status === 'discarded') &&
                    !kitchenStillOpen(entry) && (
                      <Btn
                        size="xs"
                        variant="quiet"
                        icon={<Trash2Icon className="size-3" />}
                        disabled={syncing || clearingBusy}
                        onClick={() => setClearing(entry)}
                      >
                        Clear from list
                      </Btn>
                    )}
                </div>
              </li>
            ))}
          </ul>
        )}
        {resolving && (
          <form
            ref={fields.formRef}
            noValidate
            className="flex flex-col gap-2.5 rounded-[var(--radius)] border border-bad/40 bg-badbg/30 p-3"
            onSubmit={(e) => e.preventDefault()}
          >
            <p className={cn(chromeText.sm, 'font-medium text-ink')}>
              Supervisor resolution · {resolving.summary}
            </p>
            {resolving.kind === 'return' && (
              <p className={cn(chromeText.xs, 'text-ink2')}>
                The customer was already refunded at the till. Discarding records nothing for that
                money: if it was paid in cash, the drawer comes up{' '}
                {formatMoney(resolving.amount, resolving.currency || undefined)} short at the close.
              </p>
            )}
            <Field label="Audit reason" required error={fields.errorOf('reason')}>
              <TextInput
                autoFocus
                value={reason}
                placeholder="e.g. Price changed while offline; re-rung on new receipt"
                readOnly={asking !== null}
                onChange={(e) => setReason(e.target.value)}
              />
            </Field>
            <div className="flex flex-wrap justify-end gap-2">
              <Btn
                variant="quiet"
                onClick={() =>
                  guard(() => {
                    setResolving(null);
                    setAsking(null);
                    fields.clear();
                    refocus();
                  })
                }
                disabled={syncing}
              >
                Cancel
              </Btn>
              {resolving.kind === 'return' && (
                <Btn
                  variant="ghost"
                  disabled={syncing || asking !== null}
                  onClick={() => askManager('retry')}
                >
                  Approve retry
                </Btn>
              )}
              <Btn
                variant="danger"
                loading={syncing}
                disabled={asking !== null}
                onClick={() => askManager('discard')}
              >
                Discard entry
              </Btn>
            </div>
          </form>
        )}
        {resolving && asking && (
          <ManagerApproval
            key={asking}
            need={offlineEntryNeed(resolving)}
            session={session}
            reason={`${reason.trim()} · ${resolving.summary}`}
            money={(n) => formatMoney(n, resolving.currency || undefined)}
            onApproved={(token) => void resolveConflict(resolving, asking, token)}
          />
        )}
      </div>
      {prompt}
      <ConfirmDialog
        open={clearing !== null}
        title="Clear offline record from this device?"
        body={
          clearing
            ? `This removes the local record for "${clearing.summary}". It remains on the server if it was already sent or discarded.`
            : ''
        }
        confirmLabel="Clear from list"
        tone="danger"
        busy={clearingBusy}
        onClose={() => {
          if (!clearingRef.current) setClearing(null);
        }}
        onConfirm={() => void confirmClear()}
      />
    </Sheet>
  );
}
