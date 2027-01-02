import { useCallback, useEffect, useRef, useState } from 'react';
import { LockIcon } from 'lucide-react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { Btn, chromeText, cn, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { ErpSwitch } from '@erp/components/PageKit';
import { currencyDecimals, parseAmount, roundMoney } from '../lib/checkout';
import { breakdownOf, countedTotal, type DenominationCount } from '../lib/denominations';
import { approvalNeedFrom, type ApprovalNeed } from '../lib/approval';
import {
  listOfflineEntries,
  syncOfflineEntries,
  syncSummary,
  type OfflineQueueEntry,
} from '../lib/offlineQueue';
import { closeTill, fetchTillSummary } from '../lib/posApi';
import { evaluatePosSessionClosePolicy } from '../lib/posPolicies';
import { useTillHold } from '../lib/tillHold';
import { invalidateTills } from '../lib/usePos';
import { errorText } from '../lib/errors';
import { plural } from '@/lib/utils/plural';
import { DenominationCounter } from './DenominationCounter';
import { useFieldErrors } from './focusHelpers';
import { refusalReason, SheetForm, tillLabel } from './TillSheetParts';

interface QueuedOffline {
  readonly waiting: number;
  readonly conflicts: number;
}

function sessionUnsynced(entries: readonly OfflineQueueEntry[], sessionId: string): QueuedOffline {
  let waiting = 0;
  let conflicts = 0;
  for (const e of entries) {
    if (e.sessionId !== sessionId) continue;
    if (e.status === 'pending' || e.status === 'syncing') waiting += 1;
    else if (e.status === 'conflict') conflicts += 1;
  }
  return { waiting, conflicts };
}

async function queuedOffline(registerId: string, sessionId: string): Promise<QueuedOffline> {
  if (!registerId) return { waiting: 0, conflicts: 0 };
  const rows = await listOfflineEntries(registerId);
  return sessionUnsynced(rows, sessionId);
}

function unsyncedCloseBlock(queued: QueuedOffline): string | null {
  const { waiting, conflicts } = queued;
  if (waiting > 0) {
    return `${waiting} ${plural(waiting, 'sale or return', 'sales or returns')} saved offline on this till ${waiting === 1 ? 'has' : 'have'} not synced yet. Sync them first, so ${waiting === 1 ? 'it counts' : 'they count'} in this shift.`;
  }
  if (conflicts > 0) {
    return `${conflicts} offline ${plural(conflicts, 'sale or return', 'sales or returns')} of this shift ${conflicts === 1 ? 'was' : 'were'} refused. A supervisor resolves ${conflicts === 1 ? 'it' : 'them'} in the offline queue before the till closes.`;
  }
  return null;
}

/**
 * 2-column centered Close Till cockpit: left column shows expected drawer
 * breakdown, visual variance meter, and notes; right column offers instant
 * total entry or the visual bill & coin `DenominationCounter`.
 */
export function CloseTillSheet({
  session,
  onClosed,
  onClose,
}: {
  readonly session: ErpRecord;
  readonly onClosed?: ((closedSession: ErpRecord) => void) | undefined;
  readonly onClose: () => void;
}) {
  const runtime = useAppRuntime();
  const toast = useToast();
  const holdOf = useTillHold();
  const currency = useErpCurrency();
  const decimals = currencyDecimals(currency);
  const id = typeof session.id === 'string' ? session.id : '';
  const summary = useErpResource(id ? `pos:till-summary:${id}` : null, (signal) =>
    fetchTillSummary(id, signal),
  );
  const [counted, setCounted] = useState('');
  const [byDenomination, setByDenomination] = useState(false);
  const [count, setCount] = useState<DenominationCount>({});
  const [notes, setNotes] = useState('');
  const [recount, setRecount] = useState<boolean | null>(null);
  const [approval, setApproval] = useState<ApprovalNeed | null>(null);
  const [busy, setBusy] = useState(false);
  const closingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const fields = useFieldErrors<'counted'>();
  const registerId = String(session['register_id'] ?? '');
  const [queued, setQueued] = useState<QueuedOffline | null>(null);
  const [queueError, setQueueError] = useState<string | null>(null);
  const [syncing, setSyncing] = useState(false);

  const refreshQueued = useCallback(async (): Promise<QueuedOffline | null> => {
    try {
      const next = await queuedOffline(registerId, id);
      setQueued(next);
      setQueueError(null);
      return next;
    } catch (err) {
      setQueued(null);
      setQueueError(errorText(err, 'Could not read the offline queue on this device.'));
      return null;
    }
  }, [registerId, id]);

  useEffect(() => {
    void refreshQueued();
  }, [refreshQueued]);

  const blocked = queueError
    ? `Could not verify offline queue on this device (${queueError}). Retry before closing.`
    : queued
      ? unsyncedCloseBlock(queued)
      : null;

  const syncQueued = async () => {
    setSyncing(true);
    setError(null);
    try {
      const result = await syncOfflineEntries(registerId, runtime);
      if (result.synced > 0) {
        invalidateTills();
        summary.reload();
      }
      const said = syncSummary(result);
      toast.push(said.message, said.tone);
    } catch (err) {
      setError(errorText(err, 'The offline queue did not sync.'));
    } finally {
      await refreshQueued();
      setSyncing(false);
    }
  };

  const value = byDenomination ? countedTotal(count, currency) : parseAmount(counted, decimals);
  const expected = summary.data?.expectedCash ?? null;
  const difference =
    value !== null && expected !== null ? roundMoney(value - expected, decimals) : null;
  const forColleague = holdOf(session) === 'close';
  const recountConfirmed = recount === true;
  const closePolicy = useErpResource(
    id && value !== null && expected !== null
      ? `pos:session-close-policy:${id}:${value}:${expected}:${recountConfirmed}:${forColleague}`
      : null,
    (signal) =>
      evaluatePosSessionClosePolicy(
        {
          sessionId: id,
          countedCash: value ?? 0,
          expectedCash: expected ?? 0,
          recountConfirmed,
          forced: forColleague,
        },
        signal,
      ),
  );
  const money = (n: number) => formatMoney(n, currency);

  const submit = async (approvalToken?: string) => {
    if (!id || closingRef.current) return;
    if (value === null) return fields.fail('counted', 'Enter the cash you counted in the drawer.');
    closingRef.current = true;
    fields.clear();
    setBusy(true);
    setApproval(null);
    setError(null);
    try {
      const checked = await refreshQueued();
      if (!checked) {
        setError('Could not verify offline queue on this device. Retry before closing.');
        return;
      }
      const block = unsyncedCloseBlock(checked);
      if (block) {
        setError(block);
        return;
      }
      const warning = await closeTill({
        sessionId: id,
        forColleague,
        counted: value,
        approvalToken,
        notes,
        recountConfirmed,
        breakdown: byDenomination ? breakdownOf(count, currency) : undefined,
      });
      invalidateTills();
      if (warning) toast.push(`Till closed. ${warning}`, 'warn');
      else toast.push('Till closed', 'success');
      onClose();
      onClosed?.({
        ...session,
        closing_balance: value,
        ...(expected !== null ? { expected_balance: expected } : {}),
        ...(difference !== null ? { variance: difference } : {}),
        closed_at: new Date().toISOString(),
      });
    } catch (err) {
      const need = approvalNeedFrom(err);
      if (
        need?.action === 'close_session_with_variance' ||
        need?.action === 'force_close_session'
      ) {
        setApproval(need);
      } else if (refusalReason(err) === 'recount_required' && recount === null) {
        setRecount(false);
        setError('Count the drawer again, then confirm the second count to close.');
      } else {
        setError(errorText(err, 'The till did not close.'));
      }
    } finally {
      closingRef.current = false;
      setBusy(false);
    }
  };

  const rows: readonly (readonly [string, string])[] = summary.data
    ? [
        ['Opening cash', money(summary.data.openingBalance)],
        ['Cash sales', summary.data.totalCash === null ? 'Hidden' : money(summary.data.totalCash)],
        ['Paid in', money(summary.data.cashIn)],
        ['Paid out', money(summary.data.cashOut)],
        [
          'Expected in the drawer',
          expected === null ? 'Hidden until the count (blind close)' : money(expected),
        ],
      ]
    : [];

  const variancePct =
    expected !== null && expected > 0 && difference !== null
      ? Math.min(100, Math.round((Math.abs(difference) / expected) * 100))
      : difference !== null && difference !== 0
        ? 100
        : 0;

  return (
    <SheetForm
      onClose={onClose}
      size="xlarge"
      padded={false}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <LockIcon className="size-4" aria-hidden="true" />
        </span>
      }
      approval={
        approval
          ? {
              need: approval,
              session,
              reason: notes,
              money,
              onApproved: (token) => void submit(token),
              onEdit: () => setApproval(null),
            }
          : undefined
      }
      title="Close till"
      subtitle={tillLabel(session)}
      submitLabel="Close till"
      busy={busy}
      dirty={
        counted.trim() !== '' || Object.values(count).some((n) => n > 0) || notes.trim() !== ''
      }
      formRef={fields.formRef}
      onSubmit={() => void submit()}
    >
      <div className="grid grid-cols-1 divide-y divide-edge lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] lg:divide-x lg:divide-y-0">
        <div className="flex flex-col gap-3 bg-panel2/30 p-4">
          {(error ?? summary.error) && <ErpFormError>{error ?? summary.error}</ErpFormError>}
          {blocked && blocked !== error && (
            <div
              role="status"
              className={cn(
                chromeText.xs,
                'flex flex-wrap items-center gap-2 rounded-[var(--radius)] border border-warn/40 bg-warnbg/40 p-2.5 text-warn',
              )}
            >
              <span className="min-w-0 flex-1">{blocked}</span>
              {queueError ? (
                <Btn
                  size="xs"
                  variant="ghost"
                  disabled={syncing || busy}
                  onClick={() => void refreshQueued()}
                >
                  Retry
                </Btn>
              ) : (
                queued &&
                queued.waiting > 0 && (
                  <Btn
                    size="xs"
                    variant="ghost"
                    disabled={syncing || busy}
                    aria-busy={syncing}
                    onClick={() => void syncQueued()}
                  >
                    Sync now
                  </Btn>
                )
              )}
            </div>
          )}

          {rows.length > 0 && (
            <dl
              className={cn(
                chromeText.sm,
                'm-0 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5 rounded-[var(--radius)] border border-edge bg-panel p-3',
              )}
            >
              {rows.map(([label, text]) => (
                <div key={label} className="contents">
                  <dt className="text-ink3">{label}</dt>
                  <dd className="erp-num m-0 font-medium text-ink">{text}</dd>
                </div>
              ))}
            </dl>
          )}

          {difference !== null && (
            <div
              className={cn(
                'flex flex-col gap-1.5 rounded-[var(--radius)] border p-3',
                difference === 0
                  ? 'border-good/40 bg-goodbg/50'
                  : difference < 0
                    ? 'border-bad/40 bg-badbg/50'
                    : 'border-warn/40 bg-warnbg/50',
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <span
                  className={cn(
                    chromeText.sm,
                    'font-semibold tabular-nums',
                    difference === 0 ? 'text-good' : difference < 0 ? 'text-bad' : 'text-warn',
                  )}
                >
                  {difference === 0
                    ? 'The drawer balances.'
                    : `${difference < 0 ? 'Short' : 'Over'} by ${money(Math.abs(difference))}`}
                </span>
                {difference !== 0 && (
                  <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
                    {variancePct}% variance
                  </span>
                )}
              </div>
              <div className="h-1.5 w-full overflow-hidden rounded-full bg-panel2">
                <div
                  className={cn(
                    'h-full rounded-full transition-all duration-200',
                    difference === 0 ? 'bg-good' : difference < 0 ? 'bg-bad' : 'bg-warn',
                  )}
                  style={{ width: difference === 0 ? '100%' : `${Math.max(12, variancePct)}%` }}
                />
              </div>
            </div>
          )}

          {closePolicy.data &&
            (closePolicy.data.requireRecount || closePolicy.data.rejectionReason) && (
              <p
                className={cn(
                  chromeText.xs,
                  'm-0 flex flex-wrap items-center gap-x-2 gap-y-1 text-warn',
                )}
              >
                <span>
                  {closePolicy.data.rejectionReason ||
                    `Close policy (${closePolicy.data.varianceAction || 'recount'}): confirm a second count if prompted.`}
                </span>
                <LogicFlowInlineLink
                  target={{
                    kind: 'rule',
                    id: 'pos.session.close',
                    title: 'Till close policy',
                  }}
                >
                  View rule flow
                </LogicFlowInlineLink>
              </p>
            )}

          <Field dense label="Notes" hint="Say why when the count differs.">
            <TextArea
              placeholder="Two torn bills set aside for the bank."
              rows={2}
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
            />
          </Field>

          {recount !== null && (
            <label className={cn(chromeText.sm, 'flex items-center gap-2 text-ink2')}>
              <input
                type="checkbox"
                checked={recount}
                required
                onChange={(e) => setRecount(e.target.checked)}
              />
              I counted the drawer a second time
            </label>
          )}
        </div>

        <div className="flex flex-col gap-3 p-4">
          <div className="flex items-center justify-between gap-3">
            <ErpSwitch
              checked={byDenomination}
              onChange={setByDenomination}
              label="Count by notes and coins"
              hint="Tap bills & coins or type quantities to auto-sum."
            />
          </div>

          {byDenomination ? (
            <>
              <DenominationCounter currency={currency} count={count} onChange={setCount} />
              <p className={cn(chromeText.sm, 'm-0 font-semibold tabular-nums text-ink')}>
                Counted {money(value ?? 0)}
              </p>
            </>
          ) : (
            <div className="flex flex-col gap-3">
              <Field label="Counted cash" required error={fields.errorOf('counted')}>
                <TextInput
                  inputMode="decimal"
                  autoComplete="off"
                  autoFocus
                  value={counted}
                  required
                  placeholder={formatMoney(0, currency)}
                  onChange={(e) => setCounted(e.target.value)}
                />
              </Field>
              {expected !== null && (
                <div className="flex flex-wrap items-center gap-1.5">
                  <Btn
                    size="xs"
                    variant="ghost"
                    onClick={() => setCounted(expected.toFixed(decimals))}
                  >
                    Match expected ({money(expected)})
                  </Btn>
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </SheetForm>
  );
}
