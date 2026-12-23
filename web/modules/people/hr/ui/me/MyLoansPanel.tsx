import { useState } from 'react';
import { HandCoinsIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, useToast } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpSection } from '@erp/components/PageKit';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ConfirmDialog } from '@erp/components/Sheet';
import { errorText } from '../../lib/errors';
import type { MyLoan } from '../../lib/myLoans';
import { MY_LOAN_STATUS, optionOf } from '../../lib/statuses';
import { loadMyLoans } from './loaders';
import { RequestLoanSheet } from './RequestLoanSheet';

const kindLabel = (loan: MyLoan) => (loan.kind === 'loan' ? 'Loan' : 'Salary advance');

/**
 * The caller's advances and loans: what is owed, what comes off next, and
 * asking for one where the company takes requests. Shown only to people it is
 * for, so it waits for the read instead of holding a place for it.
 */
export function MyLoansPanel() {
  const toast = useToast();
  const fallback = useErpCurrency();
  const read = useErpResource('hr:my-loans', loadMyLoans);
  /** The request being written: its id, or null. */
  const [asking, setAsking] = useState<string | null>(null);
  const [confirming, setConfirming] = useState<MyLoan | null>(null);
  const [busy, setBusy] = useState(false);
  const data = read.data;
  if (!data && !read.error) return null;
  if (data && !data.canRequest && data.loans.length === 0) return null;
  const currency = data?.currency || fallback;
  const money = (value: number) => formatMoney(value, currency);
  const waiting = data?.loans.some((loan) => loan.status === 'requested') ?? false;
  const reload = () => {
    invalidateErpResources('hr:my-loans');
    invalidateErpResources('entity:EmployeeLoan:');
  };
  const withdraw = async (loan: MyLoan) => {
    setBusy(true);
    try {
      await callErpFunction('withdrawMyLoanRequest', { id: loan.id });
      reload();
      toast.push('Request withdrawn', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not withdraw the request.'), 'error');
    } finally {
      setBusy(false);
      setConfirming(null);
    }
  };
  const detail = (loan: MyLoan): string => {
    if (loan.status === 'active') {
      const next = loan.nextDate
        ? `next ${money(loan.nextAmount)} from ${dayMediumLabel(loan.nextDate)}`
        : 'the rest is on your next payslip';
      return `${money(loan.outstanding)} still to repay · ${next}`;
    }
    return [
      loan.asked && `Asked ${dayMediumLabel(loan.asked)}`,
      loan.monthly < loan.principal && `${money(loan.monthly)} a month`,
      loan.note || loan.reason,
    ]
      .filter(Boolean)
      .join(' · ');
  };
  return (
    <ErpSection
      padded
      bodyClassName="flex flex-col gap-2"
      id="my-loans"
      title="My advances and loans"
      description="Money the company lent you, and what comes off your pay."
      actions={
        data?.canRequest ? (
          <Btn
            size="xs"
            variant="primary"
            icon={<HandCoinsIcon className="size-3" />}
            disabled={waiting}
            title={waiting ? 'Your last request is still waiting for an answer' : undefined}
            onClick={() => setAsking(crypto.randomUUID())}
          >
            Ask for money
          </Btn>
        ) : undefined
      }
    >
      {!data ? (
        <LoadFailed
          title="Could not load your advances and loans."
          error={read.error ?? ''}
          onRetry={read.reload}
          bare
        />
      ) : data.loans.length === 0 ? (
        <EmptyState
          className="py-4"
          icon={<HandCoinsIcon />}
          title="You owe nothing"
          hint="Ask for a salary advance or a loan here. Payroll takes it back from your pay."
        />
      ) : (
        <ul className="flex flex-col divide-y divide-edge">
          {data.loans.slice(0, 8).map((loan) => (
            <li key={loan.id} className="flex flex-wrap items-center gap-2 py-1.5">
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                  {`${kindLabel(loan)} · ${money(loan.principal)}`}
                </span>
                <span className={cn(chromeText.xs, 'block text-ink3 [overflow-wrap:anywhere]')}>
                  {detail(loan)}
                </span>
              </span>
              <StatusChip option={optionOf(MY_LOAN_STATUS, loan.status)} />
              {loan.status === 'requested' && (
                <Btn
                  size="xs"
                  variant="quiet"
                  disabled={busy}
                  aria-label={`Withdraw your request for ${money(loan.principal)}`}
                  onClick={() => setConfirming(loan)}
                >
                  Withdraw
                </Btn>
              )}
            </li>
          ))}
        </ul>
      )}
      {asking && (
        <RequestLoanSheet
          key={asking}
          requestId={asking}
          currency={currency}
          onClose={() => setAsking(null)}
          onDone={reload}
        />
      )}
      <ConfirmDialog
        open={confirming !== null}
        title="Withdraw this request?"
        body={confirming ? `${kindLabel(confirming)}, ${money(confirming.principal)}.` : ''}
        confirmLabel="Withdraw request"
        cancelLabel="Keep request"
        busy={busy}
        onConfirm={() => {
          if (confirming) void withdraw(confirming);
        }}
        onClose={() => setConfirming(null)}
      />
    </ErpSection>
  );
}
