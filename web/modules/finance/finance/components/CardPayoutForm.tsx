import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { CreditCardIcon } from 'lucide-react';
import { chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { addDays, dayMediumLabel } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { amountMinor } from '@erp/kit/refundCredit';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useEdited } from '@erp/hooks/useEdited';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpEmpty, ErpGrid, ErpStack } from '@erp/components/PageKit';
import { cardDays, matchTotals, payoutDays } from '../lib/bankMatch';
import type { BankLedgerLine, BankStatementLine } from '../lib/bankStatement';
import type { SheetFormProps } from './MatchLinesForm';
import { Notice } from './Notice';
import { PostToAccountSelect } from './PostToAccountSelect';
import { PanelSkeleton } from './ReportParts';
import { useRetryKey } from './useRetryKey';

/** How far back card sales wait for a payout. */
const DAYS_BACK = 90;

interface UnsettledCardSales {
  readonly lines: readonly BankLedgerLine[] | null;
  readonly total: number;
  readonly truncated: boolean;
}

/**
 * Records a card processor's payout (`settleCardClearing`): the card sales it
 * covers, the amount that arrived, and the fee kept in between. For a
 * statement line the amount and the day are the line's, and the line is
 * matched to the payout; without one they are typed.
 */
export function CardPayoutForm({
  line,
  accountId,
  today,
  formId,
  decimals,
  money,
  onState,
  onSaved,
}: SheetFormProps & {
  readonly line: BankStatementLine | null;
  readonly accountId: string;
  readonly today: string;
}) {
  const toast = useToast();
  const retry = useRetryKey();
  const formRef = useRef<HTMLFormElement>(null);
  const [typedAmount, setTypedAmount] = useState('');
  const [typedDate, setTypedDate] = useState(today);
  const [chosen, setChosen] = useState<ReadonlySet<string> | null>(null);
  const [feeAccount, setFeeAccount] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [badField, setBadField] = useState<'amount' | 'date' | null>(null);
  const dirty = useEdited(typedAmount, typedDate, chosen && [...chosen], feeAccount);

  const date = line ? line.statement_date.slice(0, 10) : typedDate;
  const received = line ? line.amount : (amountMinor(typedAmount, decimals) ?? 0) / 10 ** decimals;
  const goodDate = /^\d{4}-\d{2}-\d{2}$/.test(date);
  const from = goodDate ? addDays(date, -DAYS_BACK) : '';

  const sales = useErpResource<UnsettledCardSales>(
    goodDate ? `fn:getUnsettledCardSales:${from}:${date}` : null,
    (signal) => callErpFunction('getUnsettledCardSales', { from, to: date }, signal),
  );
  const lines = useMemo(() => sales.data?.lines ?? [], [sales.data]);
  const days = useMemo(() => cardDays(lines, decimals), [lines, decimals]);
  // Until someone ticks a day, the days this payout most likely covers are ticked.
  const guess = useMemo(
    () =>
      new Set(payoutDays(days, received, decimals).flatMap((d) => d.lines.map((l) => l.ledger_id))),
    [days, received, decimals],
  );
  const ticked = chosen ?? guess;
  const picked = useMemo(() => lines.filter((l) => ticked.has(l.ledger_id)), [lines, ticked]);
  const { chosen: gross, difference } = matchTotals(received, picked, decimals);
  const fee = -difference;
  const short = picked.length > 0 && received > 0 && fee < 0;

  useEffect(
    () => onState({ submit: busy ? 'Recording…' : 'Record payout', busy, dirty }),
    [onState, busy, dirty],
  );
  useEffect(() => {
    if (badField) focusFirstInvalid(formRef.current);
  }, [badField]);

  const tick = (ids: readonly string[], on: boolean) => {
    const next = new Set(ticked);
    for (const id of ids) {
      if (on) next.add(id);
      else next.delete(id);
    }
    setChosen(next);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    if (received <= 0) {
      setBadField('amount');
      return;
    }
    if (!goodDate || date > today) {
      setBadField('date');
      return;
    }
    if (picked.length === 0) {
      setError('Tick the card sales this payout covers.');
      return;
    }
    if (short) return;
    const details = {
      ...(line
        ? { statement_line_id: line.id }
        : { bank_account_id: accountId, received_amount: received, date }),
      ledger_ids: picked.map((l) => l.ledger_id),
      ...(feeAccount ? { fee_account_id: feeAccount } : {}),
    };
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('settleCardClearing', {
        ...details,
        idempotency_key: retry.keyFor(details),
      });
      retry.settled();
      toast.push(
        fee > 0 ? `Payout recorded with a fee of ${money(fee)}` : 'Payout recorded',
        'success',
      );
      onSaved();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Could not record the payout.');
      setBusy(false);
    }
  };

  return (
    <ErpStack as="form" tight id={formId} ref={formRef} noValidate onSubmit={(e) => void submit(e)}>
      {error && <Notice>{error}</Notice>}
      {!line && (
        <ErpGrid min="9rem" fit>
          <Field
            label="Amount that arrived"
            required
            error={badField === 'amount' ? 'Enter what arrived in the bank.' : undefined}
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              value={typedAmount}
              onChange={(e) => {
                setTypedAmount(e.target.value);
                setBadField(null);
              }}
            />
          </Field>
          <Field
            label="Day it arrived"
            required
            error={badField === 'date' ? 'Enter a day up to today.' : undefined}
          >
            <TextInput
              type="date"
              max={today}
              value={typedDate}
              onChange={(e) => {
                setTypedDate(e.target.value);
                setChosen(null);
                setBadField(null);
              }}
            />
          </Field>
        </ErpGrid>
      )}
      {sales.error && !sales.data ? (
        <LoadFailed what="the card sales" error={sales.error} onRetry={sales.reload} />
      ) : sales.loading && !sales.data ? (
        <PanelSkeleton label="Loading the card sales" />
      ) : days.length === 0 ? (
        <ErpEmpty
          className="py-3"
          icon={<CreditCardIcon />}
          title="No card sales are waiting for a payout"
          hint={`Card sales of the ${DAYS_BACK} days before the payout show here until one covers them.`}
        />
      ) : (
        <fieldset className="m-0 min-w-0 border-0 p-0">
          <legend className={cn(chromeText.xs, 'mb-1 p-0 font-medium text-ink2')}>
            Card sales this payout covers
          </legend>
          <ul className="m-0 max-h-80 list-none overflow-y-auto rounded-[var(--radius)] border border-edge p-0">
            {days.map((day) => {
              const ids = day.lines.map((l) => l.ledger_id);
              const count = ids.filter((id) => ticked.has(id)).length;
              return (
                <li key={day.day} className="border-b border-edge last:border-0">
                  <label className="flex cursor-pointer items-center gap-2 px-2.5 pt-1.5 hover:bg-panel2">
                    <input
                      type="checkbox"
                      className="erp-check shrink-0 accent-[var(--eh)]"
                      checked={count === ids.length}
                      ref={(box) => {
                        if (box) box.indeterminate = count > 0 && count < ids.length;
                      }}
                      onChange={(e) => tick(ids, e.target.checked)}
                    />
                    <span className={cn(chromeText.sm, 'flex-1 text-ink')}>
                      {dayMediumLabel(day.day)}
                    </span>
                    <span className={cn(chromeText.sm, 'erp-num text-ink')}>
                      {money(day.total)}
                    </span>
                  </label>
                  <details className="px-2.5 pb-1.5 ps-[2.1rem]">
                    <summary className={cn(chromeText.tight, 'cursor-pointer text-ink3')}>
                      {countOf(ids.length, 'card line')}
                    </summary>
                    <ul className="m-0 list-none p-0">
                      {day.lines.map((l) => (
                        <li key={l.ledger_id}>
                          <label
                            className={cn(
                              chromeText.xs,
                              'flex cursor-pointer items-center gap-2 py-0.5 text-ink2',
                            )}
                          >
                            <input
                              type="checkbox"
                              className="erp-check shrink-0 accent-[var(--eh)]"
                              checked={ticked.has(l.ledger_id)}
                              onChange={(e) => tick([l.ledger_id], e.target.checked)}
                            />
                            <span className="min-w-0 flex-1 truncate">
                              {[l.journal_number, l.description].filter(Boolean).join(' · ')}
                            </span>
                            <span className="erp-num shrink-0">{money(l.amount)}</span>
                          </label>
                        </li>
                      ))}
                    </ul>
                  </details>
                </li>
              );
            })}
          </ul>
          {sales.data?.truncated && (
            <p className={cn(chromeText.tight, 'm-0 mt-1 text-ink3')}>
              Only the oldest card sales are listed. Settle these first to see the rest.
            </p>
          )}
        </fieldset>
      )}
      {days.length > 0 && (
        <>
          <dl
            className={cn(
              chromeText.sm,
              'm-0 grid grid-cols-[1fr_auto] gap-x-3 gap-y-0.5 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2',
            )}
            role="status"
          >
            <dt className="text-ink3">Card sales ticked</dt>
            <dd className="erp-num m-0 text-end text-ink">{money(gross)}</dd>
            <dt className="text-ink3">Arrived in the bank</dt>
            <dd className="erp-num m-0 text-end text-ink">{money(received)}</dd>
            <dt className="font-medium text-ink2">Fee kept by the card company</dt>
            <dd className={cn('erp-num m-0 text-end font-semibold', short && 'text-bad')}>
              {short || picked.length === 0 ? '—' : money(fee)}
            </dd>
          </dl>
          {short && (
            <Notice tone="warn">
              The payout is {money(-fee)} more than the sales ticked. Tick the sales that are
              missing.
            </Notice>
          )}
          {fee > 0 && picked.length > 0 && (
            <Field label="Post the fee to">
              <PostToAccountSelect
                value={feeAccount}
                empty="The bank charges account"
                onChange={setFeeAccount}
              />
            </Field>
          )}
        </>
      )}
    </ErpStack>
  );
}
