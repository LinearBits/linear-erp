import { addDays, localIsoDay } from '@erp/kit/days';

export interface ExpectedDateChip {
  readonly days: number;
  readonly label: string;
}

export const PO_EXPECTED_CHIPS: readonly ExpectedDateChip[] = [
  { days: 3, label: '+3d' },
  { days: 7, label: '+7d' },
  { days: 14, label: '+14d' },
  { days: 30, label: '+30d' },
];

export function expectedDateIn(days: number, from = localIsoDay()): string {
  return addDays(from, days);
}

export interface PurchaseNoteTemplate {
  readonly id: string;
  readonly label: string;
  readonly text: string;
}

export const PO_NOTE_TEMPLATES: readonly PurchaseNoteTemplate[] = [
  {
    id: 'standard-delivery',
    label: 'Standard delivery',
    text: 'Deliver during receiving hours (09:00–17:00) and reference the PO number on all cartons.',
  },
  {
    id: 'urgent-rush',
    label: 'Urgent rush',
    text: 'Priority replenishment order — please dispatch on the earliest available shipment and share tracking.',
  },
  {
    id: 'call-before',
    label: 'Call before arrival',
    text: 'Please call warehouse receiving 30 minutes prior to delivery arrival.',
  },
  {
    id: 'packing-coa',
    label: 'Packing list & invoice',
    text: 'Include itemized packing list and commercial invoice with the shipment.',
  },
];
