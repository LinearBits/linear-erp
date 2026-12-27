import type { ErpFormPreset } from '@erp/kit/entity';

export const COMMISSION_RULE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'till-percent',
    label: 'Percent of till sales',
    category: 'Till',
    description: 'Earned at checkout. Enter the percent.',
    values: {
      name: 'Till sales commission',
      commission_type: 'percentage',
      sales_channel: 'pos',
      effective_from: '@today',
      status: 'draft',
      description: 'A percent of each till sale, earned at checkout.',
    },
  },
  {
    id: 'till-fixed',
    label: 'Fixed amount for each till sale',
    category: 'Till',
    description: 'The same amount whatever the basket. Enter the amount.',
    values: {
      name: 'Amount per sale',
      commission_type: 'fixed_amount',
      sales_channel: 'pos',
      effective_from: '@today',
      status: 'draft',
      description: 'A fixed amount for each completed sale.',
    },
  },
  {
    id: 'invoice-paid',
    label: 'Percent of invoices, once paid',
    category: 'Invoices',
    description: 'The salesperson earns when the money arrives.',
    values: {
      name: 'Invoice commission, on payment',
      commission_type: 'percentage',
      sales_channel: 'invoice',
      earn_on: 'paid',
      effective_from: '@today',
      status: 'draft',
      description: 'Earned when the customer has paid the invoice.',
    },
  },
  {
    id: 'invoice-issued',
    label: 'Percent of invoices, when issued',
    category: 'Invoices',
    description: 'Earned as soon as the invoice goes out.',
    values: {
      name: 'Invoice commission, on issue',
      commission_type: 'percentage',
      sales_channel: 'invoice',
      earn_on: 'issued',
      effective_from: '@today',
      status: 'draft',
      description: 'Earned when the invoice is issued.',
    },
  },
  {
    id: 'tiered-next-month',
    label: 'Tiered, from next month',
    category: 'Invoices',
    description: 'Steps come from the commissions.calculate table in Workflows.',
    values: {
      name: 'Tiered commission {{@month+1m}}',
      commission_type: 'tiered',
      effective_from: '@monthStart+1m',
      status: 'draft',
      description: 'Higher sales earn a higher rate. The steps are in the decision table.',
    },
  },
];

export const COMMISSION_ENTRY_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'take-back',
    label: 'Take back an overpayment',
    category: 'Corrections',
    description: 'Enter the amount as a negative number.',
    values: { name: 'Commission taken back', adjustment_reason: 'Paid too much on an earlier run' },
  },
  {
    id: 'returned-sale',
    label: 'The sale was returned',
    category: 'Corrections',
    description: 'Enter the amount as a negative number and pick the sale.',
    values: {
      name: 'Commission on a returned sale',
      adjustment_reason: 'The customer returned the goods',
    },
  },
  {
    id: 'missed-sale',
    label: 'A sale that was missed',
    category: 'Additions',
    description: 'Sold by this person but rung up by someone else.',
    values: { name: 'Missed commission', adjustment_reason: 'Sale rung up under another person' },
  },
  {
    id: 'shared-deal',
    label: 'Share of a joint sale',
    category: 'Additions',
    description: 'Two people worked on one deal.',
    values: {
      name: 'Share of a joint sale',
      adjustment_reason: 'Sale shared between two people',
      description: 'Agreed split:',
    },
  },
];
