import { useRef } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { useErpRole } from '@erp/hooks/useErpSession';
import type { CartLine } from '../lib/cart';
import { evaluateOverringPolicy } from '../lib/posPolicies';

/**
 * Takes a line off the order in one tap, with a way to put it back. When the
 * shop's overring policy wants a manager for that amount, `onNeedsManager`
 * opens the line's sheet to ask for one instead. When the policy does not
 * answer (offline), the line stays until whoever is at the till says to remove
 * it anyway. A line goes back only on the order it came off (`order`), never on
 * the next shopper's, and the order never changes under a panel (`covered`)
 * such as its payment.
 */
export function useLineRemoval({
  order,
  covered,
  onCovered,
  lines,
  amountOf,
  onLines,
  onNeedsManager,
}: {
  /** Changes with every new, cleared, or resumed order. */
  readonly order: number;
  readonly covered: boolean;
  /** Told, to say over the panel, why the order did not change. */
  readonly onCovered: (message: string) => void;
  readonly lines: readonly CartLine[];
  /** What the line comes to; `at` is its place in `lines`. */
  readonly amountOf: (line: CartLine, at: number) => number;
  readonly onLines: (change: (lines: readonly CartLine[]) => readonly CartLine[]) => void;
  readonly onNeedsManager: (key: string) => void;
}): (key: string) => Promise<void> {
  const toast = useToast();
  const role = useErpRole();
  const asking = useRef(new Set<string>());
  const till = useRef({ order, covered, lines });
  till.current = { order, covered, lines };

  return async (key) => {
    const line = lines.find((l) => l.key === key);
    if (!line || asking.current.has(key)) return;
    const amount = amountOf(line, lines.indexOf(line));
    const stays = () =>
      onCovered(`${line.name} is still on the order. Close this first, then remove it.`);

    const takeOff = () => {
      if (till.current.order !== order) return;
      if (till.current.covered) {
        stays();
        return;
      }
      const at = till.current.lines.findIndex((l) => l.key === key);
      const taken = till.current.lines[at];
      if (!taken) return;
      onLines((current) => current.filter((l) => l.key !== key));
      toast.push(`Removed ${taken.name}`, 'info', {
        label: 'Undo',
        onClick: () => {
          if (till.current.order !== order) {
            toast.push(`${taken.name} was on another order`, 'info');
            return;
          }
          if (till.current.covered) {
            onCovered(`${taken.name} was not put back. Close this first, then add it again.`);
            return;
          }
          onLines((current) =>
            current.some((l) => l.key === key)
              ? current
              : [...current.slice(0, at), taken, ...current.slice(at)],
          );
        },
      });
    };

    let policy: Awaited<ReturnType<typeof evaluateOverringPolicy>> | null = null;
    const needsCheck = amount > 0 && !line.giftCard;
    if (needsCheck) {
      asking.current.add(key);
      try {
        policy = await evaluateOverringPolicy({
          amount,
          cashierRole: role ?? 'cashier',
          operation: 'void',
        });
      } catch {
        // Offline, or the server did not answer: the line stays, and the toast below asks.
      } finally {
        asking.current.delete(key);
      }
    }
    if (till.current.order !== order) return;
    if (till.current.covered) {
      stays();
      return;
    }
    if (policy?.requiresManagerPin) {
      onNeedsManager(key);
      return;
    }
    if (needsCheck && !policy) {
      toast.push(`Could not check whether removing ${line.name} needs a manager.`, 'warn', {
        label: 'Remove anyway',
        onClick: takeOff,
      });
      return;
    }
    takeOff();
  };
}
