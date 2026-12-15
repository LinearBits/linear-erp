import { useMemo } from 'react';
import { useHref } from 'react-router-dom';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import type { CartLine, CartTotals } from '../lib/cart';
import { displayDraftOf } from '../lib/sellDisplay';
import { useDisplayPublisher } from '../lib/useDisplayChannel';
import type { SaleReceipt } from './PaymentParts';

/**
 * The shopper-facing screen follows this till over a BroadcastChannel: the
 * sale is published as it is rung up, and the returned call opens the display
 * for this register in its own window.
 */
export function useSellDisplay({
  session,
  registerId,
  taxIncluded,
  currency,
  customerName,
  receipt,
  lines,
  paying,
  units,
  totals,
}: {
  readonly session: ErpRecord | null;
  readonly registerId: string;
  readonly taxIncluded: boolean;
  readonly currency: string;
  readonly customerName: string;
  readonly receipt: SaleReceipt | null;
  readonly lines: readonly CartLine[];
  readonly paying: boolean;
  readonly units: readonly number[];
  readonly totals: CartTotals | null;
}): () => void {
  const href = useHref(
    `${erpModulePath('pos', 'customer-display')}?register=${encodeURIComponent(registerId)}`,
  );
  const display = useMemo(
    () =>
      session && registerId
        ? displayDraftOf({
            registerId,
            registerName: String(session['register_name'] ?? ''),
            cashierName: String(session['cashier_name'] ?? ''),
            taxIncluded,
            currency,
            customerName,
            receipt,
            lines,
            paying,
            units,
            totals,
          })
        : null,
    [
      session,
      registerId,
      taxIncluded,
      currency,
      customerName,
      receipt,
      lines,
      paying,
      units,
      totals,
    ],
  );
  useDisplayPublisher(registerId || null, display);
  return () => window.open(href, `customer-display-${registerId}`, 'popup,width=1024,height=768');
}
