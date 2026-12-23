import type { EntityFieldOption, ModuleTone } from '@linearbits/sdk';

/** Enum options shared by the entity surfaces (module.ts) and the purchasing pages. */

export const PAYMENT_TERMS: readonly EntityFieldOption[] = [
  { value: 'due_on_receipt', label: 'Due on receipt' },
  { value: 'net_7', label: 'Net 7' },
  { value: 'net_15', label: 'Net 15' },
  { value: 'net_30', label: 'Net 30' },
  { value: 'net_45', label: 'Net 45' },
  { value: 'net_60', label: 'Net 60' },
  { value: 'net_90', label: 'Net 90' },
];

export const VENDOR_STATUSES: readonly EntityFieldOption[] = [
  { value: 'active', label: 'Active', tone: 'good' },
  { value: 'inactive', label: 'Inactive' },
  { value: 'draft', label: 'Draft' },
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'suspended', label: 'Suspended', tone: 'bad' },
];

/** How a supplier charges tax: only a standard one puts tax on its orders and bills. */
export const VENDOR_TAX_TREATMENTS: readonly EntityFieldOption[] = [
  { value: 'standard', label: 'Charges tax' },
  { value: 'exempt', label: 'Tax exempt' },
  { value: 'not_registered', label: 'Not registered for tax' },
];

export const RFQ_STATUSES: readonly EntityFieldOption[] = [
  { value: 'draft', label: 'Draft' },
  { value: 'sent', label: 'Sent', tone: 'accent' },
  { value: 'awarded', label: 'Awarded', tone: 'good', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'bad', selectable: false },
];

export const REQUEST_STATUSES: readonly EntityFieldOption[] = [
  { value: 'submitted', label: 'Waiting for a buyer', tone: 'warn' },
  { value: 'ordered', label: 'Ordered', tone: 'good' },
  { value: 'declined', label: 'Declined', tone: 'bad' },
  { value: 'cancelled', label: 'Cancelled' },
];

export const QUOTE_STATUSES: readonly EntityFieldOption[] = [
  { value: 'received', label: 'Received', tone: 'accent' },
  { value: 'awarded', label: 'Awarded', tone: 'good' },
  { value: 'rejected', label: 'Not chosen' },
];

export function optionOf(
  options: readonly EntityFieldOption[],
  value: string,
): EntityFieldOption | undefined {
  return options.find((option) => option.value === value);
}

export type ChipTone = 'default' | 'accent' | 'good' | 'warn' | 'bad';

/** The chip tone for a module tone (no tone reads as neutral). */
export function chipTone(tone: ModuleTone | undefined): ChipTone {
  return !tone || tone === 'neutral' ? 'default' : tone;
}
