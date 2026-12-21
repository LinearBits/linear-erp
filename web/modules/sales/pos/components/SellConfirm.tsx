import type { ComponentProps } from 'react';
import { ConfirmDialog } from '@erp/components/Sheet';
import { parkedTitle, type ParkedCart } from '../lib/parked';

export type SellConfirming =
  | { readonly kind: 'clear' }
  | { readonly kind: 'drop'; readonly cart: ParkedCart };

/** Asks before an order goes for good: the one in hand, or a parked one. */
export function SellConfirm({
  confirming,
  hasExchange,
  restoreFocusTo,
  onDrop,
  onClear,
  onClose,
}: {
  readonly confirming: SellConfirming | null;
  readonly hasExchange: boolean;
  readonly restoreFocusTo: ComponentProps<typeof ConfirmDialog>['restoreFocusTo'];
  readonly onDrop: (cart: ParkedCart) => void;
  readonly onClear: () => void;
  readonly onClose: () => void;
}) {
  const parked = confirming?.kind === 'drop' ? confirming.cart : null;
  return (
    <ConfirmDialog
      open={confirming !== null}
      title={parked ? 'Discard this parked cart?' : 'Clear the cart?'}
      body={
        parked
          ? `${parkedTitle(parked)} is removed from the parked carts for good.`
          : `Every line, the discount, and the customer come off this sale.${
              hasExchange
                ? ' The exchange credit stays on the receipt it came from: open Return to use it or give it back.'
                : ''
            }`
      }
      confirmLabel={parked ? 'Discard' : 'Clear cart'}
      restoreFocusTo={restoreFocusTo}
      onConfirm={() => {
        if (parked) onDrop(parked);
        else onClear();
        onClose();
      }}
      onClose={onClose}
    />
  );
}
