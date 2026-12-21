import { useEffect, useState } from 'react';
import type { PayWith } from './OrderPay';

/**
 * Pay pressed right after the last item waits for the server's price instead
 * of being lost: `wait` asks, and `onPay` runs once the order is `priced`.
 * The request is forgotten when payment is `blocked` (another panel open, a
 * price problem, an empty cart) and never carries over to another `sale`.
 */
export function usePayWhenPriced({
  sale,
  priced,
  blocked,
  onPay,
}: {
  readonly sale: number;
  readonly priced: boolean;
  readonly blocked: boolean;
  readonly onPay: (method?: PayWith) => void;
}) {
  const [next, setNext] = useState<{
    readonly sale: number;
    readonly method?: PayWith | undefined;
  } | null>(null);
  useEffect(() => {
    if (!next) return;
    if (blocked || next.sale !== sale) setNext(null);
    else if (priced) {
      setNext(null);
      onPay(next.method);
    }
  });
  return {
    waiting: next?.sale === sale,
    wait: (method?: PayWith) => setNext({ sale, method }),
  };
}
