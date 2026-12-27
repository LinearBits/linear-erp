import {
  renderTemplatePayload,
  resolveDynamicValue,
  type TemplateDefinition,
  type TemplateValues,
  type TemplateVariable,
} from '@linearbits/shared/templates';
import type { TemplateGalleryCategory } from '@linearbits/shared/templates/ui';
import { formatMoney } from '@erp/kit/format';
import { daysLabel, type NoticeDraft, type NoticeStage } from './collections';

type ReminderWords = { readonly subject: string; readonly message: string };
type ReminderTemplate = TemplateDefinition<ReminderWords>;

export const REMINDER_PARTS = [
  {
    key: 'subject',
    label: 'Subject',
    maxLength: 200,
    placeholder: '{{amount}} is past due',
  },
  {
    key: 'message',
    label: 'Message',
    multiline: true,
    maxLength: 4000,
    placeholder: 'Hello {{customer}},\n\nThe invoices are listed below this message.',
  },
] as const;

export const REMINDER_CATEGORIES: readonly TemplateGalleryCategory[] = [
  { id: 'reminder', label: 'First reminder' },
  { id: 'second_notice', label: 'Second notice' },
  { id: 'final_notice', label: 'Final notice' },
];

const customer: TemplateVariable = {
  key: 'customer',
  label: 'Customer',
  placeholder: 'Cairo Bakery',
};
const amount: TemplateVariable = {
  key: 'amount',
  label: 'Amount past due',
  placeholder: 'EGP 12,500.00',
};
const late: TemplateVariable = {
  key: 'late',
  label: 'How late the oldest invoice is',
  placeholder: '20 days',
};
const invoices: TemplateVariable = {
  key: 'invoices',
  label: 'Invoices',
  placeholder: 'INV-104 and INV-109',
};
const company: TemplateVariable = {
  key: 'company',
  label: 'Your company',
  placeholder: 'Nile Home Store',
};
const sender: TemplateVariable = {
  key: 'sender',
  label: 'Your name',
  placeholder: 'Salma Adel',
  optional: true,
};
const day = (key: string, label: string, defaultValue?: string): TemplateVariable => ({
  key,
  label,
  type: 'date',
  defaultValue,
  options: defaultValue
    ? [{ value: '@today+3b' }, { value: '@today+1w' }, { value: '@today+2w' }]
    : undefined,
});
const payBy = day('pay_by', 'Pay by', '@today+1w');
const phone: TemplateVariable = {
  key: 'phone',
  label: 'Phone to call',
  type: 'phone',
  placeholder: '+20 2 1234 5678',
  remember: true,
};

/** What a reminder knows by itself; the rest is asked. */
export const REMINDER_VARIABLES: readonly TemplateVariable[] = [
  customer,
  amount,
  late,
  invoices,
  payBy,
  company,
  sender,
];

const SIGN = '\n\n{{#if sender}}\n{{sender}}\n{{/if}}\n{{company}}';

export const REMINDER_TONES = ['friendly', 'direct', 'formal'] as const;
export type ReminderTone = (typeof REMINDER_TONES)[number];

const tone: TemplateVariable = {
  key: 'tone',
  label: 'Tone',
  type: 'choice',
  optional: false,
  defaultValue: 'friendly',
  options: [
    { value: 'friendly', label: 'Friendly' },
    { value: 'direct', label: 'Direct' },
    { value: 'formal', label: 'Formal' },
  ],
};

/** One reminder in three voices; every voice says the same facts and the same next step. */
const voices = (words: Readonly<Record<ReminderTone, string>>) =>
  REMINDER_TONES.map((voice) => `{{#if tone is "${voice}"}}${words[voice]}{{/if}}`).join('');

function reminder(
  stage: NoticeStage,
  id: string,
  title: string,
  when: string,
  subject: string,
  message: string,
  variables: readonly TemplateVariable[],
): ReminderTemplate {
  return {
    id: `reminder-${id}`,
    title,
    when,
    category: stage,
    payload: { subject, message: message + SIGN },
    variables: [customer, ...variables, company, sender],
  };
}

const TONE_REMINDERS: Readonly<Record<NoticeStage, ReminderTemplate>> = {
  reminder: reminder(
    'reminder',
    'first',
    'First reminder',
    'The due date has passed and you have not written yet',
    voices({
      friendly: 'A quick reminder from {{company}}',
      direct: '{{amount}} is past due',
      formal: 'Reminder: overdue balance of {{amount}}',
    }),
    voices({
      friendly:
        'Hello {{customer}},\n\nI hope all is well. {{amount}} is past its due date, and it may simply have slipped through. The invoices are listed below.\n\nCould you take a look and let us know when to expect it? If you have already paid, thank you, and please ignore this message.',
      direct:
        'Hello {{customer}},\n\n{{amount}} is past its due date. The invoices are listed below. Please pay by {{pay_by}}.\n\nIf you have already paid, please ignore this message. If an invoice is wrong, tell us which one.',
      formal:
        'Dear {{customer}},\n\nOur records show an overdue balance of {{amount}}. The invoices are listed below.\n\nWe kindly ask you to settle this amount by {{pay_by}}. If payment has already been made, please disregard this letter. If you question any of the invoices, please inform us in writing.',
    }),
    [tone, amount, payBy],
  ),
  second_notice: reminder(
    'second_notice',
    'second',
    'Second notice',
    'You wrote before and nothing came',
    voices({
      friendly: 'Can we help you settle {{amount}}?',
      direct: 'Second notice: {{amount}} is still unpaid',
      formal: 'Second notice: overdue balance of {{amount}}',
    }),
    voices({
      friendly:
        'Hello {{customer}},\n\nI am writing again about {{amount}}, which is still open. The oldest invoice is now {{late}} late. The invoices are listed below.\n\nIs something holding the payment up? If you need a copy, a correction or a little more time, tell us and we will sort it out together. Otherwise please pay by {{pay_by}}.',
      direct:
        'Hello {{customer}},\n\nWe wrote to you before about {{amount}} and have not received it. The oldest invoice is {{late}} late.\n\nPlease pay the invoices below by {{pay_by}}, or reply today with the date you will pay.',
      formal:
        'Dear {{customer}},\n\nWe refer to our earlier reminder. The balance of {{amount}} remains unpaid, and the oldest invoice is {{late}} overdue.\n\nWe ask you to pay the invoices listed below by {{pay_by}}, or to inform us in writing of the date on which payment will be made.',
    }),
    [tone, amount, late, payBy],
  ),
  final_notice: reminder(
    'final_notice',
    'final',
    'Final notice',
    'The last message before you stop selling on credit',
    voices({
      friendly: 'Please talk to us about {{amount}}',
      direct: 'Final notice: {{amount}} is due now',
      formal: 'Final notice: overdue balance of {{amount}}',
    }),
    voices({
      friendly:
        'Hello {{customer}},\n\nWe value working with you, so I would rather hear from you than send another reminder. {{amount}} is still open, and the oldest invoice is {{late}} late.\n\nPlease pay by {{pay_by}}, or call us before then to agree on a plan. If we do not hear from you, we will have to stop supplying on credit.',
      direct:
        'Hello {{customer}},\n\n{{amount}} is still unpaid, and the oldest invoice is {{late}} late. This is our last reminder.\n\nPay the invoices below by {{pay_by}}, or contact us before that day to agree on a payment plan. After it, we stop supplying on credit and take further steps to collect the amount.',
      formal:
        'Dear {{customer}},\n\nDespite our earlier reminders, the balance of {{amount}} remains unpaid. The oldest invoice is {{late}} overdue.\n\nWe ask you to pay the invoices listed below in full by {{pay_by}}, or to contact us before that date to agree on a payment plan. Failing this, we will stop supplying on credit and take further steps to recover the amount.',
    }),
    [tone, amount, late, payBy],
  ),
};

const SITUATIONS: readonly ReminderTemplate[] = [
  reminder(
    'reminder',
    'which-day',
    'Ask only for a payment date',
    'You need to plan your cash, not to push',
    'When can we expect {{amount}}?',
    'Hello {{customer}},\n\nWe are planning our payments for this month and {{amount}} from you is still open. The invoices are listed below.\n\nCould you reply with the date you expect to pay? One line is enough.',
    [amount],
  ),
  reminder(
    'reminder',
    'check-received',
    'Check that they have the invoice',
    'A new customer, or a new contact in their accounts team',
    'Did you receive {{invoices}}?',
    'Hello {{customer}},\n\nI want to make sure {{invoices}} reached the right person. The due date has passed and we have not seen a payment.\n\nIf you need another copy, a purchase order number on it, or a different billing address, tell me and I will send it today.',
    [invoices],
  ),
  reminder(
    'reminder',
    'good-customer',
    'A customer who usually pays on time',
    'It is not like them to be late',
    'This is not like you, {{customer}}',
    'Hello {{customer}},\n\nYou always pay on time, so I expect {{amount}} was simply missed. The invoices are listed below.\n\nIs everything all right with the order? If something was not as you expected, please tell me. If not, a payment by {{pay_by}} would be a great help.',
    [amount, payBy],
  ),
  reminder(
    'second_notice',
    'broken-promise',
    'They promised a date and it passed',
    'You logged a promise that was not kept',
    'The payment you promised for {{promised | date:"short"}}',
    'Hello {{customer}},\n\nYou told us that {{amount}} would be paid on {{promised}}. It has not arrived.\n\nPlease check whether the transfer was sent. If it was, reply with the transfer receipt. If it was not, please send it by {{pay_by}}.',
    [amount, day('promised', 'The day they promised'), day('pay_by', 'Pay by', '@today+3b')],
  ),
  reminder(
    'second_notice',
    'part-paid',
    'Part of it was paid',
    'Thank them, and ask for the rest',
    'Thank you for your payment. {{amount}} is still open',
    'Hello {{customer}},\n\nThank you for the {{paid}} we received{{#if paid_on}} on {{paid_on}}{{/if}}. {{amount}} is still past due. The open invoices are listed below.\n\nPlease pay the rest by {{pay_by}}. If you held it back on purpose, tell us why so we can fix it.',
    [
      { key: 'paid', label: 'What they paid', type: 'money', placeholder: '5,000' },
      { ...day('paid_on', 'When it arrived'), optional: true },
      amount,
      payBy,
    ],
  ),
  reminder(
    'second_notice',
    'plan',
    'Offer to pay in parts',
    'They want to pay but cannot pay all of it now',
    'A payment plan for {{amount}}',
    'Hello {{customer}},\n\n{{amount}} is past due, and I understand that paying it all at once may be hard.\n\nWe can split it into {{parts}} equal payments, the first by {{first_payment}} and then one every month. Deliveries continue as long as each payment arrives on time.\n\nReply “yes” if this works for you, or suggest what would.',
    [
      amount,
      {
        key: 'parts',
        label: 'Number of payments',
        type: 'number',
        options: [{ value: '2' }, { value: '3' }, { value: '4' }, { value: '6' }],
      },
      day('first_payment', 'First payment by', '@today+1w'),
    ],
  ),
  reminder(
    'second_notice',
    'disputed',
    'They say an invoice is wrong',
    'Settle the rest while you look into one invoice',
    'Your question about invoice {{invoice}}',
    'Hello {{customer}},\n\nYou told us that invoice {{invoice}} is not right{{#if issue}}: {{issue}}{{/if}}. We are checking it and will answer you by {{answer_by}}.\n\nThe other invoices below are not affected. Please pay those by {{pay_by}} while we look into this one.',
    [
      { key: 'invoice', label: 'Invoice in question', placeholder: 'INV-104' },
      {
        key: 'issue',
        label: 'What they say is wrong',
        optional: true,
        placeholder: 'the quantity is 10, not 12',
      },
      day('answer_by', 'You answer by', '@today+3b'),
      payBy,
    ],
  ),
  reminder(
    'final_notice',
    'call-us',
    'Ask them to call before it goes further',
    'They stopped answering',
    'Please call us about {{amount}} before {{pay_by | date:"short"}}',
    'Hello {{customer}},\n\nWe have written several times about {{amount}} and have had no answer. The oldest invoice is {{late}} late.\n\nPlease call me at {{phone}} before {{pay_by}}. A short call now can still settle this between us.',
    [amount, late, phone, day('pay_by', 'Call before', '@today+3b')],
  ),
  reminder(
    'final_notice',
    'prepay-only',
    'New orders need payment first',
    'You keep selling to them, but not on credit',
    'New orders need payment in advance until {{amount}} is settled',
    'Hello {{customer}},\n\n{{amount}} is still unpaid, and the oldest invoice is {{late}} late. From {{from_day}} we can only ship new orders that are paid in advance.\n\nOnce the invoices below are paid, your usual terms can return. If you would like to pay in parts, tell us what you can do each month.',
    [amount, late, day('from_day', 'Starts on', '@today+1w')],
  ),
];

/** The wordings for one stage, its three-voice reminder first. */
export function reminderTemplates(stage: NoticeStage): readonly ReminderTemplate[] {
  return BY_STAGE[stage];
}

const BY_STAGE = Object.fromEntries(
  Object.entries(TONE_REMINDERS).map(([stage, first]) => [
    stage,
    [first, ...SITUATIONS.filter((template) => template.category === stage)],
  ]),
) as unknown as Readonly<Record<NoticeStage, readonly ReminderTemplate[]>>;

function invoiceNumbers(draft: NoticeDraft): string {
  const numbers = draft.totals.flatMap((total) =>
    total.invoices.map((invoice) => invoice.number || invoice.id),
  );
  if (numbers.length > 3) return `${numbers.slice(0, 2).join(', ')} and ${numbers.length - 2} more`;
  return numbers.join(', ').replace(/, ([^,]*)$/, ' and $1');
}

/** What the open reminder can fill by itself. */
export function reminderFacts(draft: NoticeDraft): TemplateValues {
  return {
    customer: draft.customer_name,
    amount: draft.totals.map((total) => formatMoney(total.overdue, total.currency)).join(' and '),
    late: daysLabel(draft.days_overdue),
    invoices: invoiceNumbers(draft),
  };
}

/** The stage's reminder in one voice, ready to send: nothing in it is asked. */
export function reminderInTone(
  stage: NoticeStage,
  voice: ReminderTone,
  facts: TemplateValues,
): ReminderWords {
  const { payload, variables = [] } = TONE_REMINDERS[stage];
  const known = {
    ...facts,
    company: facts['company'] || 'Accounts',
    customer: facts['customer'] || 'customer',
    pay_by: resolveDynamicValue('@today+1w'),
    tone: voice,
  };
  const { subject, message } = renderTemplatePayload(payload, known, { variables });
  return { subject, message: message.trim() };
}
