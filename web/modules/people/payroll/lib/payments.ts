import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { num, text } from './values';

export type PaymentMethod = 'bank' | 'cash' | 'other';

/** How a payment of a run was made. */
export const PAYMENT_METHOD = [
  { value: 'bank', label: 'Bank transfer' },
  { value: 'cash', label: 'Cash' },
  { value: 'other', label: 'Another way' },
] as const satisfies readonly (ErpFieldOption & { readonly value: PaymentMethod })[];

export const PAYMENT_KIND: readonly ErpFieldOption[] = [
  { value: 'payment', label: 'Paid', tone: 'good' },
  { value: 'return', label: 'Came back', tone: 'warn' },
];

export function paymentMethodLabel(value: unknown): string {
  return PAYMENT_METHOD.find((option) => option.value === value)?.label ?? text(value);
}

/** "30 Jun 2026 · 3 employees · $1,200.00": one payment, to pick it by. */
export function paymentLabel(payment: ErpRecord, money: (value: unknown) => string): string {
  return [
    dayMediumLabel(text(payment['payment_date']).slice(0, 10)),
    countOf(num(payment['payslip_count']), 'employee'),
    money(payment['amount']),
  ].join(' · ');
}
