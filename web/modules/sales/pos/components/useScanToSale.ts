import { useEffect, useEffectEvent, useLayoutEffect, useRef } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { packLabel } from '@erp/kit/itemUnits';
import { getEntity } from '@erp-platform/api/client';
import { currentSelection } from '@erp-platform/api/session';
import { kgIn, lineQuantityLabel, measuredUnit } from '../lib/measured';
import { isLikelyOfflineError } from '../lib/offlineQueue';
import { lookupCode } from '../lib/posApi';
import { lookupSnapshotBarcode, readPosSnapshot } from '../lib/posSnapshot';
import { parseScaleBarcode, scanMatchOf, serialOutText } from '../lib/scanner';
import { useScanGuard, useWedgeScanner } from '../lib/useTillDevice';
import { errorText } from '../lib/errors';
import { variantsOf, type PickedItem } from './ProductSearch';

export interface ScannedItem extends PickedItem {
  readonly quantity?: number | undefined;
  /** The serial number scanned: that unit is sold. */
  readonly serial?: string | undefined;
}

/**
 * What a barcode scan does at the till while no panel is open: sell the
 * product or variant it names (including GS1/scale variable-weight barcodes),
 * attach the customer on a loyalty card, apply a coupon, or say how to redeem
 * a gift card. A product with variants waits for the variant.
 *
 * With a panel open nothing is sold, and nothing is typed into its amounts
 * either: the cashier is told, unless the panel can give way to the next sale.
 */
export function useScanToSale({
  enabled,
  covered = false,
  makeWay,
  onMissed,
  saleKey,
  onItem,
  onCustomer,
  onCoupon,
  onSale,
  onScanned,
}: {
  readonly enabled: boolean;
  /** A panel is over the till. */
  readonly covered?: boolean;
  /** Closes a panel that is only waiting to be dismissed (a receipt); false keeps it. */
  readonly makeWay?: (() => boolean) | undefined;
  /** Told, to say over the panel, that a scan was not sold. */
  readonly onMissed?: ((message: string) => void) | undefined;
  readonly saleKey?: string;
  readonly onItem: (item: ScannedItem) => void;
  readonly onCustomer: (customerId: string) => void;
  readonly onCoupon?: ((code: string) => void) | undefined;
  /** Opened when a printed receipt barcode is scanned at the till. */
  readonly onSale?: ((saleId: string) => void) | undefined;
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
  const sayPack = (pack: { readonly name: string; readonly units: number }, item: string) =>
    toast.push(`Added ${packLabel(pack)} × ${item}`, 'success');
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
      let weighedKg: number | undefined;
      if (match.kind === 'none') {
        const scale = parseScaleBarcode(code);
        if (scale) {
          match = scanMatchOf(await lookupCode(scale.blank), scale.blank);
          if (!isCurrent()) return true;
          if (match.kind === 'none') {
            match = scanMatchOf(await lookupCode(scale.plu), scale.plu);
            if (!isCurrent()) return true;
          }
          if (match.kind === 'product') weighedKg = scale.weightKg;
        }
      }
      if (match.kind === 'product') {
        const { pack } = match;
        const quantityOf = (product: Awaited<ReturnType<typeof getEntity>>) =>
          weighedKg === undefined
            ? pack?.units
            : kgIn(measuredUnit(product['unit_of_measure']), weighedKg);
        if (match.variantId) {
          const [product, variant] = await Promise.all([
            getEntity('Product', match.productId),
            getEntity('ProductVariant', match.variantId),
          ]);
          if (!isCurrent()) return true;
          onItem({ product, variant, quantity: quantityOf(product), serial: match.serial });
          if (pack) sayPack(pack, pickRecordLabel(variant));
          return true;
        }
        const [product, variants] = await Promise.all([
          getEntity('Product', match.productId),
          variantsOf(match.productId),
        ]);
        if (!isCurrent()) return true;
        if (variants.length > 0) {
          if (quietMiss()) return false;
          toast.push(
            `${pickRecordLabel(product)} has variants: scan the variant, or pick it in the list.`,
            'warn',
          );
          return true;
        }
        const quantity = quantityOf(product);
        onItem({ product, variant: null, quantity, serial: match.serial });
        if (pack) {
          sayPack(pack, pickRecordLabel(product));
        } else if (quantity !== undefined) {
          toast.push(
            `Added ${lineQuantityLabel({ quantity, unit: String(product['unit_of_measure'] ?? '') })} × ${pickRecordLabel(product)}`,
            'success',
          );
        }
      } else if (match.kind === 'serial_out') {
        toast.push(serialOutText(match), 'warn');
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
      } else if (match.kind === 'sale') {
        if (onSale) {
          onSale(match.saleId);
          toast.push(`Opened receipt ${match.label}`, 'info');
        } else {
          toast.push(`Receipt scanned: ${match.label}`, 'info');
        }
      } else if (match.kind === 'invoice') {
        toast.push(`Invoice scanned: ${match.label}`, 'info');
      } else {
        if (quietMiss()) return false;
        toast.push(`Nothing has the code ${code}.`, 'warn');
      }
    } catch (err) {
      if (isCurrent() && isLikelyOfflineError(err)) {
        const sel = currentSelection();
        if (sel?.tenantId) {
          const snap = await readPosSnapshot({
            tenantId: sel.tenantId,
            companyId: sel.companyId ?? '',
            registerId: 'shared',
          });
          if (!isCurrent()) return true;
          const catalog = snap?.catalog;
          const scale = parseScaleBarcode(code);
          const exact = lookupSnapshotBarcode(catalog, code);
          const hit =
            exact ??
            (scale &&
              (lookupSnapshotBarcode(catalog, scale.blank) ??
                lookupSnapshotBarcode(catalog, scale.plu)));
          if (hit) {
            const name = pickRecordLabel(hit.variant ?? hit.product);
            if (!hit.variant && catalog?.variants.some((v) => v['product_id'] === hit.product.id)) {
              if (quietMiss()) return false;
              toast.push(`${name} has variants: scan the variant, or pick it in the list.`, 'warn');
              return true;
            }
            const quantity =
              exact || !scale
                ? hit.pack?.units
                : kgIn(measuredUnit(hit.product['unit_of_measure']), scale.weightKg);
            onItem({
              product: hit.product,
              variant: hit.variant,
              ...(quantity === undefined ? {} : { quantity }),
            });
            if (hit.pack) sayPack(hit.pack, name);
            return true;
          }
          if (catalog?.completeAt) {
            if (quietMiss()) return false;
            toast.push(`Nothing has the code ${code}.`, 'warn');
            return true;
          }
        }
      }
      if (isCurrent()) toast.push(errorText(err, 'The scan could not be looked up.'), 'error');
    } finally {
      if (scope.current.epoch === epoch) scope.current.pending -= 1;
    }
    return true;
  };
  useWedgeScanner((code) => void onScan(code), enabled);
  /** A scan that dismissed the panel, sold once the till is clear. */
  const held = useRef<string | null>(null);
  useScanGuard((code) => {
    if (makeWay?.()) held.current = code;
    else onMissed?.('That scan was not added. Finish or close this first, then scan again.');
  }, covered);
  const sellHeld = useEffectEvent(() => {
    const code = held.current;
    held.current = null;
    if (code) void onScan(code);
  });
  useEffect(() => {
    if (enabled) sellHeld();
  }, [enabled]);
  return {
    lookupTyped: (code: string, quiet: () => boolean = () => true) => onScan(code, quiet),
  };
}
