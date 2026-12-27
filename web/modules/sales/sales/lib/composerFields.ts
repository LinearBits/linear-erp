import type { ErpEntityField } from '@erp/kit/entity';
import { SHIP_FROM_WAREHOUSE } from './actions';
import type { DocumentSpec } from './documents';

type DocKind = DocumentSpec['entity'];

/** The terms a customer document may fall due by (backend `salessettings.PaymentTerms`). */
export const SALES_PAYMENT_TERMS = [
  { value: 'immediate', label: 'Due on receipt' },
  { value: 'net_7', label: 'Net 7' },
  { value: 'net_15', label: 'Net 15' },
  { value: 'net_30', label: 'Net 30' },
  { value: 'net_45', label: 'Net 45' },
  { value: 'net_60', label: 'Net 60' },
  { value: 'net_90', label: 'Net 90' },
] as const;

const paymentTerms: ErpEntityField = {
  key: 'payment_terms',
  label: 'Payment terms',
  type: 'enum',
  options: SALES_PAYMENT_TERMS,
  hint: "Left empty, the customer's own terms, else your payment terms rule or the default in Settings.",
};

const shipFrom: ErpEntityField = {
  ...SHIP_FROM_WAREHOUSE,
  hint: 'Left empty, the default warehouse.',
  refFilter: { is_active: true },
};

/** What the document asks the customer to pay ahead: one or the other. */
const depositAsk: readonly ErpEntityField[] = [
  {
    key: 'deposit_percent',
    label: 'Deposit to ask for (%)',
    type: 'number',
    placeholder: '30',
    hint: 'Of the total with tax. Printed on the document.',
  },
  {
    key: 'deposit_amount',
    label: 'Or an amount',
    type: 'money',
    hint: 'Leave the percent empty to ask for an amount.',
  },
];
/** Who sold it: they earn its commission. */
export const SALESPERSON: ErpEntityField = {
  key: 'sales_rep_id',
  label: 'Salesperson',
  type: 'ref',
  refEntity: 'Employee',
};

const FIELDS: Readonly<Record<DocKind, readonly ErpEntityField[]>> = {
  Quotation: [
    {
      key: 'valid_until',
      label: 'Valid until',
      type: 'date',
      hint: 'Left empty on a new quotation, the usual validity from Settings.',
    },
    ...depositAsk,
    { ...SALESPERSON, hint: 'Goes on to its order and invoices.' },
    {
      key: 'terms',
      label: 'Terms',
      type: 'longtext',
      placeholder: 'Half on order, the balance on delivery.',
      hint: 'Left empty on a new quotation, the standard terms from Settings.',
    },
  ],
  SalesOrder: [
    { key: 'delivery_date', label: 'Deliver by', type: 'date' },
    shipFrom,
    { ...paymentTerms },
    { ...SALESPERSON, hint: 'Goes on to its invoices.' },
    ...depositAsk,
    {
      key: 'terms_and_conditions',
      label: 'Terms',
      type: 'longtext',
      placeholder: 'Please check the cartons on arrival and tell us about shortages within 3 days.',
    },
  ],
  Invoice: [
    {
      key: 'invoice_date',
      label: 'Invoice date',
      type: 'date',
      hint: 'Left empty, the day it is issued.',
    },
    { ...paymentTerms },
    {
      key: 'due_at',
      label: 'Due date',
      type: 'date',
      hint: 'Left empty, worked out from the payment terms.',
    },
    shipFrom,
    { ...SALESPERSON, hint: 'Earns its commission. Fixed once the invoice is issued.' },
    {
      key: 'reference',
      label: 'Reference',
      type: 'text',
      placeholder: 'PO-10482',
      hint: "The customer's order number.",
    },
    {
      key: 'terms',
      label: 'Terms',
      type: 'longtext',
      placeholder: 'Please pay by bank transfer and quote the invoice number.',
    },
  ],
};

/** What each document holds besides its customer, lines, discount and notes. */
export const composerFields = (kind: DocKind): readonly ErpEntityField[] => FIELDS[kind];

/** Who may pick a referenced record: a picker the role cannot search is left out. */
export const FIELD_PERMISSION: Readonly<Record<string, string>> = {
  warehouse_id: 'warehouse:view',
  sales_rep_id: 'employees:view',
};
