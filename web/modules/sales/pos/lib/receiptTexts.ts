import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';

export const RECEIPT_TEXT_PARTS = [
  {
    key: 'footer_text',
    label: 'Last lines',
    multiline: true,
    separator: '\n',
    separate: true,
    optional: true,
    placeholder: 'Exchanges within {{days}} days with this receipt.',
  },
  {
    key: 'promotional_message',
    label: 'Promotion line',
    multiline: true,
    separator: ' | ',
    separate: true,
    optional: true,
    placeholder: 'Follow us on {{network}}: {{account}}',
  },
] as const;

export const RECEIPT_TEXT_CATEGORIES = [
  { id: 'rules', label: 'Returns and warranty' },
  { id: 'info', label: 'Useful to know' },
  { id: 'again', label: 'Bring them back' },
] as const;

type ReceiptText = TemplateDefinition<{
  readonly footer_text: string;
  readonly promotional_message: string;
}>;

const picks = (...values: readonly string[]) => values.map((value) => ({ value }));
const remembered = (
  key: string,
  label: string,
  placeholder: string,
  options?: readonly string[],
): TemplateVariable => ({
  key,
  label,
  placeholder,
  remember: true,
  options: options?.map((value) => ({ value })),
});
const phone: TemplateVariable = {
  key: 'phone',
  label: 'Phone',
  type: 'phone',
  placeholder: '+20 100 123 4567',
  remember: true,
};

export const RECEIPT_TEXT_VARIABLES: readonly TemplateVariable[] = [
  { key: 'company', label: 'Your shop', placeholder: 'Nile Home Store' },
  { key: 'days', label: 'Days', type: 'number', options: picks('7', '14', '30') },
  phone,
];

const line = (
  id: string,
  category: string,
  title: string,
  when: string,
  text: { readonly footer?: string; readonly promotion?: string },
  variables: readonly TemplateVariable[],
): ReceiptText => ({
  id: `receipt-${id}`,
  title,
  when,
  category,
  payload: { footer_text: text.footer ?? '', promotional_message: text.promotion ?? '' },
  variables,
});

/** Lines for a receipt with one shop's own facts in them. */
export const RECEIPT_TEXTS: readonly ReceiptText[] = [
  line(
    'returns',
    'rules',
    'Exchange and refund days',
    'You take items back',
    {
      footer:
        'Exchanges within {{days}} days with this receipt.{{#if refund is "yes"}} Refunds go back the way you paid.{{/if}}{{#if refund is "no"}} We exchange items and do not refund them.{{/if}}',
    },
    [
      { key: 'days', label: 'Days', type: 'number', options: picks('7', '14', '30') },
      {
        key: 'refund',
        label: 'Do you refund?',
        type: 'choice',
        optional: false,
        options: [
          { value: 'yes', label: 'Yes' },
          { value: 'no', label: 'Exchange only' },
          { value: 'open', label: 'Do not say' },
        ],
      },
    ],
  ),
  line(
    'warranty',
    'rules',
    'Warranty',
    'Devices, furniture, tools',
    {
      footer:
        'Warranty: {{months}} months from today. Bring this receipt. Call {{phone}} for help.',
    },
    [{ key: 'months', label: 'Months', type: 'number', options: picks('6', '12', '24') }, phone],
  ),
  line(
    'wifi',
    'info',
    'Wi-Fi name and password',
    'Guests stay a while',
    { footer: 'Wi-Fi: {{network_name}}\nPassword: {{guest_password}}' },
    [
      remembered('network_name', 'Wi-Fi name', 'Cafe Guest'),
      {
        ...remembered('guest_password', 'Guest password', 'coffee2026'),
        help: 'Use a guest network. Everyone with a receipt can read it.',
      },
    ],
  ),
  line(
    'hours',
    'info',
    'Opening hours',
    'People ask when you are open',
    { footer: 'Open {{hours}}' },
    [remembered('hours', 'Hours', 'every day from 10:00 to 23:00')],
  ),
  line(
    'help',
    'info',
    'How to reach you',
    'Someone has a question at home',
    { footer: 'Something not right? Call or message us: {{phone}}' },
    [phone],
  ),
  line(
    'follow',
    'again',
    'Follow you online',
    'You post new things often',
    { promotion: 'Follow us on {{network}}: {{account}}' },
    [
      remembered('network', 'Where', 'Instagram', ['Instagram', 'Facebook', 'TikTok', 'WhatsApp']),
      remembered('account', 'Account', '@nilehomestore'),
    ],
  ),
  line(
    'review',
    'again',
    'Ask for a review',
    'Your rating brings new customers',
    { promotion: 'Happy with us? Tell others on {{place}}.' },
    [remembered('place', 'Where', 'Google Maps', ['Google Maps', 'Facebook', 'TripAdvisor'])],
  ),
  line(
    'next-visit',
    'again',
    'Reason to come back',
    'A small thank you on the next visit',
    { promotion: 'Show this receipt before {{until | date:"short"}} and get {{offer}}.' },
    [
      { key: 'offer', label: 'What they get', placeholder: '10% off your next order' },
      {
        key: 'until',
        label: 'Until',
        type: 'date',
        defaultValue: '@today+30d',
        options: picks('@today+14d', '@today+30d', '@monthEnd'),
        help: 'The date is the same on every receipt until you change it.',
      },
    ],
  ),
  line(
    'delivery',
    'again',
    'You deliver',
    'Customers live nearby',
    { promotion: 'Stay home next time. We deliver{{#if area}} in {{area}}{{/if}}: {{phone}}' },
    [{ ...remembered('area', 'Area', 'Maadi and Zahraa'), optional: true }, phone],
  ),
];
