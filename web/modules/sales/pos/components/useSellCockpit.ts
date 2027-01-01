import { useEffect, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import type { CartLine, CartTotals } from '../lib/cart';
import { errorText } from '../lib/errors';
import { printerManager } from '../lib/hardware/printerManager';
import { playPosCue, type PosSoundCue } from '../lib/posSound';
import { cartLineOf } from '../lib/saleLine';
import { summarizeTenders, type TenderEntry } from '../lib/tender';
import { usePosTerminalPrefs } from '../lib/usePosTerminalPrefs';
import { variantsOf } from './ProductSearch';
import type { SellPanel } from './SellPanels';
import type { useAgeCheck } from './useAgeCheck';
import type { useCheckout } from './useCheckout';
import type { useLineUnits } from './useLineUnits';

export interface VariantSwapTarget {
  readonly line: CartLine;
  readonly product: ErpRecord;
  readonly variants: readonly ErpRecord[];
}

/**
 * Coordinates the Precision Retail Cockpit extras for `SellPage`:
 * per-register terminal preferences, audio cues, 1-tap Fast Exact Cash checkout,
 * mid-shift Till Command Switcher, in-cart Variant Swap, and F10 Cash Drawer kick.
 */
export function useSellCockpit({
  registerId,
  lines,
  totals,
  priced,
  problem,
  decimals,
  money,
  hasOnlineOrder,
  hasExchangeCredit,
  cashAccepted,
  age,
  lineUnits,
  checkout,
  onSetPanel,
  onNewSale,
  onChangeLine,
}: {
  readonly registerId: string;
  readonly lines: readonly CartLine[];
  readonly totals: CartTotals | null;
  readonly priced: boolean;
  readonly problem: string | null;
  readonly decimals: number;
  readonly money: (n: number) => string;
  readonly hasOnlineOrder: boolean;
  readonly hasExchangeCredit: boolean;
  readonly cashAccepted: boolean;
  readonly age: ReturnType<typeof useAgeCheck>;
  readonly lineUnits: ReturnType<typeof useLineUnits>;
  readonly checkout: ReturnType<typeof useCheckout>;
  readonly onSetPanel: (panel: SellPanel | null) => void;
  readonly onNewSale: (next?: SellPanel | null) => void;
  readonly onChangeLine: (oldKey: string, next: CartLine) => void;
}) {
  const toast = useToast();
  const terminalPrefs = usePosTerminalPrefs(registerId);
  const { prefs } = terminalPrefs;
  const [switcherOpen, setSwitcherOpen] = useState(false);
  const [variantSwap, setVariantSwap] = useState<VariantSwapTarget | null>(null);
  const [fastCashBusy, setFastCashBusy] = useState(false);
  const fastCashPendingRef = useRef(false);
  const lastReceiptRef = useRef<unknown>(null);

  const playCue = (cue: PosSoundCue) => {
    playPosCue(cue, prefs.soundEnabled);
  };

  // Play sale-done audio whenever a non-fast-cash receipt arrives.
  useEffect(() => {
    if (checkout.receipt && checkout.receipt !== lastReceiptRef.current) {
      lastReceiptRef.current = checkout.receipt;
      if (!fastCashPendingRef.current) {
        playPosCue('sale-done', prefs.soundEnabled);
      }
    }
  }, [checkout.receipt, prefs.soundEnabled]);

  // Settle Fast Exact Cash once checkout finishes or needs intervention.
  useEffect(() => {
    if (!fastCashPendingRef.current || checkout.busy) return;
    if (checkout.receipt) {
      fastCashPendingRef.current = false;
      setFastCashBusy(false);
      playPosCue('sale-done', prefs.soundEnabled);
      const ref = checkout.receipt.invoiceNumber
        ? ` · ${checkout.receipt.invoiceNumber}`
        : checkout.receipt.offline
          ? ' · Saved offline'
          : '';
      toast.push(
        `Exact cash complete${ref} (${money(checkout.receipt.total)}). Press F8 for receipt.`,
        'success',
      );
      onNewSale(null);
      return;
    }
    if (checkout.approval || checkout.payError || checkout.unsettled) {
      fastCashPendingRef.current = false;
      setFastCashBusy(false);
      playPosCue('alert', prefs.soundEnabled);
      onSetPanel({ kind: 'pay', method: 'cash' });
    }
  }, [
    checkout.busy,
    checkout.receipt,
    checkout.approval,
    checkout.payError,
    checkout.unsettled,
    money,
    onNewSale,
    onSetPanel,
    prefs.soundEnabled,
    toast,
  ]);

  const fastCashEligible =
    cashAccepted &&
    lines.length > 0 &&
    priced &&
    !problem &&
    !hasOnlineOrder &&
    !hasExchangeCredit &&
    (totals?.total ?? 0) > 0;

  const runFastCash = () => {
    if (!fastCashEligible || !totals || checkout.busy || fastCashPendingRef.current) return;
    if (age.stopsPayment()) {
      onSetPanel(null);
      return;
    }
    const unsettledUnit = lineUnits.unsettled();
    if (unsettledUnit) {
      onSetPanel({ kind: 'units', key: unsettledUnit.key });
      return;
    }
    const entries: readonly TenderEntry[] = [
      { id: 'fast-cash', method: 'cash', amount: totals.total },
    ];
    const summary = summarizeTenders(totals.total, entries, decimals, money);
    if (!summary.ready) {
      onSetPanel({ kind: 'pay', method: 'cash' });
      return;
    }
    fastCashPendingRef.current = true;
    setFastCashBusy(true);
    void checkout.complete(entries, summary, '', 0);
  };

  const startVariantSwap = async (lineKey: string) => {
    const line = lines.find((l) => l.key === lineKey);
    if (!line || !line.productId || line.isCustom) return;
    try {
      const [prodRes, variants] = await Promise.all([
        listEntities('Product', { filter: { id: line.productId }, limit: 1 }),
        variantsOf(line.productId),
      ]);
      if (variants.length <= 1) {
        toast.push('This product has no other active variants to swap to.', 'info');
        return;
      }
      const product =
        prodRes.items[0] ?? ({ id: line.productId, name: line.name } as ErpRecord);
      setVariantSwap({ line, product, variants });
    } catch (err) {
      toast.push(errorText(err, 'Could not load variants for this item.'), 'warn');
    }
  };

  const applyVariantSwap = (variant: ErpRecord) => {
    if (!variantSwap) return;
    const { line, product } = variantSwap;
    const rebuilt = cartLineOf({ product, variant, quantity: line.quantity });
    onChangeLine(line.key, {
      ...rebuilt,
      discount: line.discount ?? null,
      note: line.note,
      modifiers: line.modifiers,
      course: line.course,
      seatNumber: line.seatNumber,
      kitchenNotes: line.kitchenNotes,
    });
    playCue('tap');
    setVariantSwap(null);
  };

  const openDrawer = () => {
    if (!printerManager.isConnected()) {
      toast.push('Connect a receipt printer in Devices to kick the cash drawer.', 'info');
      return;
    }
    void printerManager
      .openDrawer('pin2')
      .then(() => toast.push('Cash drawer opened', 'success'))
      .catch((e: unknown) => toast.push(errorText(e, 'Could not open the cash drawer.'), 'error'));
  };

  return {
    prefs,
    toggleFavorite: terminalPrefs.toggleFavorite,
    setCatalogDensity: terminalPrefs.setCatalogDensity,
    setCartSide: terminalPrefs.setCartSide,
    setSoundEnabled: terminalPrefs.setSoundEnabled,
    setSafeDropThreshold: terminalPrefs.setSafeDropThreshold,
    switcherOpen,
    setSwitcherOpen,
    variantSwap,
    startVariantSwap,
    applyVariantSwap,
    closeVariantSwap: () => setVariantSwap(null),
    fastCashEligible,
    fastCashBusy,
    runFastCash,
    playCue,
    openDrawer,
  };
}
