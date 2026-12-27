import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';

type TermTemplate = TemplateDefinition<{ readonly text: string }>;

export const TERM_PARTS = [
  {
    key: 'text',
    label: 'Terms',
    multiline: true,
    separator: '\n',
    placeholder: 'Payment is due within {{days}} days of the invoice date.',
  },
] as const;

export const TERM_CATEGORIES = [
  { id: 'price', label: 'Price and validity' },
  { id: 'payment', label: 'Payment' },
  { id: 'delivery', label: 'Delivery' },
  { id: 'after', label: 'Returns and warranty' },
  { id: 'legal', label: 'Changes and ownership' },
] as const;

const days = (
  label: string,
  placeholder: string,
  options: readonly string[],
  key = 'days',
): TemplateVariable => ({
  key,
  label,
  type: 'number',
  placeholder,
  options: options.map((value) => ({ value })),
});
const percent = (
  label: string,
  placeholder: string,
  options: readonly string[],
): TemplateVariable => ({
  key: 'percent',
  label,
  type: 'percent',
  placeholder,
  options: options.map((value) => ({ value, label: `${value}%` })),
});
const place = (label: string, placeholder: string): TemplateVariable => ({
  key: 'place',
  label,
  placeholder,
});
const company: TemplateVariable = {
  key: 'company',
  label: 'Your company',
  placeholder: 'Nile Home Store',
};

export const TERM_VARIABLES: readonly TemplateVariable[] = [
  days('Days', '14', ['7', '14', '30']),
  percent('Percent', '50', ['10', '30', '50']),
  place('Place', 'our warehouse in Giza'),
  company,
];

function term(
  id: string,
  category: string,
  title: string,
  when: string,
  text: string,
  variables: readonly TemplateVariable[] = [],
): TermTemplate {
  return { id: `term-${id}`, title, when, category, payload: { text }, variables };
}

/**
 * Single terms for a quotation, order or invoice. Each one stands by itself, so
 * they add up. Days and percentages are part of the deal: they are offered, never filled in.
 */
export const TERM_TEMPLATES: readonly TermTemplate[] = [
  term(
    'validity',
    'price',
    'How long prices are valid',
    'Every quotation',
    'The prices in this document are valid for {{days}} days from its date.',
    [days('Days', '14', ['7', '14', '30', '60'])],
  ),
  term(
    'tax',
    'price',
    'Tax included or added',
    'Say it before the customer asks',
    '{{#if tax is "included"}}Prices include {{percent}} VAT.{{/if}}{{#if tax is "added"}}Prices do not include VAT. VAT of {{percent}} is added on the invoice.{{/if}}{{#if tax is "none"}}No VAT is charged on this sale.{{/if}}',
    [
      {
        key: 'tax',
        label: 'Tax',
        type: 'choice',
        optional: false,
        options: [
          { value: 'included', label: 'Included' },
          { value: 'added', label: 'Added on the invoice' },
          { value: 'none', label: 'No tax' },
        ],
      },
      percent('VAT rate', '14', ['5', '14', '15', '20']),
    ],
  ),
  term(
    'exchange-rate',
    'price',
    'Exchange rate',
    'Your costs are in another currency',
    'Prices are in {{currency}}. If the exchange rate moves by more than {{percent}} before payment, we may adjust the price and will tell you first.',
    [
      {
        key: 'currency',
        label: 'Currency',
        placeholder: 'EGP',
        options: [{ value: 'EGP' }, { value: 'USD' }, { value: 'EUR' }, { value: 'SAR' }],
      },
      percent('Change allowed', '3', ['2', '3', '5']),
    ],
  ),
  term(
    'quantity',
    'price',
    'Price for this quantity',
    'You gave a volume price',
    'These prices apply to the full quantity in this document. A smaller order may have a different price.',
  ),
  term(
    'advance',
    'payment',
    'Advance and balance',
    'Large or made-to-order work',
    'Payment: {{percent}} when you confirm the order, and the balance {{balance_when}}.',
    [
      percent('Advance', '50', ['30', '50', '70']),
      {
        key: 'balance_when',
        label: 'Balance is due',
        placeholder: 'on delivery',
        options: [
          { value: 'before delivery' },
          { value: 'on delivery' },
          { value: 'within 14 days of delivery' },
        ],
      },
    ],
  ),
  term(
    'net-days',
    'payment',
    'Days to pay',
    'Customers who buy on account',
    'Payment is due within {{days}} calendar days of the invoice date.',
    [days('Days', '30', ['7', '14', '30', '45', '60'])],
  ),
  term(
    'early-payment',
    'payment',
    'Discount for early payment',
    'You want the money sooner',
    'You may take {{percent}} off if you pay within {{days}} days of the invoice date. After that, the full amount is due.',
    [percent('Discount', '2', ['1', '2', '3', '5']), days('Days', '10', ['7', '10', '14'])],
  ),
  term(
    'installments',
    'payment',
    'Payment in parts',
    'The amount is large and you agreed on a plan',
    'The total is paid in {{parts}} equal parts. The first is due on {{first_date}}, and the others on the same day of each following month.',
    [
      {
        key: 'parts',
        label: 'Number of parts',
        type: 'number',
        placeholder: '3',
        options: [{ value: '2' }, { value: '3' }, { value: '6' }, { value: '12' }],
      },
      {
        key: 'first_date',
        label: 'First payment',
        type: 'date',
        options: [{ value: '@today' }, { value: '@monthEnd' }],
      },
    ],
  ),
  term(
    'bank-transfer',
    'payment',
    'Bank transfer',
    'Customers pay into your account',
    'Please pay by bank transfer to {{account_name}}, {{bank}}, IBAN {{iban}}. Write the document number as the reference.',
    [
      {
        key: 'account_name',
        label: 'Account name',
        placeholder: 'Nile Home Store LLC',
        sources: ['account_name', 'company'],
      },
      { key: 'bank', label: 'Bank', placeholder: 'Banque Misr' },
      { key: 'iban', label: 'IBAN', placeholder: 'EG00 0000 0000 0000 0000 0000 0000 0' },
    ],
  ),
  term(
    'late-payment',
    'payment',
    'Late payment',
    'You charge for late payment',
    'We may charge {{percent}} a month on amounts paid after the due date.',
    [
      {
        ...percent('Charge for each month', '1', ['1', '1.5', '2']),
        help: 'Check what the law allows where you sell.',
      },
    ],
  ),
  term(
    'delivery-days',
    'delivery',
    'Delivery time',
    'You deliver after confirmation',
    'We deliver to {{place}} within {{days}} working days of order confirmation, as long as the goods are in stock.',
    [
      place('Delivery address', 'your address in Cairo'),
      days('Working days', '7', ['2', '5', '7', '14']),
    ],
  ),
  term(
    'pickup',
    'delivery',
    'Collection',
    'The customer picks it up',
    'The goods are ready for collection at {{place}} from {{ready_date}}, {{hours}}. Please bring this document.',
    [
      place('Collection address', 'our warehouse in Giza'),
      {
        key: 'ready_date',
        label: 'Ready from',
        type: 'date',
        options: [{ value: '@today+1b' }, { value: '@today+3b' }, { value: '@today+1w' }],
      },
      {
        key: 'hours',
        label: 'Hours',
        placeholder: 'Saturday to Thursday, 09:00 to 16:00',
        remember: true,
      },
    ],
  ),
  term(
    'part-deliveries',
    'delivery',
    'Delivery in parts',
    'Not everything is in stock at once',
    'We may deliver in more than one part. Each delivery is invoiced when it leaves us, and there is no extra delivery charge.',
  ),
  term(
    'incoterm',
    'delivery',
    'Export delivery (Incoterms)',
    'You ship to another country',
    'Delivery: {{rule}} {{place}}, Incoterms 2020.',
    [
      {
        key: 'rule',
        label: 'Rule',
        type: 'choice',
        optional: false,
        options: [
          { value: 'EXW', label: 'EXW: they collect' },
          { value: 'FCA', label: 'FCA: you hand it to the carrier' },
          { value: 'FOB', label: 'FOB: on board the ship' },
          { value: 'CIF', label: 'CIF: freight and insurance paid' },
          { value: 'DAP', label: 'DAP: delivered, they pay import tax' },
          { value: 'DDP', label: 'DDP: delivered, all paid' },
        ],
      },
      place('Named place', 'Port of Alexandria'),
    ],
  ),
  term(
    'check-on-arrival',
    'after',
    'Check on arrival',
    'Protects both sides after delivery',
    'Please check the goods when they arrive and tell us about damage or missing items within {{days}} days.',
    [days('Days', '3', ['2', '3', '7'])],
  ),
  term(
    'returns',
    'after',
    'Returns',
    'You take unused goods back',
    'You may return unused items in their original packaging within {{days}} days of delivery, with this document.{{#if who_pays is "customer"}} You pay for the return delivery.{{/if}}{{#if who_pays is "us"}} We pay for the return delivery.{{/if}}',
    [
      days('Days', '14', ['7', '14', '30']),
      {
        key: 'who_pays',
        label: 'Who pays for the return',
        type: 'choice',
        optional: false,
        options: [
          { value: 'customer', label: 'The customer' },
          { value: 'us', label: 'We do' },
          { value: 'open', label: 'Do not say' },
        ],
      },
    ],
  ),
  term(
    'warranty',
    'after',
    'Warranty',
    'You repair or replace faulty goods',
    'We repair or replace parts with a manufacturing fault for {{months}} months from delivery. This does not cover normal wear, misuse, or repairs by others.',
    [days('Months', '12', ['6', '12', '24'], 'months')],
  ),
  term(
    'changes',
    'legal',
    'Changes to the order',
    'Services and made-to-order work',
    'Changes after confirmation are priced separately and may move the delivery date. We start on them once you agree in writing.',
  ),
  term(
    'cancellation',
    'legal',
    'Cancellation',
    'You reserve time or material',
    'You may cancel free of charge until {{days}} days before the agreed date. After that, we charge {{percent}} of the total.',
    [days('Days before', '7', ['2', '7', '14']), percent('Charge', '50', ['25', '50', '100'])],
  ),
  term(
    'ownership',
    'legal',
    'Ownership until paid',
    'You deliver before you are paid',
    'The goods remain the property of {{company}} until they are paid in full.',
    [company],
  ),
];
