import type { OpenItemSide } from '../lib/aging';

export interface SideCopy {
  readonly title: string;
  readonly description: string;
  readonly party: string;
  readonly parties: string;
  readonly documents: string;
  readonly empty: string;
  readonly agingPath: string;
  readonly agingFn: string;
}

export const OPEN_ITEMS_COPY: Readonly<Record<OpenItemSide, SideCopy>> = {
  receivable: {
    title: 'Accounts receivable',
    description:
      'What customers owe: open invoices less credit notes and payments not yet applied, by how late they are.',
    party: 'Customer',
    parties: 'Customers owing',
    documents: 'Open invoices',
    empty: 'No customer owes anything',
    agingPath: 'ar-aging',
    agingFn: 'getARAgingReport',
  },
  payable: {
    title: 'Accounts payable',
    description:
      'What you owe suppliers: open bills less supplier credit notes and payments not yet applied, by when they fall due.',
    party: 'Supplier',
    parties: 'Suppliers owed',
    documents: 'Open bills',
    empty: 'Nothing is owed to suppliers',
    agingPath: 'ap-aging',
    agingFn: 'getAPAgingReport',
  },
};
