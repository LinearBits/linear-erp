import { useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { MailIcon, PackageOpenIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction } from '@erp-platform/api/client';
import { ButtonLink } from '@erp/components/ButtonLink';
import { Timestamp } from '@erp/components/Timestamp';
import { errorText } from '../lib/format';
import { approvalHint, AWAITING_GOODS, isLate } from '../lib/procurement';
import { refreshPurchasing } from '../lib/refresh';

/** The purchase order's page, with its lines, receipts and bills. */
export const orderPath = (id: string) =>
  `${erpModulePath('purchasing', 'order')}?id=${encodeURIComponent(id)}`;

/** What an order card or row needs from the hub: names, outcomes and what the viewer may do. */
export interface OrderContext {
  readonly today: string;
  readonly currency: string | undefined;
  readonly supplierName: (supplierId: string) => string | undefined;
  readonly approveOutcome: (orderId: string) => string | undefined;
  readonly canReceive: boolean;
  readonly canEmail: boolean;
  readonly canSeeSuppliers: boolean;
}

/** One open order on the board: number, total, supplier, when it is due, and its next step. */
export function OrderCard({
  order,
  context,
}: {
  readonly order: ErpRecord;
  readonly context: OrderContext;
}) {
  const toast = useToast();
  const [sending, setSending] = useState(false);
  const inFlight = useRef(false);
  const [sent, setSent] = useState(false);
  const id = String(order.id);
  const status = str(order['status']);
  const late = isLate(order, context.today);
  const supplierId = str(order['supplier_id']);
  const expected = isoDayOf(order['expected_at']);
  const outcome = context.approveOutcome(id);
  const canEmail = context.canEmail && status === 'approved' && !sent;
  const canReceive = context.canReceive && AWAITING_GOODS.has(status);
  const email = async () => {
    if (!canEmail || inFlight.current) return;
    inFlight.current = true;
    setSending(true);
    try {
      const result = await callErpFunction<{ to?: string }>('emailPurchaseOrder', {
        purchase_order_id: id,
      });
      toast.push(`Order emailed${result?.to ? ` to ${result.to}` : ''}`, 'success');
      setSent(true);
      refreshPurchasing();
    } catch (err) {
      toast.push(errorText(err, 'The order was not emailed.'), 'error');
    } finally {
      inFlight.current = false;
      setSending(false);
    }
  };
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-baseline gap-2">
        <Link
          to={orderPath(id)}
          className={cn(
            chromeText.sm,
            focusRing,
            'min-w-0 flex-1 truncate font-semibold text-ink hover:underline',
          )}
        >
          {str(order['order_number']) || 'Purchase order'}
        </Link>
        <span className={cn(chromeText.sm, 'erp-num shrink-0 font-medium text-ink')}>
          {formatMoney(num(order['total']), str(order['currency']) || context.currency)}
        </span>
      </div>
      {context.canSeeSuppliers && supplierId && (
        <Link
          to={erpModulePath('purchasing', `suppliers/${supplierId}`)}
          className={cn(
            chromeText.xs,
            focusRing,
            'truncate text-ink2 hover:text-ink hover:underline',
          )}
        >
          {context.supplierName(supplierId) ?? 'Supplier'}
        </Link>
      )}
      {expected && (
        <span className={cn(chromeText.xs, late ? 'font-medium text-bad' : 'text-ink3')}>
          {late ? 'Late · expected ' : 'Expected '}
          <Timestamp value={expected} show="short" />
        </span>
      )}
      {outcome && (status === 'draft' || status === 'submitted') && (
        <span className={cn(chromeText.tight, 'text-ink3')}>{approvalHint(outcome)}</span>
      )}
      {(canEmail || canReceive) && (
        <div data-print="hide" className="mt-1 flex flex-wrap gap-1">
          {canEmail && (
            <Btn
              variant="quiet"
              size="xs"
              loading={sending}
              icon={<MailIcon className="size-3" />}
              onClick={() => void email()}
            >
              Email supplier
            </Btn>
          )}
          {canReceive && (
            <ButtonLink
              variant="quiet"
              size="xs"
              to={`${erpModulePath('inventory', 'receive')}?order=${encodeURIComponent(id)}`}
              icon={<PackageOpenIcon aria-hidden="true" className="size-3" />}
            >
              Receive
            </ButtonLink>
          )}
        </div>
      )}
    </div>
  );
}
