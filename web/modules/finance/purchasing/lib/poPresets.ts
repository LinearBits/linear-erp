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

/** Notes that need no answer: one press adds the sentence. `poNotes.ts` holds those with blanks. */
export const PO_NOTE_TEMPLATES: readonly PurchaseNoteTemplate[] = [
  {
    id: 'standard-delivery',
    label: 'Standard delivery',
    text: 'Deliver during receiving hours (09:00 to 17:00) and write the purchase order number on every carton.',
  },
  {
    id: 'urgent-rush',
    label: 'Urgent rush',
    text: 'This order is urgent. Please send it with the earliest shipment and share the tracking number.',
  },
  {
    id: 'call-before',
    label: 'Call before arrival',
    text: 'Please call our receiving team 30 minutes before the delivery arrives.',
  },
  {
    id: 'packing-coa',
    label: 'Packing list & invoice',
    text: 'Include an itemized packing list and the commercial invoice with the shipment.',
  },
  {
    id: 'one-delivery',
    label: 'One delivery only',
    text: 'Please deliver everything in one shipment. Ask us before you send a part of the order.',
  },
  {
    id: 'no-substitutes',
    label: 'No substitutes',
    text: 'Send only the items on this order. We return anything we did not agree to in writing.',
  },
  {
    id: 'labels',
    label: 'Label each carton',
    text: 'Label each carton with the item code, the quantity and the purchase order number.',
  },
  {
    id: 'pallets',
    label: 'On pallets',
    text: 'Deliver on standard pallets, wrapped, no higher than 1.8 meters.',
  },
  {
    id: 'fragile',
    label: 'Fragile goods',
    text: 'The goods are fragile. Pack them for transport and mark the cartons on two sides.',
  },
  {
    id: 'confirm',
    label: 'Confirm the order',
    text: 'Please confirm this order, the prices and the delivery date in writing before you ship.',
  },
  {
    id: 'invoice-after',
    label: 'Invoice after delivery',
    text: 'Send the invoice after delivery and write this purchase order number on it. We cannot pay an invoice without the number.',
  },
  {
    id: 'inspection',
    label: 'Checked on arrival',
    text: 'We check quantity and quality on arrival. Items that do not match this order go back at your cost.',
  },
];
