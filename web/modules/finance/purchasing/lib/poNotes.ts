import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';

export const PO_NOTE_PARTS = [
  {
    key: 'text',
    label: 'Note',
    multiline: true,
    separator: '\n',
    placeholder: 'Deliver to {{place}} between {{open_from}} and {{open_to}}.',
  },
] as const;

export const PO_NOTE_CATEGORIES = [
  { id: 'arrival', label: 'Delivery' },
  { id: 'quality', label: 'Quality and papers' },
  { id: 'money', label: 'Invoice and price' },
] as const;

const picks = (...values: readonly string[]) => values.map((value) => ({ value }));
const time = (key: string, label: string, placeholder: string): TemplateVariable => ({
  key,
  label,
  type: 'time',
  placeholder,
  remember: true,
});
const place: TemplateVariable = {
  key: 'place',
  label: 'Where',
  placeholder: 'the main warehouse, gate 2',
};
const contact: TemplateVariable = {
  key: 'contact',
  label: 'Person to ask for',
  placeholder: 'Karim, receiving',
};
const phone: TemplateVariable = {
  key: 'phone',
  label: 'Phone',
  type: 'phone',
  placeholder: '+20 100 123 4567',
};
const percent = (key: string, label: string, ...values: readonly string[]): TemplateVariable => ({
  key,
  label,
  type: 'percent',
  options: values.map((value) => ({ value, label: `${value}%` })),
});

export const PO_NOTE_VARIABLES: readonly TemplateVariable[] = [place, contact, phone];

type NoteTemplate = TemplateDefinition<{ readonly text: string }>;

function note(
  id: string,
  category: string,
  title: string,
  when: string,
  text: string,
  variables: readonly TemplateVariable[],
): NoteTemplate {
  return { id: `po-note-${id}`, title, when, category, payload: { text }, variables };
}

/** Notes with your own hours, places and limits in them. */
export const PO_NOTE_LIBRARY: readonly NoteTemplate[] = [
  note(
    'where-when',
    'arrival',
    'Where and when to deliver',
    'The driver needs a gate, a time and a name',
    'Deliver to {{place}} between {{open_from}} and {{open_to}}. Ask for {{contact}}, {{phone}}.',
    [
      place,
      time('open_from', 'Receiving opens', '09:00'),
      time('open_to', 'Receiving closes', '16:00'),
      contact,
      phone,
    ],
  ),
  note(
    'book-slot',
    'arrival',
    'Book a delivery slot',
    'You receive many deliveries a day',
    'Book a delivery slot with {{contact}}, {{phone}}, at least {{hours}} hours before. Without a slot the driver may have to wait.',
    [
      contact,
      phone,
      { key: 'hours', label: 'Hours before', type: 'number', options: picks('4', '24', '48') },
    ],
  ),
  note(
    'needed-by',
    'arrival',
    'Needed by a fixed day',
    'A late delivery is of no use',
    'We need these goods by {{needed_by | date:"full"}} for {{reason}}. If you cannot make this date, tell us before you accept the order.',
    [
      {
        key: 'needed_by',
        label: 'Needed by',
        type: 'date',
        options: picks('@today+3b', '@today+1w', '@today+2w'),
      },
      { key: 'reason', label: 'What it is for', placeholder: 'a store opening' },
    ],
  ),
  note(
    'split-delivery',
    'arrival',
    'Deliver in parts',
    'You have no room for everything at once',
    'Deliver in {{parts}} parts: the first on {{first_date}}, the rest {{interval}}. The price stays the same for all parts.',
    [
      { key: 'parts', label: 'Number of parts', type: 'number', options: picks('2', '3', '4') },
      { key: 'first_date', label: 'First delivery', type: 'date', options: picks('@today+1w') },
      {
        key: 'interval',
        label: 'Then',
        placeholder: 'every two weeks',
        options: picks('every week', 'every two weeks', 'every month'),
      },
    ],
  ),
  note(
    'cold-chain',
    'quality',
    'Keep it cold',
    'Food, medicine or flowers',
    'Keep the goods between {{low}} °C and {{high}} °C all the way. Bring the temperature record. We refuse goods that arrive warmer.',
    [
      { key: 'low', label: 'Coldest, in °C', type: 'number', options: picks('-22', '2') },
      { key: 'high', label: 'Warmest, in °C', type: 'number', options: picks('-18', '8') },
    ],
  ),
  note(
    'shelf-life',
    'quality',
    'Shortest shelf life',
    'Goods with an expiry date',
    'Every item must have at least {{months}} months left before it expires. Write the batch number and expiry date on the packing list.',
    [{ key: 'months', label: 'Months left', type: 'number', options: picks('3', '6', '12') }],
  ),
  note(
    'certificates',
    'quality',
    'Papers with the goods',
    'You must be able to prove quality or origin',
    'Send these papers with the delivery: {{papers}}. We cannot accept the goods without them.',
    [
      {
        key: 'papers',
        label: 'Papers',
        placeholder: 'certificate of analysis, certificate of origin',
        options: picks(
          'certificate of analysis',
          'certificate of origin',
          'warranty cards',
          'safety data sheets',
        ),
      },
    ],
  ),
  note(
    'sample-first',
    'quality',
    'Sample before production',
    'Made to order, printed or branded goods',
    'Send {{quantity}} for approval by {{sample_date}}. Start production only after we approve in writing.',
    [
      {
        key: 'quantity',
        label: 'How many samples',
        placeholder: 'two samples',
        options: picks('one sample', 'two samples', 'five samples'),
      },
      {
        key: 'sample_date',
        label: 'Samples by',
        type: 'date',
        options: picks('@today+1w', '@today+2w'),
      },
    ],
  ),
  note(
    'tolerance',
    'quality',
    'More or less than ordered',
    'Weight, fabric or bulk goods',
    'You may deliver up to {{percent}} more or less than we ordered. We pay for what arrives.',
    [percent('percent', 'Difference allowed', '2', '5', '10')],
  ),
  note(
    'invoice-to',
    'money',
    'Where to send the invoice',
    'Your accounts team works from one mailbox',
    'Send the invoice as a PDF to {{email}} with this purchase order number in the subject. Do not leave it with the driver.',
    [
      {
        key: 'email',
        label: 'Invoice email',
        type: 'email',
        placeholder: 'accounts@example.com',
        remember: true,
      },
    ],
  ),
  note(
    'late-delivery',
    'money',
    'If the delivery is late',
    'You agreed on this with the supplier',
    'As agreed, the price goes down by {{percent}} for each week the delivery is late{{#if limit}}, up to {{limit}} of the total{{/if}}.',
    [
      percent('percent', 'For each week', '1', '2', '5'),
      { ...percent('limit', 'At most', '10', '20'), optional: true },
    ],
  ),
  note(
    'fixed-price',
    'money',
    'Prices from a quotation',
    'You order at a quoted price',
    'The prices follow your quotation {{quotation}} from {{quotation_date}}. Tell us before you ship if anything is different.',
    [
      { key: 'quotation', label: 'Quotation number', placeholder: 'Q-2026-118' },
      { key: 'quotation_date', label: 'Date of the quotation', type: 'date' },
    ],
  ),
];
