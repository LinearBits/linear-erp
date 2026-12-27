import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';

/** The server puts the reader's name in place of `{name}` when it sends; everything else is filled here. */
export type CampaignWords = {
  readonly subject: string;
  readonly message: string;
  readonly button_label: string;
  readonly button_url: string;
};
export type CampaignTemplate = TemplateDefinition<CampaignWords>;

export const CAMPAIGN_PARTS = [
  { key: 'subject', label: 'Subject', maxLength: 200, placeholder: '{{offer}} until {{end_date}}' },
  {
    key: 'message',
    label: 'Message',
    multiline: true,
    formatted: true,
    maxLength: 10_000,
    placeholder: 'Hello {name},\n\nWrite {name} where the customer’s name goes.',
  },
  {
    key: 'button_label',
    label: 'Button',
    maxLength: 60,
    optional: true,
    placeholder: 'See the offers',
  },
  {
    key: 'button_url',
    label: 'Where the button goes',
    optional: true,
    placeholder: '{{link}}',
  },
] as const;

export const CAMPAIGN_CATEGORIES = [
  { id: 'welcome', label: 'Welcome' },
  { id: 'offers', label: 'Offers and new products' },
  { id: 'loyalty', label: 'Regular customers' },
  { id: 'dates', label: 'Events and visits' },
  { id: 'news', label: 'Practical news' },
  { id: 'feedback', label: 'Ask for feedback' },
] as const;

export const company: TemplateVariable = {
  key: 'company',
  label: 'Your company',
  placeholder: 'Nile Home Store',
};
export const link: TemplateVariable = {
  key: 'link',
  label: 'Where the button goes',
  type: 'url',
  placeholder: 'https://example.com/offers',
};
export const offer: TemplateVariable = {
  key: 'offer',
  label: 'The offer',
  placeholder: '20% off all lamps',
  options: [
    { value: '10% off your order', label: '10% off' },
    { value: '20% off your order', label: '20% off' },
    { value: 'Free delivery', label: 'Free delivery' },
    { value: 'Buy two, get one free', label: '2 + 1' },
  ],
};
export const code: TemplateVariable = {
  key: 'code',
  label: 'Code',
  placeholder: 'SPRING20',
  optional: true,
  help: 'Leave it empty when no code is needed.',
};
export const date = (
  key: string,
  label: string,
  defaultValue?: string,
  options?: readonly string[],
): TemplateVariable => ({
  key,
  label,
  type: 'date',
  defaultValue,
  options: options?.map((value) => ({ value })),
});
export const endDate = date('end_date', 'Last day', '@today+14d', [
  '@today+7d',
  '@today+14d',
  '@monthEnd',
]);
export const place: TemplateVariable = {
  key: 'place',
  label: 'Where',
  placeholder: 'in our store in Zamalek',
  options: [{ value: 'in our store' }, { value: 'online' }, { value: 'in our store and online' }],
};

export const CAMPAIGN_VARIABLES: readonly TemplateVariable[] = [
  company,
  offer,
  code,
  endDate,
  link,
  place,
];

export const CODE_LINE = '\n{{#if code}}\n\nYour code: **{{code}}**\n{{/if}}';
