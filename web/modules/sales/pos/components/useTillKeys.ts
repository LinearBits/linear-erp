import { useEffect } from 'react';
import { isBehindModal } from '@erp/components/pageKeys';

/** F9 takes payment and F4 parks the cart, while `enabled` (a till is open and nothing covers it). */
export function useTillKeys(
  enabled: boolean,
  keys: { readonly onPay: () => void; readonly onPark: () => void },
): void {
  useEffect(() => {
    if (!enabled) return undefined;
    const onKey = (event: KeyboardEvent) => {
      if (event.ctrlKey || event.metaKey || event.altKey || isBehindModal()) return;
      if (event.key === 'F9') {
        event.preventDefault();
        keys.onPay();
      } else if (event.key === 'F4') {
        event.preventDefault();
        keys.onPark();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
}
