import { useToast } from '@linearbits/sdk/ui';
import type { CartLine } from '../lib/cart';
import type { PayWith } from './OrderPay';
import type { SellPanel } from './SellPanels';
import type { useAgeCheck } from './useAgeCheck';
import type { useCheckout } from './useCheckout';
import type { useLineKeypad } from './useLineKeypad';
import type { useLineUnits } from './useLineUnits';
import { usePayWhenPriced } from './usePayWhenPriced';

/**
 * Opening payment, once nothing about the order is left to settle: a quantity
 * half typed, a price on its way, the buyer's age, then the serial numbers
 * and batches of its lines. What is missing is asked for instead.
 */
export function useStartPayment({
  sale,
  lines,
  selected,
  keypad,
  priced,
  problem,
  covered,
  age,
  units,
  checkout,
  onPanel,
}: {
  readonly sale: number;
  readonly lines: readonly CartLine[];
  readonly selected: CartLine | null;
  readonly keypad: ReturnType<typeof useLineKeypad>;
  readonly priced: boolean;
  /** Why the order cannot be paid now. */
  readonly problem: string | null;
  readonly covered: boolean;
  readonly age: ReturnType<typeof useAgeCheck>;
  readonly units: ReturnType<typeof useLineUnits>;
  readonly checkout: Pick<ReturnType<typeof useCheckout>, 'startPayment'>;
  readonly onPanel: (panel: SellPanel | null) => void;
}) {
  const toast = useToast();
  const start = (panel: SellPanel) => {
    if (age.stopsPayment()) return onPanel(null);
    if (units.blocked) return;
    const line = units.unsettled();
    if (line) return onPanel({ kind: 'units', key: line.key });
    checkout.startPayment();
    onPanel(panel);
  };
  const next = usePayWhenPriced({
    sale,
    priced,
    blocked: covered || !!problem || lines.length === 0,
    onPay: (method) => start({ kind: 'pay', method }),
  });
  return {
    waiting: next.waiting,
    open: (method?: PayWith) => {
      if (lines.length === 0) return;
      if (selected && keypad.pending !== null) {
        toast.push(
          `How many ${selected.name}? Type a number, or delete once more to take it off.`,
          'warn',
        );
        return;
      }
      keypad.reset();
      if (priced) start({ kind: 'pay', method });
      else if (!problem) next.wait(method);
    },
    /** One guest's share of a split check. */
    openShare: (initialAmount: string) => {
      if (priced && lines.length > 0) start({ kind: 'pay', initialAmount });
    },
  };
}
