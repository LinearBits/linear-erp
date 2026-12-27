import { date, reply, type ReplyTemplate } from './replyParts';

export const BILLING_REPLIES: readonly ReplyTemplate[] = [
  reply(
    'refund-approved',
    'billing',
    'Your refund is approved',
    'You agreed to give the money back',
    `Your refund of {{amount}} for {{reference}} is approved. It goes back {{method}}, and you should see it by {{refund_by | date:"full"}}. Some banks take a few days longer to show it.

If it is not there by then, answer this message and I will send you the proof of payment.`,
    [
      { key: 'amount', label: 'Refund amount', type: 'money' },
      { key: 'reference', label: 'Order or invoice', placeholder: 'invoice INV-001284' },
      {
        key: 'method',
        label: 'How it goes back',
        placeholder: 'to the card you paid with',
        options: [
          { value: 'to the card you paid with', label: 'Card' },
          { value: 'to your bank account', label: 'Bank' },
          { value: 'as credit on your account', label: 'Account credit' },
          { value: 'in cash at our store', label: 'Cash' },
        ],
      },
      date('refund_by', 'Arrives by', '@today+5b', ['@today+3b', '@today+5b', '@today+10b']),
    ],
  ),
  reply(
    'refund-declined',
    'billing',
    'We cannot refund this',
    'The request is outside your return terms',
    `Thank you for your patience while I checked {{reference}}. I am sorry, but we cannot refund it. {{reason}}

What I can do is {{offer}}. If that helps, answer this message and I will arrange it today.

If you think I have missed something, tell me and I will ask my manager to look at it again.`,
    [
      { key: 'reference', label: 'Order or invoice', placeholder: 'order SO-001284' },
      {
        key: 'reason',
        label: 'The reason',
        type: 'longText',
        placeholder: 'It was bought 60 days ago, and our terms allow returns within 14 days.',
        help: 'One or two full sentences.',
      },
      {
        key: 'offer',
        label: 'What you can do instead',
        placeholder: 'repair it at half price',
      },
    ],
  ),
  reply(
    'invoice-copy',
    'billing',
    'Here is your invoice',
    'They need a copy or a correction',
    `{{#if kind is "copy"}}Here is a copy of invoice {{invoice}}, as you asked.{{/if}}{{#if kind is "corrected"}}Thank you for spotting the mistake on invoice {{invoice}}. Here is the corrected one. Please use it in place of the first.{{/if}}

If your accountant needs anything else on it, such as a tax number or a purchase order number, tell me and I will add it.`,
    [
      {
        key: 'kind',
        label: 'What you send',
        type: 'choice',
        optional: false,
        defaultValue: 'copy',
        options: [
          { value: 'copy', label: 'A copy' },
          { value: 'corrected', label: 'A corrected invoice' },
        ],
      },
      { key: 'invoice', label: 'Invoice number', placeholder: 'INV-001284' },
    ],
  ),
  reply(
    'payment-failed',
    'billing',
    'Your payment did not go through',
    'A card or transfer was refused',
    `Your payment of {{amount}} for {{reference}} did not go through, and you have not been charged. This is often a limit set by the bank or an expired card.

You can {{pay_how}}. We keep your order until {{hold_until | date:"full"}}.`,
    [
      { key: 'amount', label: 'Amount', type: 'money' },
      { key: 'reference', label: 'Order or invoice', placeholder: 'order SO-001284' },
      {
        key: 'pay_how',
        label: 'How they can pay',
        placeholder: 'try again with another card, or pay by bank transfer',
        remember: true,
      },
      date('hold_until', 'You keep the order until', '@today+3b', ['@today+3b', '@today+5b']),
    ],
  ),
  reply(
    'charged-twice',
    'billing',
    'You were charged twice',
    'After you have returned the second payment',
    `You are right, and I am sorry. We took {{amount}} twice for {{reference}}.

I have returned the second payment today. It should be back with you by {{refund_by | date:"full"}}. Your order is not affected.`,
    [
      { key: 'amount', label: 'Amount', type: 'money' },
      { key: 'reference', label: 'Order or invoice', placeholder: 'order SO-001284' },
      date('refund_by', 'Back with them by', '@today+5b', ['@today+3b', '@today+5b', '@today+10b']),
    ],
  ),
];
