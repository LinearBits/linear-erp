import {
  CODE_LINE,
  code,
  company,
  date,
  endDate,
  link,
  offer,
  place,
  type CampaignTemplate,
} from './campaignTemplateParts';

/** Welcome, offers, and messages for people who already buy. */
export const SELLING_CAMPAIGNS: readonly CampaignTemplate[] = [
  {
    id: 'campaign-welcome',
    title: 'Welcome',
    when: 'Someone bought for the first time or joined your list',
    category: 'welcome',
    payload: {
      subject: 'Welcome to {{company}}, {name}',
      message: `Hello {name},

Welcome to {{company}}. We are happy you are here.

Three good things to know:

- {{first_fact}}
- {{second_fact}}
- Questions? Answer this email. A person reads it.
{{#if offer}}

# A small thank you

{{offer}} on your next order, until {{end_date | date:"full"}}.
{{/if}}${CODE_LINE}`,
      button_label: 'Look around',
      button_url: '{{link}}',
    },
    variables: [
      company,
      {
        key: 'first_fact',
        label: 'First thing to know',
        placeholder: 'Delivery is free from 1,000 EGP',
      },
      {
        key: 'second_fact',
        label: 'Second thing to know',
        placeholder: 'You can return anything within 14 days',
      },
      { ...offer, optional: true },
      endDate,
      code,
      link,
    ],
  },
  {
    id: 'campaign-join-list',
    title: 'Set up your account',
    when: 'They bought in the store and have no online account yet',
    category: 'welcome',
    payload: {
      subject: 'See your orders and points in one place',
      message: `Hello {name},

Thank you for shopping with us. You can now see your orders, invoices and points online.

It takes one minute:

1. Open the page with the button below.
2. Sign in with this email address.

You do not need to do this to keep shopping. It only makes the next visit faster.`,
      button_label: 'Open my account',
      button_url: '{{link}}',
    },
    variables: [link],
  },
  {
    id: 'campaign-new-arrivals',
    title: 'New arrivals',
    when: 'New products are on the shelf',
    category: 'offers',
    payload: {
      subject: 'New: {{headline}}',
      message: `Hello {name},

{{headline}} arrived this week. You see it before most people do.

What is new:

{{items | list}}

You find everything {{place}}. The first weeks are the best time for choice in sizes and colors.`,
      button_label: 'See what is new',
      button_url: '{{link}}',
    },
    variables: [
      { key: 'headline', label: 'What arrived', placeholder: 'The autumn lamp collection' },
      {
        key: 'items',
        label: 'Three products to name',
        type: 'longText',
        placeholder: 'Oak floor lamp\nGlass table lamp in three colors\nReading lamp with a dimmer',
        help: 'One per line. Say what is good about each.',
      },
      place,
      link,
    ],
  },
  {
    id: 'campaign-seasonal-sale',
    title: 'Seasonal sale',
    when: 'A sale starts, or its last days are here',
    category: 'offers',
    payload: {
      subject:
        '{{#if stage is "starts"}}{{sale}} starts today: {{offer}}{{/if}}{{#if stage is "ends"}}Last days: {{offer}}{{/if}}',
      message: `Hello {name},

{{#if stage is "starts"}}
{{sale}} is on. Until {{end_date | date:"full"}} you get **{{offer}}** {{place}}.
{{/if}}
{{#if stage is "ends"}}
{{sale}} ends on {{end_date | date:"full"}}. There is still time for **{{offer}}** {{place}}.
{{/if}}${CODE_LINE}
{{#if terms}}

{{terms}}
{{/if}}`,
      button_label: 'Shop the sale',
      button_url: '{{link}}',
    },
    variables: [
      {
        key: 'stage',
        label: 'When you send it',
        type: 'choice',
        optional: false,
        defaultValue: 'starts',
        options: [
          { value: 'starts', label: 'The sale starts' },
          { value: 'ends', label: 'The last days' },
        ],
      },
      {
        key: 'sale',
        label: 'Name of the sale',
        placeholder: 'Our winter sale',
        options: [
          { value: 'Our winter sale' },
          { value: 'Our summer sale' },
          { value: 'Our Ramadan sale' },
          { value: 'Our year-end sale' },
        ],
      },
      offer,
      endDate,
      place,
      code,
      {
        key: 'terms',
        label: 'Conditions',
        placeholder: 'Not valid together with other offers.',
        optional: true,
      },
      link,
    ],
  },
  {
    id: 'campaign-back-in-stock',
    title: 'Back in stock',
    when: 'A product people asked for is here again',
    category: 'offers',
    payload: {
      subject: '{{product | capitalize}} is back',
      message: `Hello {name},

Many of you asked for {{product}}. It is back in stock {{place}}.

{{why_good}}
{{#if quantity}}

We have {{quantity}} of them. The next delivery has no date yet.
{{/if}}`,
      button_label: 'Get yours',
      button_url: '{{link}}',
    },
    variables: [
      { key: 'product', label: 'Product', placeholder: 'the oak side table' },
      place,
      {
        key: 'why_good',
        label: 'Why people like it',
        type: 'longText',
        placeholder: 'It is light enough to carry with one hand and fits next to any sofa.',
      },
      {
        key: 'quantity',
        label: 'How many you have',
        type: 'number',
        placeholder: '40',
        optional: true,
        help: 'Only when it is true.',
      },
      link,
    ],
  },
  {
    id: 'campaign-bundle',
    title: 'Better together',
    when: 'You sell two things that belong together at one price',
    category: 'offers',
    payload: {
      subject: '{{first_item | capitalize}} and {{second_item}} for {{price}}',
      message: `Hello {name},

People who buy {{first_item}} often come back for {{second_item}}. So we put them together:

**Both for {{price}}** instead of {{normal_price}}, until {{end_date | date:"full"}}.${CODE_LINE}

You find the set {{place}}.`,
      button_label: 'See the set',
      button_url: '{{link}}',
    },
    variables: [
      { key: 'first_item', label: 'First product', placeholder: 'the desk lamp' },
      { key: 'second_item', label: 'Second product', placeholder: 'two spare bulbs' },
      { key: 'price', label: 'Price of the set', type: 'money' },
      { key: 'normal_price', label: 'Price bought apart', type: 'money' },
      endDate,
      code,
      place,
      link,
    ],
  },
  {
    id: 'campaign-birthday',
    title: 'Birthday',
    when: 'For a segment of customers whose birthday is this month',
    category: 'loyalty',
    payload: {
      subject: 'Happy birthday, {name}',
      message: `Hello {name},

This is your month, so we have something for you: **{{offer}}**.

Use it when you like until {{end_date | date:"full"}}, {{place}}.${CODE_LINE}

Happy birthday from all of us at {{company}}.`,
      button_label: 'Choose your present',
      button_url: '{{link}}',
    },
    variables: [
      offer,
      date('end_date', 'Last day', '@monthEnd', ['@monthEnd', '@today+30d']),
      place,
      code,
      company,
      link,
    ],
  },
  {
    id: 'campaign-win-back',
    title: 'We have not seen you for a while',
    when: 'For customers who stopped buying',
    category: 'loyalty',
    payload: {
      subject:
        '{{#if angle is "offer"}}{{offer}}, because we miss you{{/if}}{{#if angle is "news"}}What changed since your last visit{{/if}}{{#if angle is "ask"}}Did we do something wrong?{{/if}}',
      message: `Hello {name},

It has been a while since your last order.

{{#if angle is "offer"}}
If you would like to come back, you get **{{offer}}** until {{end_date | date:"full"}}.${CODE_LINE}
{{/if}}
{{#if angle is "news"}}
A few things are better now:

{{changes | list}}

Have a look and see for yourself.
{{/if}}
{{#if angle is "ask"}}
If something was not right, we would like to know. Answer this email with one line. The manager reads every answer.
{{/if}}`,
      button_label: 'Come back',
      button_url: '{{link}}',
    },
    variables: [
      {
        key: 'angle',
        label: 'How you invite them back',
        type: 'choice',
        optional: false,
        defaultValue: 'offer',
        options: [
          { value: 'offer', label: 'With an offer' },
          { value: 'news', label: 'With news' },
          { value: 'ask', label: 'With a question' },
        ],
      },
      offer,
      endDate,
      code,
      {
        key: 'changes',
        label: 'What is better now',
        type: 'longText',
        placeholder: 'Delivery on the same day in Cairo\nA new color range',
        help: 'One per line.',
      },
      link,
    ],
  },
  {
    id: 'campaign-points',
    title: 'Use your points',
    when: 'Customers have loyalty points, or points expire soon',
    category: 'loyalty',
    payload: {
      subject:
        '{{#if reason is "expire"}}Your points expire on {{end_date}}{{/if}}{{#if reason is "double"}}Double points until {{end_date}}{{/if}}{{#if reason is "remind"}}You have points to use, {name}{{/if}}',
      message: `Hello {name},

{{#if reason is "expire"}}
Some of your points expire on **{{end_date | date:"full"}}**. Use them before then so that nothing is lost.
{{/if}}
{{#if reason is "double"}}
Until **{{end_date | date:"full"}}** you collect double points on everything you buy.
{{/if}}
{{#if reason is "remind"}}
You have points on your account, and you can pay with them on your next visit.
{{/if}}

How it works: {{rule}}

Ask at the counter for your balance, or look it up with the button.`,
      button_label: 'See my points',
      button_url: '{{link}}',
    },
    variables: [
      {
        key: 'reason',
        label: 'Why you write',
        type: 'choice',
        optional: false,
        options: [
          { value: 'remind', label: 'Remind them' },
          { value: 'expire', label: 'Points expire' },
          { value: 'double', label: 'Double points' },
        ],
      },
      date('end_date', 'Date', '@monthEnd', ['@today+7d', '@today+14d', '@monthEnd']),
      {
        key: 'rule',
        label: 'What points are worth',
        placeholder: '100 points take 10 EGP off your bill.',
        remember: true,
      },
      link,
    ],
  },
  {
    id: 'campaign-thank-you',
    title: 'Thank you',
    when: 'For your best customers, with nothing to sell',
    category: 'loyalty',
    payload: {
      subject: 'Thank you, {name}',
      message: `Hello {name},

You are one of the people who keep {{company}} going, and we do not say thank you often enough. So here it is: thank you.

{{highlight}}
{{#if gift}}

On your next visit, {{gift}}. Just say your name at the counter.
{{/if}}

See you soon,
{{sender}}`,
      button_label: '',
      button_url: '',
    },
    variables: [
      company,
      {
        key: 'highlight',
        label: 'What you did together this year',
        type: 'longText',
        placeholder: 'This year we opened a second store, and your orders helped us do it.',
      },
      {
        key: 'gift',
        label: 'A small gift',
        placeholder: 'your first coffee is on us',
        optional: true,
      },
      { key: 'sender', label: 'Who signs it', placeholder: 'Mona and the team' },
    ],
  },
  {
    id: 'campaign-refer-friend',
    title: 'Bring a friend',
    when: 'Happy customers can send you new ones',
    category: 'loyalty',
    payload: {
      subject: 'Something for you and a friend',
      message: `Hello {name},

Do you know someone who would like {{company}}? Bring them along, and you both get something:

- Your friend: {{friend_gets}}
- You: {{you_get}}

They only need to {{how}}. The offer runs until {{end_date | date:"full"}}.`,
      button_label: 'Share it',
      button_url: '{{link}}',
    },
    variables: [
      company,
      {
        key: 'friend_gets',
        label: 'What the friend gets',
        placeholder: '10% off the first order',
      },
      { key: 'you_get', label: 'What they get', placeholder: '10% off the next order' },
      { key: 'how', label: 'What the friend does', placeholder: 'say your name at the counter' },
      date('end_date', 'Last day', '@today+30d', ['@today+30d', '@today+60d']),
      link,
    ],
  },
];
