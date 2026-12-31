import { useRef, useState } from 'react';
import { Btn, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import {
  depositMethodLabel,
  depositUseText,
  type DepositDocument,
  type DepositUse,
  type OrderDeposits,
} from '@erp/kit/deposits';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { createRetryKey } from '@erp/kit/retryKey';
import { useErpCan } from '@erp/hooks/useErpSession';
import { invalidateAfterDeposit } from '@erp/components/DepositFields';
import { LoadFailed } from '@erp/components/HubParts';
import { hasDeposits, liveDeposits, releasable } from '../lib/deposits';
import { errorText, mediumDay } from '../lib/format';
import { AskDepositSheet } from './AskDepositSheet';
import { CollectDaySheet } from './CollectDaySheet';
import { Block, SideRow } from './DocumentInspector';
import { ReturnKeptDialog } from './ReturnKeptDialog';
import { ReleaseDepositSheet } from './ReleaseDepositSheet';
import { TakeDepositSheet } from './TakeDepositSheet';

type Open = 'ask' | 'take' | 'refund' | 'keep' | 'day' | { readonly giveBack: DepositUse } | null;

/**
 * The deposit of a sales order or a quotation: what it asks for, what it
 * holds and what became of it, with the steps the reader may take.
 */
export function DepositBlock({
  document,
  record,
  read,
}: {
  readonly document: DepositDocument;
  readonly record: ErpRecord;
  readonly read: ErpResource<OrderDeposits>;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [open, setOpen] = useState<Open>(null);
  const [using, setUsing] = useState(false);
  const settlingRef = useRef(false);
  const settleRetryRef = useRef(createRetryKey());
  const data = read.data;
  const id = String(record.id);
  const mayEdit = can(document === 'order' ? 'sales_orders:edit' : 'quotations:edit');
  const settled = ['cancelled', 'converted', 'invoiced', 'rejected', 'expired'].includes(
    String(record['status'] ?? ''),
  );
  const mayAsk = mayEdit && !settled;
  if (data && !hasDeposits(data) && !mayAsk) return null;

  const money = (value: number) => formatMoney(value, data?.currency);
  const free = data ? releasable(data) : 0;
  const mayMove = can('payment:create');
  // An invoice takes the deposit as it is issued; one left unpaid by a voided
  // payment waits for somebody to say so.
  const mayUse = document === 'order' && data && free > 0 && data.invoiced > data.paid;
  const settle = async () => {
    if (settlingRef.current) return;
    settlingRef.current = true;
    setUsing(true);
    try {
      await callErpFunction('applyOrderDeposits', { sales_order_id: id }, undefined, {
        idempotencyKey: settleRetryRef.current.keyFor(id),
      });
      settleRetryRef.current.settle();
      invalidateAfterDeposit();
      toast.push('The deposit is used on the unpaid invoices of this order', 'success');
    } catch (err) {
      settleRetryRef.current.settle(err);
      toast.push(errorText(err, 'That did not go through. Try again.'), 'error');
    } finally {
      settlingRef.current = false;
      setUsing(false);
    }
  };
  return (
    <Block
      title="Deposit"
      actions={
        data && mayAsk ? (
          <Btn size="xs" variant="ghost" onClick={() => setOpen('ask')}>
            {data.asked > 0 ? 'Change' : 'Ask for one'}
          </Btn>
        ) : undefined
      }
    >
      {!data ? (
        read.error ? (
          <LoadFailed
            quiet
            title="Could not load the deposit."
            error={read.error}
            onRetry={read.reload}
          />
        ) : (
          <Skeleton className="h-14 w-full" ariaLabel="Loading the deposit" />
        )
      ) : (
        <>
          <dl className="m-0 flex flex-col gap-1">
            {data.layaway && (
              <SideRow label="Goods set aside at the till">
                {data.layaway.state === 'open' ? (
                  <>
                    {`Until ${mediumDay(data.layaway.collect_by)}${data.layaway.late ? ', late' : ''} `}
                    {mayEdit && (
                      <Btn size="xs" variant="ghost" onClick={() => setOpen('day')}>
                        Change the last day
                      </Btn>
                    )}
                  </>
                ) : data.layaway.state === 'collected' ? (
                  'Collected'
                ) : (
                  'Cancelled'
                )}
              </SideRow>
            )}
            {data.asked > 0 && (
              <SideRow label="Asked for">
                {data.asked_percent
                  ? `${data.asked_percent}% · ${money(data.asked)}`
                  : money(data.asked)}
              </SideRow>
            )}
            {data.held > 0 && <SideRow label="Held">{money(data.held)}</SideRow>}
            {data.awaiting_refund > 0 && (
              <SideRow label="Refund waiting for approval">{money(data.awaiting_refund)}</SideRow>
            )}
            {data.paid > 0 && <SideRow label="Paid on its invoices">{money(data.paid)}</SideRow>}
            <SideRow label="Left to pay">{money(data.left_to_pay)}</SideRow>
          </dl>
          {liveDeposits(data).length > 0 && (
            <ul aria-label="Deposits" className="m-0 flex list-none flex-col gap-2 p-0">
              {liveDeposits(data).map((deposit) => (
                <li key={deposit.id} className="border-t border-edge pt-1.5">
                  <p className={cn(chromeText.sm, 'flex justify-between gap-2 text-ink')}>
                    <span className="min-w-0 truncate">{deposit.number}</span>
                    <span className="erp-num shrink-0">{money(deposit.amount)}</span>
                  </p>
                  <p className={cn(chromeText.xs, 'break-words text-ink3')}>
                    {[
                      mediumDay(deposit.paid_on),
                      depositMethodLabel(deposit.payment_method),
                      deposit.reference,
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                  {deposit.uses.map((use) => (
                    <p
                      key={use.id}
                      className={cn(chromeText.xs, 'flex justify-between gap-2 text-ink2')}
                    >
                      <span className="min-w-0 break-words">
                        {depositUseText(use, data.currency)}
                      </span>
                      {use.kind === 'kept' && mayEdit && can('payment:edit') && (
                        <Btn
                          size="xs"
                          variant="ghost"
                          aria-label={`Undo keeping ${money(use.amount)}`}
                          onClick={() => setOpen({ giveBack: use })}
                        >
                          Undo
                        </Btn>
                      )}
                    </p>
                  ))}
                </li>
              ))}
            </ul>
          )}
          {mayMove && (data.can_take || (mayEdit && free > 0)) && (
            <div className="flex flex-wrap gap-1.5 pt-1">
              {data.can_take && (
                <Btn size="xs" variant="primary" onClick={() => setOpen('take')}>
                  Take deposit
                </Btn>
              )}
              {mayEdit && free > 0 && (
                <>
                  {mayUse && (
                    <Btn size="xs" variant="primary" loading={using} onClick={() => void settle()}>
                      Use on its invoices
                    </Btn>
                  )}
                  <Btn size="xs" variant="quiet" onClick={() => setOpen('refund')}>
                    Refund
                  </Btn>
                  <Btn size="xs" variant="quiet" onClick={() => setOpen('keep')}>
                    Keep
                  </Btn>
                </>
              )}
            </div>
          )}
          {!data.can_take && data.take_refusal && data.asked_left > 0 && (
            <p className={cn(chromeText.xs, 'text-ink3')}>{data.take_refusal}</p>
          )}
        </>
      )}

      {open === 'ask' && (
        <AskDepositSheet document={document} record={record} onClose={() => setOpen(null)} />
      )}
      {data?.layaway && open === 'day' && (
        <CollectDaySheet
          orderId={id}
          collectBy={data.layaway.collect_by}
          onClose={() => setOpen(null)}
        />
      )}
      {data && open === 'take' && (
        <TakeDepositSheet document={document} id={id} order={data} onClose={() => setOpen(null)} />
      )}
      {data && (open === 'refund' || open === 'keep') && (
        <ReleaseDepositSheet
          outcome={open}
          document={document}
          id={id}
          order={data}
          onClose={() => setOpen(null)}
        />
      )}
      {data && open !== null && typeof open === 'object' && (
        <ReturnKeptDialog
          document={document}
          id={id}
          currency={data.currency}
          use={open.giveBack}
          onClose={() => setOpen(null)}
        />
      )}
    </Block>
  );
}
