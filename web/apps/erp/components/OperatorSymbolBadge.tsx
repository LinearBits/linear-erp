import { cn } from '@linearbits/sdk/ui';

const OPERATOR_SYMBOLS: Readonly<Record<string, string>> = {
  eq: '=',
  '=': '=',
  equals: '=',
  neq: '≠',
  '!=': '≠',
  not_equals: '≠',
  gt: '>',
  '>': '>',
  greater_than: '>',
  gte: '≥',
  '>=': '≥',
  greater_than_or_equal: '≥',
  lt: '<',
  '<': '<',
  less_than: '<',
  lte: '≤',
  '<=': '≤',
  less_than_or_equal: '≤',
  contains: '∋',
  not_contains: '∌',
  startsWith: '^',
  starts_with: '^',
  endsWith: '$',
  ends_with: '$',
  in: '∈',
  notIn: '∉',
  between: '[a,b]',
  isNull: '∅',
  is_not_set: '∅',
  isNotNull: '¬∅',
  is_set: '¬∅',
};

const OPERATOR_LABELS: Readonly<Record<string, string>> = {
  eq: 'equals',
  '=': 'equals',
  equals: 'equals',
  neq: 'does not equal',
  '!=': 'does not equal',
  not_equals: 'does not equal',
  gt: 'greater than',
  '>': 'greater than',
  greater_than: 'greater than',
  gte: 'greater than or equal to',
  '>=': 'greater than or equal to',
  greater_than_or_equal: 'greater than or equal to',
  lt: 'less than',
  '<': 'less than',
  less_than: 'less than',
  lte: 'less than or equal to',
  '<=': 'less than or equal to',
  less_than_or_equal: 'less than or equal to',
  contains: 'contains',
  not_contains: 'does not contain',
  startsWith: 'starts with',
  starts_with: 'starts with',
  endsWith: 'ends with',
  ends_with: 'ends with',
  in: 'is in list',
  notIn: 'is not in list',
  between: 'is between',
  isNull: 'is empty',
  is_not_set: 'is empty',
  isNotNull: 'is set',
  is_set: 'is set',
};

/**
 * Compact monospace filter operator glyph badge with accessible description
 * (ported from archived linear-erp Supabase `OperatorSymbolBadge`, T13-T14 / G22).
 */
export function OperatorSymbolBadge({
  operator,
  className,
}: {
  readonly operator: string;
  readonly className?: string | undefined;
}) {
  const symbol = OPERATOR_SYMBOLS[operator] ?? operator;
  const label = OPERATOR_LABELS[operator] ?? operator;
  return (
    <span
      title={label}
      aria-label={label}
      className={cn(
        'inline-flex items-center justify-center rounded border border-edge/80 bg-panel px-1 py-px font-mono text-[10px] leading-none font-semibold text-ink2',
        className,
      )}
    >
      {symbol}
    </span>
  );
}
