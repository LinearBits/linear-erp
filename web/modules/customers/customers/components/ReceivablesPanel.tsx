import { useState } from 'react';
import { BanknoteIcon, HandCoinsIcon, MailIcon, WalletIcon } from 'lucide-react';
import { Btn, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatMoney } from '@erp/kit/format';
import { hasRefundableCredit } from '@erp/kit/refundCredit';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DownloadPdfButton } from '@erp/components/DownloadPdfButton';
import { StatusMix } from '@erp/components/charts/StatusMix';
import { ErpSection } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { LoadFailed } from '@erp/components/HubParts';
import { ShareLinkButton } from '@erp/components/ShareLinkButton';
import { RefundCreditSheet, useRefundableCredit } from '@erp/components/RefundCreditSheet';
import { emailStatement, fetchStatement } from '../lib/customerApi';
import { roundMoney } from '../lib/money';

const TONES = ['good', 'warn', 'warn', 'bad', 'bad'] as const;

/** The customer's statement by age; `null` when this server keeps no statements. */
export function useCustomerStatement(customerId: string, enabled = true) {
  return useErpResource(enabled ? `customers:statement:${customerId}:latest` : null, (signal) =>
    fetchStatement(customerId, signal),
  );
}

/**
 * What the customer owes by age, from finance's receivables statement
 * (`getCustomerStatement`), with "Record payment", "Download statement", "Email statement" and,
 * while the customer has credit, "Refund credit".
 */
export function ReceivablesPanel({ customerId }: { readonly customerId: string }) {
  const can = useErpCan();
  const toast = useToast();
  const currency = useErpCurrency();
  const [confirm, setConfirm] = useState(false);
  const [sending, setSending] = useState(false);
  const [refunding, setRefunding] = useState(false);
  const statement = useCustomerStatement(customerId);
  const canRefund = can('payment:create');
  const refundable = useRefundableCredit(
    'receivable',
    customerId,
    canRefund && Boolean(statement.data),
  );
  const creditError = refundable.lastError ?? refundable.error;
  const credit = canRefund && !creditError ? refundable.data : undefined;
  const st = statement.data;
  const code = st?.currency || currency;
  const late = st ? st.buckets.slice(1).reduce((sum, b) => sum + b.amount, 0) : 0;

  const send = async () => {
    setSending(true);
    try {
      const to = await emailStatement(customerId);
      toast.push(to ? `Statement sent to ${to}` : 'Statement sent', 'success');
      setConfirm(false);
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'The statement was not sent.',
        'error',
      );
    } finally {
      setSending(false);
    }
  };

  if (statement.data === null) return null;
  return (
    <ErpSection
      id="receivables"
      title="Receivables"
      icon={WalletIcon}
      level={3}
      flush
      padded
      stack="tight"
    >
      {statement.error ? (
        <LoadFailed
          bare
          title="Could not load the statement."
          error={statement.error}
          onRetry={statement.reload}
        />
      ) : !st ? (
        <Skeleton className="h-20 w-full" />
      ) : (
        <>
          <div className="flex items-baseline justify-between gap-2">
            <span className={cn(chromeText.xs, 'text-ink3')}>Balance on the statement</span>
            <span
              className={cn(
                'erp-num text-[length:var(--fs-lg)] font-semibold',
                st.balance > 0 ? (late > 0 ? 'text-bad' : 'text-warn') : 'text-ink',
              )}
            >
              {formatMoney(st.balance, code)}
            </span>
          </div>
          {st.balance > 0 ? (
            <StatusMix
              label="Balance by age"
              parts={st.buckets.map((bucket, i) => ({
                key: bucket.key,
                label: `${bucket.label} ${formatMoney(bucket.amount, code, true)}`,
                // StatusMix counts parts; amounts in cents keep the bar's shares.
                count: Math.round(bucket.amount * 100),
                tone: TONES[i] ?? 'neutral',
              }))}
              legend={false}
            />
          ) : null}
          {st.balance > 0 && (
            <dl className="m-0 flex flex-col gap-1">
              {st.buckets
                .filter((bucket) => bucket.amount !== 0)
                .map((bucket) => (
                  <div key={bucket.key} className="flex items-baseline justify-between gap-2">
                    <dt className={cn(chromeText.xs, 'text-ink3')}>{bucket.label}</dt>
                    <dd className={cn(chromeText.sm, 'erp-num m-0 text-ink')}>
                      {formatMoney(bucket.amount, code)}
                    </dd>
                  </div>
                ))}
            </dl>
          )}
          {st.balance <= 0 && (
            <p className={cn(chromeText.xs, 'text-ink3')}>Nothing owed on the statement.</p>
          )}
          {canRefund && creditError && (
            <LoadFailed
              bare
              title="Could not load refundable credit."
              error={creditError}
              onRetry={refundable.reload}
            />
          )}
          <div className="flex flex-wrap gap-1.5" data-print="hide">
            {can('payment:create') && (
              <ButtonLink
                to={`${erpModulePath('finance', 'record-payment')}?kind=receipt&party=${encodeURIComponent(customerId)}${st.balance > 0 ? `&amount=${roundMoney(st.balance, code)}` : ''}`}
                icon={<BanknoteIcon className="size-3.5" />}
              >
                Record payment
              </ButtonLink>
            )}
            {hasRefundableCredit(credit) && (
              <Btn
                size="sm"
                variant="ghost"
                icon={<HandCoinsIcon className="size-3.5" />}
                onClick={() => setRefunding(true)}
              >
                Refund credit
              </Btn>
            )}
            <DownloadPdfButton
              document="statement"
              id={customerId}
              size="sm"
              label="Download statement"
            />
            {can('invoices:edit') && (
              <Btn
                size="sm"
                variant="ghost"
                icon={<MailIcon className="size-3.5" />}
                onClick={() => setConfirm(true)}
              >
                Email statement
              </Btn>
            )}
            <ShareLinkButton
              document="statement"
              id={customerId}
              title="Statement of the last 90 days"
              canShare={can('invoices:edit')}
              size="sm"
            />
          </div>
        </>
      )}
      {refunding && credit && (
        <RefundCreditSheet
          side="receivable"
          partyId={customerId}
          credit={credit}
          onClose={() => setRefunding(false)}
          onRefunded={() => {
            statement.reload();
            refundable.reload();
          }}
        />
      )}
      <ConfirmDialog
        open={confirm}
        title="Email the statement?"
        body="Sends the last 90 days of the account, with what is owed by age, to the customer’s email address on file."
        confirmLabel="Send"
        busyLabel="Sending…"
        tone="primary"
        busy={sending}
        onConfirm={() => void send()}
        onClose={() => setConfirm(false)}
      />
    </ErpSection>
  );
}
