import { useLayoutEffect, useRef } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { getEntity } from '@erp-platform/api/client';
import { lineQuantityLabel } from '../lib/measured';
import { lookupCode } from '../lib/posApi';
import { parseScaleBarcode, scanMatchOf } from '../lib/scanner';
import { useWedgeScanner } from '../lib/useTillDevice';
import { errorText } from '../lib/errors';
import { variantsOf, type PickedItem } from './ProductSearch';

export interface ScannedItem extends PickedItem {
  readonly quantity?: number | undefined;
}

/**
 * What a barcode scan does at the till while no panel is open: sell the
 * product or variant it names (including GS1/scale variable-weight barcodes),
 * attach the customer on a loyalty card, apply a coupon, or say how to redeem
 * a gift card. A product with variants waits for the variant.
 */
export function useScanToSale({
  enabled,
  saleKey,
  onItem,
  onCustomer,
  onCoupon,
  onScanned,
}: {
  readonly enabled: boolean;
  readonly saleKey?: string;
  readonly onItem: (item: ScannedItem) => void;
  readonly onCustomer: (customerId: string) => void;
  readonly onCoupon?: ((code: string) => void) | undefined;
  /** Every scan, before it is looked up (clears a code the scanner typed into a field). */
  readonly onScanned: () => void;
}): {
  /** Sells a code typed into the search; false when the search should show it instead. */
  readonly lookupTyped: (code: string, quiet?: () => boolean) => Promise<boolean>;
} {
  const toast = useToast();
  const scope = useRef({ enabled, saleKey, epoch: 0, mounted: false, pending: 0 });
  useLayoutEffect(() => {
    const current = scope.current;
    current.mounted = true;
    return () => {
      current.mounted = false;
      current.epoch += 1;
      current.pending = 0;
    };
  }, []);
  useLayoutEffect(() => {
    const current = scope.current;
    if (current.enabled === enabled && current.saleKey === saleKey) return;
    current.enabled = enabled;
    current.saleKey = saleKey;
    current.epoch += 1;
    if (current.pending > 0) {
      current.pending = 0;
      toast.push(
        'A pending scan was cancelled because the sale changed. Scan the item again.',
        'warn',
      );
    }
  }, [enabled, saleKey, toast]);
  /**
   * Resolves false when nothing has the code, or it names a product with
   * variants, and `quietMiss` holds then: the toast is skipped, so the search
   * shows them. Asked at the miss, so a code the box can no longer take back
   * (the next one is already typed) is still reported.
   */
  const onScan = async (code: string, quietMiss: () => boolean = () => false): Promise<boolean> => {
    if (!scope.current.enabled || !scope.current.mounted) return false;
    const epoch = scope.current.epoch;
    const isCurrent = () =>
      scope.current.mounted && scope.current.enabled && scope.current.epoch === epoch;
    scope.current.pending += 1;
    onScanned();
    try {
      let match = scanMatchOf(await lookupCode(code), code);
      if (!isCurrent()) return true;
      let scannedQty: number | undefined;
      if (match.kind === 'none') {
        const scale = parseScaleBarcode(code);
        if (scale) {
          match = scanMatchOf(await lookupCode(scale.blank), scale.blank);
          if (!isCurrent()) return true;
          if (match.kind === 'none') {
            match = scanMatchOf(await lookupCode(scale.plu), scale.plu);
            if (!isCurrent()) return true;
          }
          if (match.kind === 'product') scannedQty = scale.weightKg;
        }
      }
      if (match.kind === 'product') {
        const product = await getEntity('Product', match.productId);
        if (!isCurrent()) return true;
        if (match.variantId) {
          const variant = await getEntity('ProductVariant', match.variantId);
          if (!isCurrent()) return true;
          onItem({ product, variant, quantity: scannedQty });
          return true;
        }
        const variants = await variantsOf(match.productId);
        if (!isCurrent()) return true;
        if (variants.length > 0) {
          if (quietMiss()) return false;
          toast.push(
            `${pickRecordLabel(product)} has variants: scan the variant, or pick it in the list.`,
            'warn',
          );
          return true;
        }
        onItem({ product, variant: null, quantity: scannedQty });
        if (scannedQty !== undefined) {
          toast.push(
            `Added ${lineQuantityLabel({ quantity: scannedQty, unit: String(product['unit_of_measure'] ?? '') })} × ${pickRecordLabel(product)}`,
            'success',
          );
        }
      } else if (match.kind === 'customer') {
        onCustomer(match.customerId);
        toast.push(`Customer: ${match.label || 'added to the sale'}`, 'success');
      } else if (match.kind === 'coupon') {
        if (onCoupon) {
          onCoupon(match.code);
        } else {
          toast.push(`Coupon scanned: ${match.code}`, 'info');
        }
      } else if (match.kind === 'giftcard') {
        toast.push('A gift card: take payment and choose Gift card to redeem it.', 'info');
      } else {
        if (quietMiss()) return false;
        toast.push(`Nothing has the code ${code}.`, 'warn');
      }
    } catch (err) {
      if (isCurrent()) toast.push(errorText(err, 'The scan could not be looked up.'), 'error');
    } finally {
      if (scope.current.epoch === epoch) scope.current.pending -= 1;
    }
    return true;
  };
  useWedgeScanner((code) => void onScan(code), enabled);
  return {
    lookupTyped: (code: string, quiet: () => boolean = () => true) => onScan(code, quiet),
  };
}
