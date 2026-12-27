import { useMemo } from 'react';
import { useHref } from 'react-router-dom';
import { useToast } from '@linearbits/sdk/ui';
import { ERP_PATHS } from '@erp/erpPaths';
import { useErpBootstrap, useErpCompany } from '@erp/hooks/useErpSession';
import type { ErpRecord } from '@erp/kit/entity';
import type { CartLine, CartTotals } from '../lib/cart';
import type { DisplayOffer } from '../lib/customerDisplay';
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
  giftCards,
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
  /** The till sells gift cards, so the welcome screen may offer them. */
  readonly giftCards: boolean;
  readonly taxIncluded: boolean;
  readonly currency: string;
  readonly customerName: string;
  readonly receipt: SaleReceipt | null;
  readonly lines: readonly CartLine[];
  readonly paying: boolean;
  readonly units: readonly number[];
  readonly totals: CartTotals | null;
}): () => void {
  const href = useHref(`${ERP_PATHS.posCustomerScreen}?register=${encodeURIComponent(registerId)}`);
  const toast = useToast();
  const shopName = useErpCompany()?.name ?? '';
  const loyalty = useErpBootstrap().data?.enabledModules.has('loyalty') === true;
  const offers = useMemo<readonly DisplayOffer[]>(
    () => [
      ...(loyalty ? (['loyalty'] as const) : []),
      ...(giftCards ? (['gift-cards'] as const) : []),
    ],
    [loyalty, giftCards],
  );
  const display = useMemo(
    () =>
      session && registerId
        ? displayDraftOf({
            registerId,
            registerName: String(session['register_name'] ?? ''),
            shopName,
            offers,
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
      shopName,
      offers,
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
  return () => {
    const opened = window.open(
      href,
      `customer-display-${registerId}`,
      'popup,width=1024,height=768',
    );
    if (!opened) {
      toast.push(
        'The browser blocked the customer display. Allow pop-ups for this site, then try again.',
        'error',
      );
    }
  };
}
