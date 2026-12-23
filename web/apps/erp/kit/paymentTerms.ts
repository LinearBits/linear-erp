import type { ErpFieldOption } from './entity';

/** The terms a customer's invoices may fall due by (salessettings.PaymentTerms). */
export const CUSTOMER_PAYMENT_TERMS: readonly ErpFieldOption[] = [
  { value: 'immediate', label: 'Due on receipt' },
  { value: 'net_7', label: 'Net 7' },
  { value: 'net_15', label: 'Net 15' },
  { value: 'net_30', label: 'Net 30' },
  { value: 'net_45', label: 'Net 45' },
  { value: 'net_60', label: 'Net 60' },
  { value: 'net_90', label: 'Net 90' },
];
