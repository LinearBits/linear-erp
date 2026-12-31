import { useCallback, useEffect, useRef, useState } from 'react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSwitch } from '@erp/components/PageKit';
import { currencyDecimals, parseAmount, roundMoney } from '../lib/checkout';
import {
  breakdownOf,
  countedTotal,
  denominationKey,
  denominationsFor,
  type DenominationCount,
} from '../lib/denominations';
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
import { useFieldErrors } from './focusHelpers';
import { refusalReason, SheetForm, tillLabel } from './TillSheetParts';

/**
 * One row per note and coin: how many are in the drawer, and what they come
 * to. Enter moves on to the next count instead of closing the till.
 */
function DenominationGrid({
  currency,
  count,
  onChange,
}: {
  readonly currency: string | undefined;
  readonly count: DenominationCount;
  readonly onChange: (count: DenominationCount) => void;
}) {
  const decimals = currencyDecimals(currency);
  const inputs = useRef<(HTMLInputElement | null)[]>([]);
  return (
    <ul
      aria-label="Drawer count by denomination"
      className="grid grid-cols-2 gap-x-3 gap-y-1.5 sm:grid-cols-3"
    >
      {denominationsFor(currency).map((value, index) => {
        const key = denominationKey(value);
        const n = count[key] ?? 0;
        return (
          <li key={key} className="flex items-center gap-1.5">
            <label
              htmlFor={`denomination-${key}`}
              className={cn(chromeText.xs, 'erp-num w-14 shrink-0 text-ink2')}
            >
              {formatMoney(value, currency)}
            </label>
            <span aria-hidden="true" className={cn(chromeText.xs, 'text-ink3')}>
              ×
            </span>
            <input
              ref={(node) => {
                inputs.current[index] = node;
              }}
              id={`denomination-${key}`}
              className={cn(INPUT_CLS, 'w-16 text-end tabular-nums')}
              inputMode="numeric"
              autoComplete="off"
              value={n ? String(n) : ''}
              placeholder="0"
              onChange={(e) => {
                const next = Math.max(
                  0,
                  Math.floor(Number(e.target.value.replace(/\D/g, '')) || 0),
                );
                onChange({ ...count, [key]: next });
              }}
              onKeyDown={(e) => {
                if (e.key !== 'Enter' || e.nativeEvent.isComposing) return;
                e.preventDefault();
                inputs.current[index + 1]?.focus();
              }}
            />
            <span className={cn(chromeText.xs, 'erp-num ms-auto text-ink3')}>
              {n > 0 ? formatMoney(roundMoney(value * n, decimals), currency) : ''}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

interface QueuedOffline {
  /** Still to sync: pending or syncing. */
  readonly waiting: number;
  /** Refused by the server, awaiting a supervisor. */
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

/**
 * This session's sales and returns still in the till's offline queue, saved
 * by any sign-in on it: a manager closing a cashier's shift sees them too.
 */
async function queuedOffline(registerId: string, sessionId: string): Promise<QueuedOffline> {
  if (!registerId) return { waiting: 0, conflicts: 0 };
  const rows = await listOfflineEntries(registerId);
  return sessionUnsynced(rows, sessionId);
}

/** Why the till cannot close yet, or null. */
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

/** Closes a till on the counted cash; the server reconciles it against expected cash. */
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
  /** The company's close policy asked for a second count; null until it does. */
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
      // A sale saved offline on this till books into its session when it syncs: closed
      // first, it books as a late sale outside the shift being counted.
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

  return (
    <SheetForm
      onClose={onClose}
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
      {(error ?? summary.error) && <ErpFormError>{error ?? summary.error}</ErpFormError>}
      {blocked && blocked !== error && (
        <div
          role="status"
          className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-warn')}
        >
          <span className="min-w-0 flex-1">{blocked}</span>
          {queueError ? (
            <Btn
              size="sm"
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
                size="sm"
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
        <dl className={cn(chromeText.sm, 'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5')}>
          {rows.map(([label, text]) => (
            <div key={label} className="contents">
              <dt className="text-ink3">{label}</dt>
              <dd className="erp-num m-0 text-ink">{text}</dd>
            </div>
          ))}
        </dl>
      )}
      <ErpSwitch
        checked={byDenomination}
        onChange={setByDenomination}
        label="Count by notes and coins"
        hint="Adds up the drawer from a count of each note and coin."
      />
      {byDenomination ? (
        <DenominationGrid currency={currency} count={count} onChange={setCount} />
      ) : (
        <Field label="Counted cash" required error={fields.errorOf('counted')}>
          <TextInput
            inputMode="decimal"
            autoComplete="off"
            value={counted}
            required
            placeholder={formatMoney(0, currency)}
            onChange={(e) => setCounted(e.target.value)}
          />
        </Field>
      )}
      {byDenomination && (
        <p className={cn(chromeText.sm, 'font-semibold tabular-nums text-ink')}>
          Counted {money(value ?? 0)}
        </p>
      )}
      {difference !== null && (
        <p
          className={cn(
            chromeText.sm,
            'tabular-nums',
            difference === 0 ? 'text-good' : difference < 0 ? 'text-bad' : 'text-warn',
          )}
        >
          {difference === 0
            ? 'The drawer balances.'
            : `${difference < 0 ? 'Short' : 'Over'} by ${money(Math.abs(difference))}`}
        </p>
      )}
      {closePolicy.data &&
        (closePolicy.data.requireRecount || closePolicy.data.rejectionReason) && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            {closePolicy.data.rejectionReason ||
              `Close policy (${closePolicy.data.varianceAction || 'recount'}): confirm a second count if prompted.`}
          </p>
        )}
      <Field label="Notes" hint="Say why when the count differs.">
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
    </SheetForm>
  );
}
