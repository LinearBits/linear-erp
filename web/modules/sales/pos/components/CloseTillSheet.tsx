import { useRef, useState } from 'react';
import {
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
import { listOfflineEntries } from '../lib/offlineQueue';
import { closeTill, fetchTillSummary } from '../lib/posApi';
import { evaluatePosSessionClosePolicy } from '../lib/posPolicies';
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

/** Sales and returns of this session still waiting in this device's offline queue. */
async function queuedOfflineSales(registerId: string, sessionId: string): Promise<number> {
  if (!registerId) return 0;
  const rows = await listOfflineEntries(registerId).catch(() => []);
  return rows.filter(
    (e) => e.sessionId === sessionId && (e.status === 'pending' || e.status === 'syncing'),
  ).length;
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
  const toast = useToast();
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
  const [error, setError] = useState<string | null>(null);
  const fields = useFieldErrors<'counted'>();

  const value = byDenomination ? countedTotal(count, currency) : parseAmount(counted, decimals);
  const expected = summary.data?.expectedCash ?? null;
  const difference =
    value !== null && expected !== null ? roundMoney(value - expected, decimals) : null;
  const closePolicy = useErpResource(
    id && value !== null && expected !== null
      ? `pos:session-close-policy:${id}:${value}:${expected}`
      : null,
    (signal) =>
      evaluatePosSessionClosePolicy(
        { sessionId: id, countedCash: value ?? 0, expectedCash: expected ?? 0 },
        signal,
      ),
  );
  const money = (n: number) => formatMoney(n, currency);

  const submit = async (approvalToken?: string) => {
    if (!id) return;
    if (value === null) return fields.fail('counted', 'Enter the cash you counted in the drawer.');
    fields.clear();
    setBusy(true);
    setApproval(null);
    setError(null);
    try {
      // A sale saved offline on this till books into its session when it syncs: closed
      // first, it books as a late sale outside the shift being counted.
      const queued = await queuedOfflineSales(String(session['register_id'] ?? ''), id);
      if (queued > 0) {
        setError(
          `${queued} ${plural(queued, 'sale')} saved offline on this till ${queued === 1 ? 'has' : 'have'} not synced yet. Sync the offline queue first, so ${queued === 1 ? 'it counts' : 'they count'} in this shift.`,
        );
        return;
      }
      await closeTill({
        sessionId: id,
        counted: value,
        approvalToken,
        notes,
        recountConfirmed: recount === true,
        breakdown: byDenomination ? breakdownOf(count, currency) : undefined,
      });
      invalidateTills();
      toast.push('Till closed', 'success');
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
      if (need?.action === 'close_session_with_variance') {
        setApproval(need);
      } else if (refusalReason(err) === 'recount_required' && recount === null) {
        setRecount(false);
        setError('Count the drawer again, then confirm the second count to close.');
      } else {
        setError(errorText(err, 'The till did not close.'));
      }
    } finally {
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
        <TextArea rows={2} value={notes} onChange={(e) => setNotes(e.target.value)} />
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
