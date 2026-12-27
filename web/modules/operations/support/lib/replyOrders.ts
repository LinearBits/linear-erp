import { date, order, reply, ticket, type ReplyTemplate } from './replyParts';

export const ORDER_REPLIES: readonly ReplyTemplate[] = [
  reply(
    'on-its-way',
    'orders',
    'Your order is on its way',
    'They ask where the order is',
    `Good news: order {{order}} left us on {{sent_on | date:"full"}} with {{carrier}}. It should reach you by {{arrives_by | date:"full"}}.
{{#if tracking}}

You can follow it here: {{tracking}}
{{/if}}

If it is not with you by then, answer this message and I will ask the carrier myself.`,
    [
      order,
      date('sent_on', 'Sent on', undefined, ['@today', '@today-1d', '@today-2d']),
      { key: 'carrier', label: 'Carrier', placeholder: 'Aramex', remember: true },
      date('arrives_by', 'Arrives by', undefined, ['@today+1b', '@today+2b', '@today+3b']),
      {
        key: 'tracking',
        label: 'Tracking link',
        type: 'url',
        placeholder: 'https://track.example.com/1284',
        optional: true,
      },
    ],
  ),
  reply(
    'order-late',
    'orders',
    'Your order is late',
    'You have a new date and want to be honest about it',
    `I am sorry, order {{order}} is late. {{reason}}

The new delivery day is {{new_date | date:"full"}}. {{#if choice is "wait"}}You do not need to do anything.{{/if}}{{#if choice is "cancel"}}If that is too late for you, tell me and I will cancel the order and refund you in full.{{/if}}{{#if choice is "swap"}}If that is too late for you, I can send something similar that is in stock today. Just tell me which you prefer.{{/if}}

I will write to you again if anything changes before then.`,
    [
      order,
      {
        key: 'reason',
        label: 'Why it is late',
        type: 'longText',
        placeholder: 'The supplier delivered one item two days late.',
        help: 'One or two full sentences.',
      },
      date('new_date', 'New delivery day', undefined, ['@today+1b', '@today+3b', '@today+1w']),
      {
        key: 'choice',
        label: 'What you offer',
        type: 'choice',
        optional: false,
        defaultValue: 'cancel',
        options: [
          { value: 'wait', label: 'Only the new date' },
          { value: 'cancel', label: 'Cancel and refund' },
          { value: 'swap', label: 'Another item' },
        ],
      },
    ],
  ),
  reply(
    'item-missing',
    'orders',
    'Something was missing',
    'The parcel arrived without an item',
    `Thank you for telling us, and I am sorry that {{item}} was not in the parcel for order {{order}}.

I have checked the packing list. We will send {{item}} on {{send_on | date:"full"}} at no cost to you. You do not need to return anything.`,
    [
      { key: 'item', label: 'Missing item', placeholder: 'the blue cushion cover' },
      order,
      date('send_on', 'You send it on', '@today+1b', ['@today', '@today+1b', '@today+2b']),
    ],
  ),
  reply(
    'item-damaged',
    'orders',
    'It arrived damaged',
    'They sent a photo of a broken or wrong item',
    `I am sorry that {{item}} from order {{order}} arrived damaged. That is not how it should reach you.

{{#if remedy is "replace"}}We will send you a new one by {{ready_by | date:"full"}}, at no cost to you.{{/if}}{{#if remedy is "refund"}}We will refund the full price by {{ready_by | date:"full"}}, to the way you paid.{{/if}}{{#if remedy is "repair"}}Bring it to us and we will repair it for free. It will be ready by {{ready_by | date:"full"}}.{{/if}}
{{#if collect is "yes"}}

Please keep the item and its box. Our driver will take them back when he comes.
{{else}}

You can keep or recycle the damaged item. We do not need it back.
{{/if}}`,
    [
      { key: 'item', label: 'Damaged item', placeholder: 'the glass lamp' },
      order,
      {
        key: 'remedy',
        label: 'What you do about it',
        type: 'choice',
        optional: false,
        options: [
          { value: 'replace', label: 'Send a new one' },
          { value: 'refund', label: 'Refund' },
          { value: 'repair', label: 'Repair' },
        ],
      },
      date('ready_by', 'Done by', undefined, ['@today+2b', '@today+3b', '@today+1w']),
      {
        key: 'collect',
        label: 'Do you need the item back?',
        type: 'choice',
        optional: false,
        defaultValue: 'no',
        options: [
          { value: 'yes', label: 'Yes' },
          { value: 'no', label: 'No' },
        ],
      },
    ],
  ),
  reply(
    'out-of-stock',
    'orders',
    'It is out of stock',
    'They want something you do not have now',
    `Thank you for asking about {{item}}. It is out of stock at the moment.
{{#if back_on}}

We expect it again on {{back_on | date:"full"}}, and I can put one aside for you. Just answer yes.
{{else}}

We do not have a date for new stock yet. I will write to you the day it arrives.
{{/if}}
{{#if alternative}}

If you need one sooner, {{alternative}} is very close to it and we have it now.
{{/if}}`,
    [
      { key: 'item', label: 'Item', placeholder: 'the oak side table' },
      { ...date('back_on', 'Back in stock on'), optional: true },
      {
        key: 'alternative',
        label: 'Something similar',
        placeholder: 'the walnut side table',
        optional: true,
      },
    ],
  ),
  reply(
    'return-steps',
    'orders',
    'How to return it',
    'They want to send something back',
    `Of course you can return {{item}} from order {{order}}. Please do it by {{return_by | date:"full"}}:

1. Put the item in its box with everything that came with it.
2. Add a note with your ticket number, {{ticket}}.
3. {{#if how is "store"}}Bring it to {{place}}.{{/if}}{{#if how is "ship"}}Send it to {{place}}.{{/if}}{{#if how is "collect"}}Keep it ready. Our driver collects it from {{place}}.{{/if}}

We check it when it arrives and refund you within {{refund_days}} working days.`,
    [
      { key: 'item', label: 'Item', placeholder: 'the desk lamp' },
      order,
      date('return_by', 'Return it by', '@today+14d', ['@today+7d', '@today+14d', '@today+30d']),
      ticket,
      {
        key: 'how',
        label: 'How it comes back',
        type: 'choice',
        optional: false,
        defaultValue: 'store',
        options: [
          { value: 'store', label: 'They bring it' },
          { value: 'ship', label: 'They ship it' },
          { value: 'collect', label: 'You collect it' },
        ],
      },
      { key: 'place', label: 'Address', placeholder: '12 Tahrir Street, Cairo' },
      {
        key: 'refund_days',
        label: 'Working days to refund',
        type: 'number',
        defaultValue: '5',
        options: [{ value: '3' }, { value: '5' }, { value: '10' }],
        remember: true,
      },
    ],
  ),
];
