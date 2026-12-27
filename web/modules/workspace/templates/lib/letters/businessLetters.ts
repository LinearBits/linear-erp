import {
  ADDRESS,
  ask,
  askDay,
  askMoney,
  CONTACT,
  letter,
  pick,
  values,
  type Letter,
} from './letterParts';

const CUSTOMER = ask('customer', 'Customer name', 'Lina Haddad', { group: 'Person' });
const SUPPLIER = ask('supplier', 'Supplier name', 'Delta Packaging', { group: 'Person' });
const CONTACT_PERSON = ask('contact', 'Contact person', 'Karim Said', {
  optional: true,
  group: 'Person',
});
const TO_CUSTOMER = '{{customer}}{{#if address}}\n{{address}}{{/if}}';
const TO_SUPPLIER =
  '{{supplier}}{{#if contact}}\n{{contact}}{{/if}}{{#if address}}\n{{address}}{{/if}}';
const HELLO_SUPPLIER = 'Dear {{contact | default:"partner"}},';
const PAY_TO = ask('pay_to', 'How to pay', 'bank transfer to our account at National Bank', {
  remember: true,
});
const OTHER = ask('other_party', 'The other side', 'Karim Said', {
  sources: ['other_party', 'contact', 'customer', 'employee', 'supplier'],
  group: 'Person',
});

export const BUSINESS_LETTERS: readonly Letter[] = [
  letter(
    'payment-demand',
    'customer',
    'Payment demand',
    'Reminders did not help and you need a formal letter',
    {
      to: TO_CUSTOMER,
      subject: 'Payment of {{amount_due | money}} is overdue',
      body: `Dear {{customer}},

Our records show that {{amount_due | money}} is still unpaid.

Invoices: {{invoices}}
Due since: {{due_since | date:"full"}}
Amount: {{amount_due | money}}

We wrote to you about this on {{last_reminder | date:"full"}} and have not received the payment or an answer.

Please pay the full amount by {{pay_by | date:"full"}}, by {{pay_to}}. Write the invoice number with the payment.

If you cannot pay it all at once, contact us before that date and we will agree on a plan. If we do not hear from you, {{next_step}}.

If you have already paid, please send us the receipt and accept our thanks. You can reach us at {{contact_line}}.

Sincerely,`,
    },
    [
      CUSTOMER,
      ADDRESS,
      askMoney('amount_due', 'Amount due', { placeholder: '4500' }),
      ask('invoices', 'Invoice numbers', 'INV-000214, INV-000231'),
      askDay('due_since', 'Due since'),
      askDay('last_reminder', 'Last reminder sent on'),
      askDay('pay_by', 'Pay by', { defaultValue: '@today+7b' }),
      PAY_TO,
      ask('next_step', 'What happens next', 'we will stop new orders on account', {
        options: values(
          'we will stop new orders on account',
          'we will pass this to our lawyer',
          'we will have to take further steps',
        ),
        help: 'Write only what you will really do.',
      }),
      CONTACT,
    ],
  ),
  letter(
    'statement-cover',
    'customer',
    'Statement cover letter',
    'You send a statement of account on paper',
    {
      to: TO_CUSTOMER,
      subject: 'Your statement for {{period}}',
      body: `Dear {{customer}},

With this letter you find your statement for {{period}}. It lists every invoice, payment and credit in that time.
{{#if balance is "open"}}

Open balance: {{amount_due | money}}
Please pay by: {{pay_by | date:"full"}}
How to pay: {{pay_to}}
{{/if}}
{{#if balance is "clear"}}

Nothing is open. Thank you for paying on time.
{{/if}}

Please compare the statement with your own records. If something is different, tell us by {{check_by | date:"full"}} at {{contact_line}} and we will look at it together.

Thank you for your business.

Sincerely,`,
    },
    [
      CUSTOMER,
      ADDRESS,
      ask('period', 'Period', 'December 2026', {
        options: values('@month', '@month-1m', '@quarter', '@year'),
      }),
      pick('balance', 'Is something open?', [
        ['open', 'Yes, a balance is open'],
        ['clear', 'No, all is paid'],
      ]),
      askMoney('amount_due', 'Open balance', { placeholder: '4500' }),
      askDay('pay_by', 'Pay by', { defaultValue: '@today+10b' }),
      PAY_TO,
      askDay('check_by', 'Tell us about differences by', { defaultValue: '@today+2w' }),
      CONTACT,
    ],
  ),
  letter(
    'complaint-answer',
    'customer',
    'Answer to a complaint',
    'Something went wrong and an email is not enough',
    {
      to: TO_CUSTOMER,
      subject: 'Your complaint about {{topic}}',
      body: `Dear {{customer}},

Thank you for telling us about {{topic}}. I am sorry. This is not how we want to treat you.

I looked into it myself. {{what_happened}}.

To put it right, {{remedy}}. You will have this by {{done_by | date:"full"}}.

So that it does not happen again, {{change}}.

If you are still not satisfied, please contact me directly at {{contact_line}}.

Sincerely,`,
    },
    [
      CUSTOMER,
      ADDRESS,
      ask('topic', 'What it is about', 'the damaged sofa'),
      ask('what_happened', 'What you found', 'The sofa left our store without corner protection'),
      ask('remedy', 'How you put it right', 'we will replace it and collect the old one for free'),
      askDay('done_by', 'Done by', { defaultValue: '@today+5b' }),
      ask('change', 'What you change', 'every sofa is now checked and photographed before loading'),
      CONTACT,
    ],
  ),
  letter(
    'supplier-welcome',
    'supplier',
    'Welcome a new supplier',
    'You start to buy and want no surprises',
    {
      to: TO_SUPPLIER,
      subject: 'Working together: how we order, receive and pay',
      body: `${HELLO_SUPPLIER}

We are happy to work with {{supplier}}. This letter explains how we work, so that orders and payments go smoothly from the first day.

Orders: {{orders}}
Deliveries: {{deliveries}}
Invoices: {{invoices_to}}
Payment: {{payment_terms}}
Your contact here: {{our_contact}}

Please write our purchase order number on every delivery note and invoice. An invoice without it takes longer to pay.

To set up your account, please send us by {{papers_by | date:"full"}}:

- your tax registration and trade license
- your bank details on company letterhead, signed
- the name and phone number of the person we call about orders

If your bank details ever change, we will always call you to confirm before we pay.

We look forward to a good and long business relationship.

Sincerely,`,
    },
    [
      SUPPLIER,
      CONTACT_PERSON,
      ADDRESS,
      ask('orders', 'How you order', 'by email, always with a purchase order number'),
      ask('deliveries', 'When you receive goods', 'Sunday to Thursday, 9:00 to 14:00, back gate', {
        remember: true,
      }),
      ask('invoices_to', 'Where invoices go', 'accounts@nilehome.example', { remember: true }),
      ask('payment_terms', 'When you pay', '30 days after the invoice', {
        options: values('on delivery', '15 days after the invoice', '30 days after the invoice'),
      }),
      ask('our_contact', 'Their contact here', 'Hany Lotfy, purchasing, +20 100 123 4567', {
        remember: true,
      }),
      askDay('papers_by', 'Papers by', { defaultValue: '@today+5b' }),
    ],
  ),
  letter(
    'delivery-problem',
    'supplier',
    'Problem with a delivery',
    'Goods came late, broken or not as ordered',
    {
      to: TO_SUPPLIER,
      subject: 'Order {{po_number}}: {{problem}}',
      body: `${HELLO_SUPPLIER}

We received your delivery for order {{po_number}} on {{received_on | date:"full"}}. There is a problem with it: {{problem}}.

Items: {{items}}
What we found: {{details}}

Please {{request}} by {{fix_by | date:"full"}}.{{#if photos is "yes"}} We have photos and can send them to you.{{/if}}
{{#if payment is "hold"}}

We will hold the payment for these items until this is solved. The rest of your invoice will be paid as usual.
{{/if}}

We value working with you and want to solve this quickly. Please contact {{contact_line}}.

Sincerely,`,
    },
    [
      SUPPLIER,
      CONTACT_PERSON,
      ADDRESS,
      ask('po_number', 'Purchase order', 'PO-000118'),
      askDay('received_on', 'Received on'),
      ask('problem', 'The problem', 'damaged goods', {
        options: values('damaged goods', 'missing items', 'wrong items', 'late delivery'),
      }),
      ask('items', 'Items and quantity', '24 gift boxes, large'),
      ask('details', 'What you found', 'the corners are crushed and the lids do not close'),
      ask('request', 'What you ask for', 'send replacements', {
        options: values('send replacements', 'send the missing items', 'send a credit note'),
      }),
      askDay('fix_by', 'By when', { defaultValue: '@today+5b' }),
      pick('photos', 'Do you have photos?', [
        ['no', 'No'],
        ['yes', 'Yes'],
      ]),
      pick('payment', 'The payment', [
        ['none', 'Say nothing about it'],
        ['hold', 'Hold it for these items'],
      ]),
      CONTACT,
    ],
  ),
  letter(
    'confidentiality',
    'general',
    'Confidentiality note',
    'You share private information and want it kept private',
    {
      to: '{{other_party}}',
      subject: 'Keeping our information private',
      body: `Dear {{other_party}},

We are about to share information with you for this purpose: {{purpose}}. This letter sets out what we both agree.

What is private: {{private_info}}.

You agree to:

- use it only for the purpose above
- share it only with people who need it for that work, and who keep it private too
- give it back or delete it when we ask
- keep to this for {{length}} after our work together ends

This does not cover information that was already public, that you already had, or that the law requires you to share.{{#if both_ways is "yes"}}

The same rules apply to the private information that you share with us.{{/if}}

If you agree, please sign below before {{start_on | date:"full"}}. Questions are welcome at {{contact_line}}.

Sincerely,`,
      acceptance: 'I agree to keep this information private as described above.\n\n{{other_party}}',
    },
    [
      OTHER,
      ask('purpose', 'Why you share it', 'planning the new packaging'),
      ask(
        'private_info',
        'What is private',
        'our prices, sales numbers, recipes and customer names',
      ),
      ask('length', 'For how long', '2 years', { options: values('1 year', '2 years', '5 years') }),
      pick('both_ways', 'Does it work both ways?', [
        ['yes', 'Yes'],
        ['no', 'No, only our information'],
      ]),
      askDay('start_on', 'You share it from', { defaultValue: '@today+3b' }),
      CONTACT,
    ],
  ),
  letter(
    'authorization',
    'general',
    'Letter of authorization',
    'Someone acts for the company at a bank, port or office',
    {
      to: '{{addressee | default:"To whom it may concern"}}',
      subject: 'Authorization for {{person}}',
      body: `We authorize the person named below to act for {{company}} in this matter only: {{task}}.

Name: {{person}}
ID or passport: {{id_number}}
Valid from: {{valid_from | date:"full"}}
Valid until: {{valid_until | date:"full"}}

This letter does not allow {{person | first}} to {{limits}}.

Please ask for the ID before you act on this letter. To confirm it, contact {{contact_line}}.

Sincerely,`,
    },
    [
      ask('addressee', 'Addressed to', 'Customs office, Alexandria port', { optional: true }),
      ask('person', 'Who may act for you', 'Hany Lotfy', {
        sources: ['person', 'employee'],
        group: 'Person',
      }),
      ask('id_number', 'ID or passport number', 'A1234567', { group: 'Person' }),
      ask('task', 'What they may do', 'collect shipment MSC-4471 and sign for it'),
      askDay('valid_from', 'Valid from', { defaultValue: '@today' }),
      askDay('valid_until', 'Valid until', {
        help: 'Keep it short. A letter without an end can be used for years.',
      }),
      ask('limits', 'What they may not do', 'receive money or sign contracts', {
        options: values(
          'receive money or sign contracts',
          'sign contracts',
          'pass this authority to anyone else',
        ),
      }),
      CONTACT,
    ],
  ),
  letter(
    'visit-invitation',
    'general',
    'Business visit invitation',
    'A guest from abroad needs a letter for the visa',
    {
      to: '{{addressee}}',
      subject: 'Invitation for {{guest}}',
      body: `To the responsible officer,

{{company}} invites the person named below for a business visit.

Name: {{guest}}
Passport: {{passport}}
Works for: {{guest_company}}
Arrives: {{arrives | date:"full"}}
Leaves: {{leaves | date:"full"}}
Purpose: {{purpose}}

During the visit {{guest | first}} will stay at {{hotel}}. Travel and stay are paid by {{paid_by}}.

{{guest | first}} will leave the country at the end of the visit. If you need more information, please contact {{contact_line}}.

Sincerely,`,
    },
    [
      ask('addressee', 'Addressed to', 'Embassy of Egypt, Milan'),
      ask('guest', 'Guest', 'Paolo Ricci', {
        sources: ['guest', 'contact', 'customer'],
        group: 'Person',
      }),
      ask('passport', 'Passport number', 'YA1234567', { group: 'Person' }),
      ask('guest_company', 'Works for', 'Ricci Tessuti', {
        sources: ['guest_company', 'supplier'],
        group: 'Person',
      }),
      askDay('arrives', 'Arrives'),
      askDay('leaves', 'Leaves'),
      ask('purpose', 'Purpose', 'choosing fabrics for the summer collection'),
      ask('hotel', 'Where they stay', 'Hotel Longchamps, Zamalek'),
      ask('paid_by', 'Who pays', 'our company', {
        options: values('our company', 'the guest', "the guest's company"),
      }),
      CONTACT,
    ],
  ),
];
