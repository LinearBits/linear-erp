import { defineEntitySurface, type ErpEntityAction, type ErpEntityField } from '@erp/kit/entity';
import { ISO_CURRENCY_OPTIONS } from '@erp/kit/formDefaults';
import { CUSTOMER_PAYMENT_TERMS } from '@erp/kit/paymentTerms';
import { saveStatus } from '@erp/components/entityActions';
import { SALESPERSON } from '../lib/composerFields';
import { RECURRING_FREQUENCIES, RECURRING_STATUSES } from '../lib/recurring';

const RECURRING_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'pause',
    label: 'Pause',
    from: ['active'],
    run: saveStatus('RecurringInvoice', 'paused'),
    done: 'Recurring invoice paused',
  },
  {
    id: 'resume',
    label: 'Resume',
    from: ['paused'],
    confirm:
      'It goes on from its next date. Dates that went by while it was paused are not billed.',
    run: saveStatus('RecurringInvoice', 'active'),
    done: 'Recurring invoice resumed',
  },
  {
    id: 'end',
    label: 'End',
    from: ['active', 'paused'],
    danger: true,
    confirm: 'It makes no more invoices and cannot be started again. The invoices it made stay.',
    run: saveStatus('RecurringInvoice', 'ended'),
    done: 'Recurring invoice ended',
  },
];

const items: ErpEntityField = {
  key: 'items',
  label: 'What it bills',
  type: 'json',
  required: true,
  column: false,
  hint: 'The same on every invoice. Tax is worked out on each one.',
  rows: {
    noun: 'line',
    min: 1,
    fields: [
      {
        key: 'product_id',
        label: 'Product',
        type: 'ref',
        refEntity: 'Product',
        hint: 'Leave it blank for a service or a fee.',
      },
      {
        key: 'variant_id',
        label: 'Variant',
        type: 'ref',
        refEntity: 'ProductVariant',
        when: (row) => Boolean(row['product_id']),
      },
      { key: 'description', label: 'Description', type: 'text', placeholder: 'Office rent' },
      { key: 'quantity', label: 'Quantity', type: 'number', required: true, defaultValue: 1 },
      { key: 'unit_price', label: 'Price each', type: 'number', required: true },
      { key: 'discount', label: 'Discount', type: 'number' },
      {
        key: 'discount_type',
        label: 'Discount is',
        type: 'enum',
        options: [
          { value: 'fixed', label: 'An amount' },
          { value: 'percent', label: 'A percentage' },
        ],
        when: (row) => Boolean(row['discount']) && row['discount'] !== '0',
      },
    ],
    // A line from an older invoice may be named only by its product name.
    toRow: (item) => {
      const line = (item && typeof item === 'object' ? item : {}) as Record<string, unknown>;
      return line['product_id'] || line['description']
        ? line
        : { ...line, description: line['product_name'] };
    },
    check: (row) =>
      row['product_id'] || row['description'] ? null : 'choose a product or say what it is for.',
  },
};

/** Invoices that repeat: `RecurringInvoice`. An hourly job makes the ones that are due. */
export const recurringSurface = defineEntitySurface({
  id: 'recurring',
  entity: 'RecurringInvoice',
  title: 'Recurring invoices',
  noun: 'Recurring invoice',
  description:
    'Invoices that repeat, such as rent or a retainer: what each one bills, how often, and the next date.',
  resource: 'invoices',
  titleField: 'name',
  defaultSort: 'next_date',
  searchFields: ['name', 'customer_name'],
  statusTabs: ['active', 'paused', 'ended'],
  initialStatus: '',
  actions: RECURRING_ACTIONS,
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  lockedWhen: { status: 'ended' },
  loadPresets: () => import('../lib/recurringPresets').then((m) => m.RECURRING_PRESETS),
  fields: [
    {
      key: 'name',
      label: 'Name',
      type: 'text',
      required: true,
      column: true,
      placeholder: 'Office rent',
    },
    { key: 'customer_name', label: 'Customer name', type: 'text', column: true, form: false },
    {
      key: 'customer_id',
      label: 'Customer',
      type: 'ref',
      refEntity: 'Customer',
      required: true,
      column: false,
    },
    {
      key: 'frequency',
      label: 'Repeats',
      type: 'enum',
      required: true,
      column: true,
      defaultValue: 'monthly',
      options: RECURRING_FREQUENCIES,
    },
    {
      key: 'next_date',
      label: 'Next invoice',
      type: 'date',
      required: true,
      column: true,
      hint: 'Later ones fall on the same day. One on the last day of a month stays on the last day.',
    },
    {
      key: 'end_date',
      label: 'Last date',
      type: 'date',
      column: false,
      hint: 'No invoice is made after this day. Blank: it goes on until you end it.',
    },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      readOnly: true,
      options: RECURRING_STATUSES,
    },
    { key: 'problem', label: 'Not made because', type: 'text', column: true, readOnly: true },
    items,
    {
      key: 'discount',
      label: 'Discount',
      type: 'money',
      currencyField: 'currency',
      column: false,
      placeholder: '50',
    },
    {
      key: 'auto_issue',
      label: 'Issue each invoice',
      type: 'boolean',
      column: false,
      defaultValue: true,
      hint: 'Issued ones go into the books, and products on them leave the stock. Off: each one waits as a draft for you to issue.',
    },
    {
      key: 'auto_email',
      label: 'Email it to the customer',
      type: 'boolean',
      column: false,
      defaultValue: false,
      hint: 'Each issued invoice is sent once, with its PDF.',
    },
    {
      key: 'payment_terms',
      label: 'Payment terms',
      type: 'enum',
      column: false,
      options: CUSTOMER_PAYMENT_TERMS,
      hint: 'Blank uses the customer’s own terms, or else the company’s.',
    },
    {
      key: 'currency',
      label: 'Currency',
      type: 'text',
      column: false,
      defaultFrom: 'companyCurrency',
      suggestions: ISO_CURRENCY_OPTIONS,
      hint: 'Blank uses the company currency.',
    },
    {
      key: 'warehouse_id',
      label: 'Ship from',
      type: 'ref',
      refEntity: 'Warehouse',
      column: false,
      hint: 'For products in stock. Blank uses the default warehouse.',
    },
    { ...SALESPERSON, column: false, hint: 'Earns the commission of each invoice.' },
    { key: 'reference', label: 'Reference', type: 'text', column: false, placeholder: 'PO-4512' },
    {
      key: 'notes',
      label: 'Notes',
      type: 'longtext',
      column: false,
      placeholder: 'Billed on the first of each month. Tell us about changes a week before.',
    },
    {
      key: 'terms',
      label: 'Terms',
      type: 'longtext',
      column: false,
      placeholder: 'Payment is due by the date shown. Cancel with 30 days’ notice.',
    },
    {
      key: 'last_invoice_id',
      label: 'Last invoice',
      type: 'ref',
      refEntity: 'Invoice',
      column: true,
      readOnly: true,
    },
    { key: 'last_run_on', label: 'Last made on', type: 'date', column: false, readOnly: true },
    {
      key: 'source_invoice_id',
      label: 'Made from invoice',
      type: 'ref',
      refEntity: 'Invoice',
      column: false,
      readOnly: true,
    },
  ],
});
