import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
import { ArrowLeftIcon, ReceiptTextIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Field, Skeleton, TextInput } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction, fetchEntitiesById, getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpDialog } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { Segments } from '@erp/components/Segments';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  GIFT_CARDS_NOT_RETURNABLE,
  RETURN_REASONS,
  giftCardLineCount,
  offlineRefund,
  parseReturnPreview,
  processReturnPayload,
  saleLines,
  saleReturnable,
  saleTookCard,
  refundedThrough,
  returnedUnitsError,
  validateReturnPayload,
  type RefundMethod,
  type ReturnCondition,
  type ReturnPick,
} from '../lib/returns';
import { measuredUnit, type MeasuredUnit } from '../lib/measured';
import { listOfflineEntries, saleHasWaitingReturn } from '../lib/offlineQueue';
import { useExchangePayout } from '../lib/useExchangePayout';
import { useReturnPolicy } from '../lib/useReturnPolicy';
import { useFieldErrors } from './focusHelpers';
import { ManagerApproval } from './ManagerApproval';
import { FindSale } from './ReturnFindSale';
import {
  CardRefundConfirm,
  ExchangeCredits,
  PaidOutCredit,
  RefundPreview,
  ReturnDone,
  ReturnLineList,
  ReturnPolicyNote,
} from './ReturnParts';
import { useReturnRefund, type OfflineReturnContext } from './useReturnRefund';

export interface ExchangeCreditSelection {
  readonly amount: number;
  readonly returnId: string;
  readonly originalSaleId: string;
  readonly returnNumber: string;
  readonly customerId?: string | undefined;
}

/**
 * A return from a receipt on the open till: find the sale, choose what comes
 * back and its condition, preview the refund (`validateReturn`), and refund it
 * (`processReturn`). Cash refunds come out of this till's drawer. When the
 * connection drops, a refund the server already previewed and the till pays
 * itself waits in the offline queue (`onSavedOffline`).
 */
export function ReturnSheet({
  session,
  currency,
  initialSaleId = '',
  onStartExchange,
  onSavedOffline,
  onClose,
}: {
  readonly session: ErpRecord;
  readonly currency: string;
  /** The sale to open on; without it the cashier finds one. */
  readonly initialSaleId?: string | undefined;
  readonly onStartExchange?: ((credit: ExchangeCreditSelection) => void) | undefined;
  readonly onSavedOffline?: (() => void) | undefined;
  readonly onClose: () => void;
}) {
  const can = useErpCan();
  const reasonList = useId();
  const [saleId, setSaleId] = useState(initialSaleId);
  const [picks, setPicks] = useState<readonly ReturnPick[]>([]);
  const [reason, setReason] = useState<string>(RETURN_REASONS[0]);
  const [method, setMethod] = useState<RefundMethod>('original_payment');
  const [notes, setNotes] = useState('');
  const [cardDone, setCardDone] = useState(false);
  const [cardRef, setCardRef] = useState('');
  const [windowApproval, setWindowApproval] = useState<{
    readonly covers: string;
    readonly token: string;
    readonly asked: number;
  } | null>(null);
  const fields = useFieldErrors<'reason'>();

  const sale = useErpResource(saleId ? `entity:Sale:record:${saleId}` : null, (signal) =>
    getEntity('Sale', saleId, signal),
  );
  const record = sale.data;
  const saleCurrency =
    typeof record?.['currency'] === 'string' && record['currency'] ? record['currency'] : currency;
  const money = (n: number) => formatMoney(n, saleCurrency || undefined);
  const lines = useMemo(() => (record ? saleLines(record) : []), [record]);
  const returnable = record ? saleReturnable(record) : null;
  const giftCardLines = record ? giftCardLineCount(record) : 0;
  const initializedSaleIdRef = useRef('');

  useEffect(() => {
    if (!saleId) {
      initializedSaleIdRef.current = '';
      setPicks([]);
      return;
    }
    if (!record) {
      if (initializedSaleIdRef.current !== saleId) {
        setPicks([]);
      }
      return;
    }
    if (record['id'] !== undefined && String(record['id']) !== saleId) {
      return;
    }
    if (initializedSaleIdRef.current === saleId) {
      return;
    }
    initializedSaleIdRef.current = saleId;
    setPicks(
      lines.map((l) => ({
        index: l.index,
        quantity: 0,
        reason: '',
        condition: 'resellable' as ReturnCondition,
        restock: true,
      })),
    );
  }, [saleId, record, lines]);

  // A booked line does not say what it was sold by: its product does.
  const productIds = useMemo(() => [...new Set(lines.map((l) => l.productId))], [lines]);
  const units = useErpResource(
    productIds.length > 0 ? `entity:Product:return-units:${productIds.join(',')}` : null,
    async (signal) =>
      new Map(
        (await fetchEntitiesById('Product', productIds, signal)).flatMap(
          (p): [string, MeasuredUnit][] => {
            const unit = measuredUnit(p['unit_of_measure']);
            return unit ? [[String(p.id), unit]] : [];
          },
        ),
      ),
  );

  const chosen = picks.filter((p) => p.quantity > 0);
  // As in useReturnRefund, an approval covers this sale, method, and lines only.
  const windowFor = JSON.stringify([saleId, method, reason.trim(), chosen]);
  const windowToken = windowApproval?.covers === windowFor ? windowApproval.token : '';
  const previewKey =
    record && chosen.length > 0
      ? `pos:return-preview:${saleId}:${reason}:${chosen.map((p) => `${p.index}x${p.quantity}`).join(',')}${windowToken ? `:window-${windowApproval?.asked}` : ''}`
      : null;
  const preview = useErpResource(previewKey, async (signal) =>
    parseReturnPreview(
      await callErpFunction(
        'validateReturn',
        validateReturnPayload(saleId, lines, picks, reason, windowToken),
        signal,
      ),
    ),
  );
  const returnPolicy = useReturnPolicy({
    record,
    saleId,
    reason,
    chosen,
    returnValue: preview.data?.subtotal ?? 0,
  });
  const tookCard = record ? saleTookCard(record) : false;
  const hasCustomer = !!record?.['customer_id'];
  const needsCardConfirm = method === 'original_payment' && tookCard;
  const cardScope = JSON.stringify([windowFor, saleCurrency, preview.data?.net]);
  useEffect(() => {
    setCardDone(false);
    setCardRef('');
  }, [cardScope]);
  const registerId = String(session['register_id'] ?? '');
  const pieces = chosen.reduce((n, p) => n + p.quantity, 0);
  const offline: OfflineReturnContext | null = record
    ? {
        registerId,
        sessionId: String(session.id ?? ''),
        currency: saleCurrency,
        net: preview.data?.net ?? 0,
        summary: `${pieces} ${pieces === 1 ? 'item' : 'items'} · ${String(record['sale_number'] ?? '') || 'sale without a number'}`,
        check: (tokens) =>
          offlineRefund({
            sale: record,
            method,
            preview: preview.data,
            cardRefundConfirmed: needsCardConfirm && cardDone,
            tokens,
            tracked: chosen.some((p) => lines.some((l) => l.index === p.index && !!l.units)),
          }),
        onSaved: onSavedOffline,
      }
    : null;
  const refund = useReturnRefund({ saleId, picks, method, reason: reason.trim(), offline });
  const { busy, error, done, approval } = refund;
  // What the server held as exchange credit: a points share of the sale went back as points.
  const exchangeHeld = done
    ? done.refunds.length > 0
      ? refundedThrough(done.refunds, 'exchange_credit')
      : done.net
    : 0;
  const { queryClient } = useAppRuntime();
  // A refund of this sale still in the offline queue is unknown to the server:
  // refunding more of it now could pay the same goods back twice.
  const waitingQuery = useQuery(
    {
      queryKey: ['erp', 'pos', 'waiting-offline-return', registerId, saleId, done !== null],
      queryFn: () =>
        listOfflineEntries(registerId).then((rows) => saleHasWaitingReturn(rows, saleId)),
      enabled: Boolean(saleId && registerId),
      ...LIVE_QUERY,
    },
    queryClient,
  );
  const waitingOffline = Boolean(saleId && registerId && waitingQuery.data);
  const exchange = useExchangePayout({ session, saleId, onError: refund.setError });
  // Past the return window the refund still goes through: the server asks for
  // the manager's override, and the till shows the refund it allows to confirm.
  const refundBlocked =
    !can('pos:access') ||
    waitingOffline ||
    units.error !== null ||
    (chosen.length > 0 && !preview.data) ||
    (preview.data !== undefined &&
      !preview.data.valid &&
      preview.data.reasonCode !== 'return_window_expired') ||
    (needsCardConfirm && !cardDone);

  const { guard, prompt } = useUnsavedChanges(
    done === null &&
      saleId !== '' &&
      (chosen.length > 0 || notes.trim() !== '' || cardRef.trim() !== ''),
    { title: 'Drop this return?', body: 'The lines you picked and your notes are not kept.' },
  );

  const setPick = (index: number, patch: Partial<ReturnPick>) =>
    setPicks((list) => list.map((p) => (p.index === index ? { ...p, ...patch } : p)));

  const selectAll = (select: boolean) => {
    setPicks((list) =>
      list.map((pick) => {
        const quantity = select
          ? (lines.find((line) => line.index === pick.index)?.returnable ?? 0)
          : 0;
        return { ...pick, quantity, units: quantity === pick.quantity ? pick.units : undefined };
      }),
    );
  };

  const submit = (tokens?: Readonly<Record<string, string>>) => {
    if (busy || refundBlocked) return;
    if (!record || chosen.length === 0) return refund.setError('Choose what comes back.');
    const unsettled = lines.flatMap((line) => {
      const pick = chosen.find((p) => p.index === line.index);
      const problem = pick && returnedUnitsError(line, pick);
      return problem ? [`${line.name}: ${problem}`] : [];
    });
    if (unsettled[0]) return refund.setError(unsettled[0]);
    if (!reason.trim()) return fields.fail('reason', 'Say why the goods come back.');
    fields.clear();
    void refund.refund(
      processReturnPayload({
        saleId,
        session,
        lines,
        picks,
        refundMethod: method,
        reason,
        notes,
        cardRefundConfirmed: needsCardConfirm && cardDone,
        cardRefundReference: cardRef,
        idempotencyKey: '',
      }),
      tokens,
    );
  };

  const reset = () => {
    setSaleId('');
    refund.reset();
    fields.clear();
    setReason(RETURN_REASONS[0]);
    setWindowApproval(null);
    setMethod('original_payment');
    setNotes('');
    setCardDone(false);
    setCardRef('');
  };

  const exchangeCredits = exchange.credit.data && exchange.credit.data.credits.length > 0 && (
    <ExchangeCredits
      summary={exchange.credit.data}
      money={money}
      payingId={exchange.payingId}
      onPayout={(returnId, payoutMethod) => void exchange.payout(returnId, payoutMethod)}
      onRingUpExchange={
        onStartExchange
          ? (credit) => {
              onStartExchange({
                ...credit,
                originalSaleId: saleId,
                customerId:
                  typeof record?.['customer_id'] === 'string' ? record['customer_id'] : undefined,
              });
              onClose();
            }
          : undefined
      }
    />
  );
  const exchangeApproval = exchange.approval && !approval && (
    <ManagerApproval
      key={`exchange:${exchange.approval.need.action}:${exchange.approval.need.amount ?? ''}`}
      need={exchange.approval.need}
      session={session}
      money={money}
      onApproved={exchange.approval.retry}
    />
  );

  const cockpitActive = !done && Boolean(record && returnable?.ok);
  const saleRef = record
    ? String(record['sale_number'] || record['invoice_number'] || '').trim()
    : '';

  return (
    <ErpDialog
      open
      size={cockpitActive ? 'xlarge' : 'large'}
      hue="emerald"
      padded={!cockpitActive}
      onClose={busy ? () => undefined : () => guard(onClose)}
      title={done ? 'Refunded' : saleRef ? `Return · ${saleRef}` : 'Return'}
      subtitle={done ? undefined : 'Scan a receipt or select items to refund or exchange'}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <RotateCcwIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={
        done ? (
          <>
            <Btn variant="quiet" onClick={reset}>
              Another return
            </Btn>
            {onStartExchange &&
            method === 'exchange_credit' &&
            done.returnId &&
            exchangeHeld > 0 ? (
              <>
                <Btn variant="quiet" onClick={onClose}>
                  Back to selling
                </Btn>
                <Btn
                  variant="primary"
                  onClick={() => {
                    onStartExchange({
                      amount: exchangeHeld,
                      returnId: done.returnId!,
                      originalSaleId: saleId,
                      returnNumber: done.number || 'this return',
                      customerId:
                        typeof record?.['customer_id'] === 'string'
                          ? record['customer_id']
                          : undefined,
                    });
                    onClose();
                  }}
                >
                  Ring up exchange · {money(exchangeHeld)}
                </Btn>
              </>
            ) : (
              <Btn variant="primary" onClick={onClose}>
                Back to selling
              </Btn>
            )}
          </>
        ) : record ? (
          <>
            <Btn
              variant="quiet"
              className="me-auto"
              icon={<ArrowLeftIcon className="size-3.5 rtl:-scale-x-100" />}
              onClick={() => guard(reset)}
              disabled={busy}
            >
              Other sale
            </Btn>
            <Btn
              variant="danger"
              onClick={() => submit()}
              loading={busy}
              disabled={chosen.length === 0 || refundBlocked}
            >
              {busy
                ? 'Refunding…'
                : preview.data?.valid
                  ? `Refund ${money(preview.data.net)}`
                  : 'Refund'}
            </Btn>
          </>
        ) : undefined
      }
    >
      {done ? (
        <ReturnDone done={done} money={money} />
      ) : !saleId ? (
        <FindSale session={session} currency={currency} onPick={setSaleId} />
      ) : sale.error && !record ? (
        <LoadFailed what="the sale" error={sale.error} onRetry={sale.reload} />
      ) : !record ? (
        <Skeleton className="h-48 w-full" ariaLabel="Loading the sale" />
      ) : !returnable?.ok ? (
        // A sale returned in full may still hold exchange credit to give back.
        <div className="flex flex-col gap-3">
          {exchange.paidOut && <PaidOutCredit paid={exchange.paidOut} money={money} />}
          {exchangeCredits}
          {error && <ErpFormError>{error}</ErpFormError>}
          {exchangeApproval}
          <EmptyState
            className="py-8"
            icon={<ReceiptTextIcon />}
            title={
              exchangeCredits || exchange.paidOut
                ? 'No goods left to bring back'
                : 'This sale cannot take a return'
            }
            hint={returnable?.why ?? ''}
          />
        </div>
      ) : (
        <form
          ref={fields.formRef}
          noValidate
          className="grid grid-cols-1 divide-y divide-edge lg:grid-cols-[minmax(0,1fr)_minmax(0,22rem)] lg:divide-x lg:divide-y-0"
          onSubmit={(e) => {
            e.preventDefault();
            if (!busy && !refundBlocked) submit();
          }}
        >
          <div className="flex flex-col gap-3 p-4">
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
              {String(record['customer_name'] ?? '') || 'Walk-in customer'} · paid{' '}
              <strong className="erp-num text-ink">{money(Number(record['total']) || 0)}</strong>
            </p>
            {giftCardLines > 0 && (
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{GIFT_CARDS_NOT_RETURNABLE}</p>
            )}
            {exchange.paidOut && <PaidOutCredit paid={exchange.paidOut} money={money} />}
            {exchangeCredits}
            <ReturnPolicyNote policy={returnPolicy.data} />
            {units.error && (
              <LoadFailed
                quiet
                what="unit settings for these products"
                error={units.error}
                onRetry={units.reload}
              />
            )}
            <ReturnLineList
              lines={lines}
              picks={picks}
              units={units.data}
              money={money}
              onChange={setPick}
              onSelectAll={selectAll}
            />
          </div>

          <div className="flex flex-col gap-3 bg-panel2/30 p-4">
            {waitingOffline && !error && (
              <ErpFormError>
                A refund of this sale is waiting in the offline queue. Sync the queue before
                refunding more of it.
              </ErpFormError>
            )}
            {error && <ErpFormError>{error}</ErpFormError>}
            {exchangeApproval}
            {approval && (
              <ManagerApproval
                key={`${approval.action}:${approval.amount ?? ''}`}
                need={approval}
                session={session}
                reason={reason}
                money={money}
                onApproved={(token) => {
                  const tokens = refund.approve(approval.tokenField, token);
                  if (approval.action !== 'return_window_override') return submit(tokens);
                  setWindowApproval((last) => ({
                    covers: windowFor,
                    token,
                    asked: (last?.asked ?? 0) + 1,
                  }));
                }}
              />
            )}
            <Field dense label="Reason" required error={fields.errorOf('reason')}>
              <TextInput
                placeholder="Wrong size"
                list={reasonList}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </Field>
            <datalist id={reasonList}>
              {RETURN_REASONS.map((r) => (
                <option key={r} value={r} />
              ))}
            </datalist>
            <Segments<RefundMethod>
              label="Refund to"
              value={method}
              onChange={setMethod}
              options={[
                { value: 'original_payment', label: 'How they paid' },
                { value: 'cash', label: 'Cash' },
                ...(hasCustomer ? [{ value: 'store_credit' as const, label: 'Store credit' }] : []),
                ...(onStartExchange
                  ? [{ value: 'exchange_credit' as const, label: 'Exchange' }]
                  : []),
              ]}
            />
            {needsCardConfirm && chosen.length > 0 && preview.data && (
              <CardRefundConfirm
                done={cardDone}
                reference={cardRef}
                onDone={setCardDone}
                onReference={setCardRef}
              />
            )}
            <Field dense label="Notes">
              <TextInput
                placeholder="Tags still on, box opened."
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
              />
            </Field>
            {windowToken && preview.data?.valid && (
              <p role="status" className={cn(chromeText.sm, 'm-0 text-ink')}>
                A manager let this return in. Check the refund, then confirm it.
              </p>
            )}
            {chosen.length > 0 && (
              <RefundPreview
                preview={preview.data}
                error={preview.error}
                money={money}
                onRetry={preview.reload}
              />
            )}
          </div>
        </form>
      )}
      {prompt}
    </ErpDialog>
  );
}
