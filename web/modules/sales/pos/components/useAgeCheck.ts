import { useState } from 'react';
import { orderMinAge } from '../lib/ageCheck';
import type { CartLine } from '../lib/cart';

/** Stands for the age question where the till tells its panels apart. */
export const AGE_ASKED = {};

/**
 * The buyer's age check for the order in hand, asked once: again only when a
 * line needs a higher age than was checked, and never carried to another
 * order (`sale`). Put off, it is asked again before payment.
 */
export function useAgeCheck({
  sale,
  lines,
}: {
  readonly sale: number;
  readonly lines: readonly CartLine[];
}) {
  const [state, setState] = useState({ sale, checked: 0, putOff: 0 });
  const { checked, putOff } = state.sale === sale ? state : { checked: 0, putOff: 0 };
  const minAge = orderMinAge(lines);
  const needed = minAge > checked;
  return {
    minAge,
    /** The age the cashier saw proof of, sent with the sale; 0 when none was needed. */
    verifiedAge: minAge > 0 ? checked : 0,
    asking: needed && minAge > putOff,
    items: lines.filter((line) => (line.minAge ?? 0) > checked).map((line) => line.name),
    confirm: () => setState({ sale, checked: minAge, putOff: 0 }),
    putOffCheck: () => setState({ sale, checked, putOff: minAge }),
    /** Before payment: true when the age is still to be checked, which it asks for. */
    stopsPayment: () => {
      if (needed) setState({ sale, checked, putOff: 0 });
      return needed;
    },
  };
}
