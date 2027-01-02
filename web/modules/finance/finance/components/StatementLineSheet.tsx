import { useCallback, useId, useState } from 'react';
import { Link } from 'react-router-dom';
import { Btn, chromeText, cn, ConfirmDialog, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { useErpCan } from '@erp/hooks/useErpSession';
import { Segments } from '@erp/components/Segments';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import type { BankLedgerLine, BankStatementLine } from '../lib/bankStatement';
import { financePath } from '../lib/links';
import { CardPayoutForm } from './CardPayoutForm';
import { MatchLinesForm, type SheetFormState } from './MatchLinesForm';

type Mode = 'match' | 'payout';

const LINK = cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline');

/** The transfer or payment form for a statement line; saving it returns to `query`'s reconciliation. */
function documentLinks(line: BankStatementLine, query: string) {
  const filled = {
    amount: String(Math.abs(line.amount)),
    date: line.statement_date.slice(0, 10),
    reference: line.reference,
    reconcile: query,
  };
  const moneyIn = line.amount > 0;
  return {
    transfer: financePath('transfer-money', {
      [moneyIn ? 'to' : 'from']: line.account_id,
      ...filled,
    }),
    payment: financePath('record-payment', {
      kind: moneyIn ? 'receipt' : 'disbursement',
      account: line.account_id,
      method: 'bank_transfer',
      ...filled,
    }),
  };
}

/**
 * Everything one unmatched statement line can become: ledger lines it is made
 * of, with a posted difference; a card payout; or a transfer or payment
 * recorded on its own form. With `line` null it records a card payout into
 * the account that no statement line shows yet.
 */
export function StatementLineSheet({
  line,
  accountId,
  open,
  ledgerPeriod,
  cardPayouts,
  today,
  decimals,
  money,
  query,
  onRemove,
  onClose,
  onSaved,
}: {
  readonly line: BankStatementLine | null;
  readonly accountId: string;
  /** The account's unmatched ledger lines. */
  readonly open: readonly BankLedgerLine[];
  readonly ledgerPeriod?: { from: string; to: string } | undefined;
  /** Card payouts arrive in this account (a bank account, not a card). */
  readonly cardPayouts: boolean;
  readonly today: string;
  readonly decimals: number;
  readonly money: (value: number) => string;
  /** The reconciliation's query string, for the forms that return to it. */
  readonly query: string;
  readonly onRemove: (line: BankStatementLine) => Promise<boolean>;
  readonly onClose: () => void;
  readonly onSaved: () => void;
}) {
  const can = useErpCan();
  const formId = useId();
  const [picked, setPicked] = useState<Mode>('match');
  const mode: Mode = line ? picked : 'payout';
  const [state, setState] = useState<SheetFormState>({
    submit: 'Match',
    busy: false,
    dirty: false,
  });
  const switching = useUnsavedChanges(state.dirty, { cancelLabel: 'Keep editing' });
  const [confirming, setConfirming] = useState(false);
  const [removing, setRemoving] = useState(false);
  const onState = useCallback((next: SheetFormState) => {
    setState((now) =>
      now.submit === next.submit && now.busy === next.busy && now.dirty === next.dirty ? now : next,
    );
  }, []);
  const links = line ? documentLinks(line, query) : null;
  const form = { formId, decimals, money, onState, onSaved };

  return (
    <>
      <Sheet
        open
        onClose={onClose}
        dirty={state.dirty}
        busy={state.busy}
        title={line ? line.description || 'Statement line' : 'Record a card payout'}
        subtitle={
          line
            ? [
                dayMediumLabel(line.statement_date.slice(0, 10)),
                `${money(Math.abs(line.amount))} ${line.amount > 0 ? 'in' : 'out'}`,
                line.reference,
              ]
                .filter(Boolean)
                .join(' · ')
            : 'What the card company paid into this account, and the sales it covers.'
        }
        footer={
          <>
            <SheetCancel />
            <Btn variant="primary" type="submit" form={formId} loading={state.busy}>
              {state.submit}
            </Btn>
          </>
        }
      >
        {line && line.amount > 0 && cardPayouts && (
          <div className="mb-3">
            <Segments<Mode>
              label="What this statement line is"
              options={[
                { value: 'match', label: 'Ledger lines' },
                { value: 'payout', label: 'Card payout' },
              ]}
              value={mode}
              onChange={(next) => next !== mode && switching.guard(() => setPicked(next))}
            />
          </div>
        )}
        {mode === 'payout' ? (
          <CardPayoutForm {...form} line={line} accountId={accountId} today={today} />
        ) : line ? (
          <MatchLinesForm {...form} line={line} open={open} ledgerPeriod={ledgerPeriod} />
        ) : null}
        {line && links && (
          <p className={cn(chromeText.xs, 'mt-3 text-ink3')}>
            Not in the books yet? Record it as{' '}
            <Link to={links.transfer} className={LINK}>
              a transfer between your accounts
            </Link>
            {can('payment:create') && (
              <>
                {' '}
                or{' '}
                <Link to={links.payment} className={LINK}>
                  {line.amount > 0 ? 'a payment received' : 'a payment made'}
                </Link>
              </>
            )}
            . You come back here to match it. Imported by mistake?{' '}
            <button type="button" tabIndex={0} className={LINK} onClick={() => setConfirming(true)}>
              Remove this line
            </button>
            .
          </p>
        )}
      </Sheet>
      {switching.prompt}
      {line && (
        <ConfirmDialog
          open={confirming}
          title="Remove this statement line?"
          body={`${line.description || 'The line'} of ${money(line.amount)} is taken off the imported statement. Nothing in the books changes. Importing the file again brings it back.`}
          confirmLabel="Remove line"
          busyLabel="Removing…"
          busy={removing}
          onClose={() => setConfirming(false)}
          onConfirm={() => {
            setRemoving(true);
            void onRemove(line).then((done) => {
              setRemoving(false);
              setConfirming(false);
              if (done) onClose();
            });
          }}
        />
      )}
    </>
  );
}
