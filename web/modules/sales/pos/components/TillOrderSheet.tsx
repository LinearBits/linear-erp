import { useMemo, useState } from 'react';
import { ArrowLeftIcon, PrinterIcon } from 'lucide-react';
import { Btn, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { readUnlessRefused } from '@erp-platform/api/optionalRead';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { LoadFailed, StatusChip } from '@erp/components/CommerceBlocks';
import { PrintHtmlPreview } from '@erp/components/PrintHtmlPreview';
import { Sheet } from '@erp/components/Sheet';
import { errorText } from '../lib/errors';
import { companyDetails } from '../lib/offlineReceipt';
import {
  orderSlip,
  orderSlipHtml,
  orderSlipMeta,
  printOrderSlip,
  type TillOrderResult,
} from '../lib/orderSlip';
import type { TillTenders } from '../lib/posApi';
import { paymentLabel } from '../lib/tender';
import {
  depositMethods,
  depositOf,
  getTillOrder,
  tillOrderKey,
  tillOrderStatus,
  type TillOrder,
  type TillOrderRef,
} from '../lib/tillOrders';
import { CollectLayawaySheet } from './CollectLayawaySheet';
import { ReturnMoneySheet } from './ReturnMoneySheet';
import { TakeMoneySheet } from './TakeMoneySheet';

type Step = 'take' | 'refund' | 'cancel' | 'collect' | null;

function Row({
  label,
  strong = false,
  children,
}: {
  readonly label: string;
  readonly strong?: boolean;
  readonly children: string;
}) {
  return (
    <div className="flex justify-between gap-3">
      <dt className={strong ? 'font-semibold text-ink' : 'text-ink3'}>{label}</dt>
      <dd className={cn('erp-num m-0 text-ink', strong && 'font-semibold')}>{children}</dd>
    </div>
  );
}

/** One order at the till: what is on it, what was paid, and the next step. */
export function TillOrderSheet({
  session,
  accepted,
  target,
  startPaid,
  onBack,
  onClose,
}: {
  readonly session: ErpRecord;
  readonly accepted: TillTenders | null | undefined;
  readonly target: TillOrderRef;
  readonly startPaid?: string | undefined;
  readonly onBack: () => void;
  readonly onClose: () => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const company = useErpCompany();
  const registerId = String(session['register_id'] ?? '');
  const [step, setStep] = useState<Step>(null);
  const [result, setResult] = useState<TillOrderResult | null>(null);
  const [printing, setPrinting] = useState(false);
  const read = useErpResource(tillOrderKey(registerId, target), (signal) =>
    getTillOrder(registerId, target, signal),
  );
  const companyRecord = useErpResource(
    company?.id ? `pos:order-slip-company:${company.id}` : null,
    () => readUnlessRefused(companyDetails(company!.id)),
  );
  const data = read.data;
  const order = data?.order;
  const layaway = order?.layaway;
  const money = (n: number) => formatMoney(n, order?.currency || undefined);
  const methods = depositMethods(accepted);
  const first = order && startPaid ? depositOf(order, startPaid) : undefined;
  const shown =
    result ??
    (first
      ? {
          said: `${money(first.amount)} taken. The goods are set aside.`,
          event: { kind: 'paid', amount: first.amount, method: first.payment_method } as const,
        }
      : null);
  const slipHtml = useMemo(() => {
    if (!data) return '';
    const slip = orderSlip(data, shown?.event ?? { kind: 'standing' });
    const { store, when, till } = orderSlipMeta(company, session, companyRecord.data);
    return orderSlipHtml(slip, store, when, till);
  }, [company, companyRecord.data, data, session, shown?.event]);

  const print = async (view: TillOrder) => {
    setPrinting(true);
    try {
      await printOrderSlip(orderSlip(view, shown?.event ?? { kind: 'standing' }), company, session);
    } catch (err) {
      toast.push(errorText(err, 'The slip did not print.'), 'error');
    } finally {
      setPrinting(false);
    }
  };
  const done = (next: TillOrderResult) => {
    setResult(next);
    setStep(null);
  };

  if (data && step === 'take')
    return (
      <TakeMoneySheet
        session={session}
        target={target}
        order={data.order}
        methods={methods}
        onClose={() => setStep(null)}
        onDone={done}
      />
    );
  if (data && (step === 'refund' || step === 'cancel'))
    return (
      <ReturnMoneySheet
        session={session}
        target={target}
        order={data.order}
        methods={methods}
        cancelling={step === 'cancel'}
        onClose={() => setStep(null)}
        onDone={done}
      />
    );
  if (data && step === 'collect')
    return (
      <CollectLayawaySheet
        session={session}
        target={target}
        view={data}
        onClose={() => setStep(null)}
        onDone={done}
      />
    );

  const mayPay = can('payment:create');
  const aside = layaway?.state === 'open';
  const paidUp = aside && order !== undefined && order.left_to_pay <= 0;
  const free = order ? Math.max(order.held - order.awaiting_refund, 0) : 0;
  return (
    <Sheet
      open
      size={data && order ? 'xl' : 'md'}
      onClose={onClose}
      title={
        order ? (target.document === 'order' ? order.number : `Quotation ${order.number}`) : 'Order'
      }
      subtitle={order?.customer_name}
      footer={
        <>
          <Btn
            variant="quiet"
            icon={<ArrowLeftIcon className="size-3.5 rtl:-scale-x-100" />}
            onClick={onBack}
          >
            All orders
          </Btn>
          {paidUp && (
            <Btn
              variant="primary"
              className="min-h-12 flex-1 justify-center text-base"
              disabled={order.awaiting_refund > 0}
              onClick={() => setStep('collect')}
            >
              Hand over the goods
            </Btn>
          )}
          {order?.can_take && mayPay && (
            <Btn
              variant="primary"
              className="min-h-12 flex-1 justify-center text-base"
              disabled={methods.length === 0}
              onClick={() => setStep('take')}
            >
              Take payment
            </Btn>
          )}
        </>
      }
    >
      {!data || !order ? (
        read.error ? (
          <LoadFailed quiet what="this order" error={read.error} onRetry={read.reload} />
        ) : (
          <Skeleton className="h-40 w-full" ariaLabel="Loading the order" />
        )
      ) : (
        <div className="grid items-start gap-5 @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <div className="flex flex-col gap-3">
            {shown && (
              <p role="status" className={cn(chromeText.sm, 'm-0 font-medium text-good')}>
                {shown.said}
              </p>
            )}
            <div className="flex flex-wrap items-center gap-2">
              <StatusChip
                option={tillOrderStatus({
                  status: order.status,
                  collect_by: layaway?.collect_by,
                  late: layaway?.late,
                  state: layaway?.state,
                })}
              />
              {layaway?.cancel_reason && (
                <span className={cn(chromeText.xs, 'text-ink3')}>{layaway.cancel_reason}</span>
              )}
            </div>
            <ul aria-label="Items" className="m-0 flex list-none flex-col gap-1 p-0">
              {data.lines.map((line) => (
                <li key={line.line} className={cn(chromeText.sm, 'flex justify-between gap-3')}>
                  <span className="min-w-0 break-words text-ink">
                    {`${formatQuantity(line.quantity)} × ${line.name}`}
                  </span>
                  <span className="erp-num shrink-0 text-ink">{money(line.total)}</span>
                </li>
              ))}
            </ul>
            <dl className={cn(chromeText.sm, 'm-0 flex flex-col gap-1 border-t border-edge pt-2')}>
              <Row label="Total">{money(order.total)}</Row>
              {order.asked > 0 && !layaway && (
                <Row label="Deposit asked for">{money(order.asked)}</Row>
              )}
              <Row label="Paid so far">{money(order.paid + order.held)}</Row>
              {order.awaiting_refund > 0 && (
                <Row label="Refund waiting for approval">{money(order.awaiting_refund)}</Row>
              )}
              <Row label="Left to pay" strong>
                {money(order.left_to_pay)}
              </Row>
            </dl>
            {order.deposits.length > 0 && (
              <ul
                aria-label="Payments taken"
                className={cn(chromeText.xs, 'm-0 flex list-none flex-col gap-0.5 p-0 text-ink3')}
              >
                {order.deposits
                  .filter((deposit) => deposit.status !== 'voided')
                  .map((deposit) => (
                    <li key={deposit.id} className="flex justify-between gap-3">
                      <span>
                        {[
                          dayMediumLabel(deposit.paid_on),
                          paymentLabel(deposit.payment_method),
                        ].join(' · ')}
                      </span>
                      <span className="erp-num">{money(deposit.amount)}</span>
                    </li>
                  ))}
              </ul>
            )}
            {!order.can_take && !paidUp && order.take_refusal && layaway?.state !== 'cancelled' && (
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{order.take_refusal}</p>
            )}
            <div className="flex flex-wrap gap-2">
              <Btn
                size="sm"
                icon={<PrinterIcon className="size-3.5" />}
                loading={printing}
                onClick={() => void print(data)}
              >
                Print a slip
              </Btn>
              {aside && (
                <Btn size="sm" variant="quiet" onClick={() => setStep('cancel')}>
                  Cancel this layaway
                </Btn>
              )}
              {!layaway && free > 0 && mayPay && (
                <Btn size="sm" variant="quiet" onClick={() => setStep('refund')}>
                  Pay money back
                </Btn>
              )}
            </div>
          </div>
          <PrintHtmlPreview
            title="Order slip print preview"
            badge="72 mm slip"
            html={slipHtml}
            maxWidth="22rem"
            hint="Matches the slip sent to the receipt printer or browser."
          />
        </div>
      )}
    </Sheet>
  );
}
