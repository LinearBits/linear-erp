import { useRef } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { useErpRole } from '@erp/hooks/useErpSession';
import type { CartLine } from '../lib/cart';
import { evaluateOverringPolicy } from '../lib/posPolicies';

/**
 * Takes a line off the order in one tap, with a way to put it back. When the
 * shop's overring policy wants a manager for that amount, `onNeedsManager`
 * opens the line's sheet to ask for one instead.
 */
export function useLineRemoval({
  lines,
  amountOf,
  onLines,
  onNeedsManager,
}: {
  readonly lines: readonly CartLine[];
  readonly amountOf: (line: CartLine) => number;
  readonly onLines: (change: (lines: readonly CartLine[]) => readonly CartLine[]) => void;
  readonly onNeedsManager: (key: string) => void;
}): (key: string) => Promise<void> {
  const toast = useToast();
  const role = useErpRole();
  const asking = useRef(new Set<string>());

  return async (key) => {
    const at = lines.findIndex((line) => line.key === key);
    const line = lines[at];
    if (!line || asking.current.has(key)) return;
    const amount = amountOf(line);
    if (amount > 0 && !line.giftCard) {
      asking.current.add(key);
      try {
        const policy = await evaluateOverringPolicy({
          amount,
          cashierRole: role ?? 'cashier',
          operation: 'void',
        });
        if (policy.requiresManagerPin) {
          onNeedsManager(key);
          return;
        }
      } catch {
        /* No answer (offline): nothing is booked yet, so the line comes off as it always has. */
      } finally {
        asking.current.delete(key);
      }
    }
    onLines((current) => current.filter((l) => l.key !== key));
    toast.push(`Removed ${line.name}`, 'info', {
      label: 'Undo',
      onClick: () =>
        onLines((current) =>
          current.some((l) => l.key === key)
            ? current
            : [...current.slice(0, at), line, ...current.slice(at)],
        ),
    });
  };
}
