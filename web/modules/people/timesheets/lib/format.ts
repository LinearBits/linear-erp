import { formatQuantity } from '@erp/kit/format';

/** "7.5 h" — hours with at most two decimals, in the viewer's locale. */
export function hoursLabel(hours: number): string {
  return `${formatQuantity(hours)} h`;
}

export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
