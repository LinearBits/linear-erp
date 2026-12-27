import { date, link, type CampaignTemplate } from './campaignTemplateParts';

/** Events, practical news, and questions to customers. */
export const NEWS_CAMPAIGNS: readonly CampaignTemplate[] = [
  {
    id: 'campaign-event',
    title: 'Invitation to an event',
    when: 'An opening, a workshop or a private evening',
    category: 'dates',
    payload: {
      subject: 'You are invited: {{event}} on {{event_date | date:"short"}}',
      message: `Hello {name},

We would like to see you at **{{event}}**.

- **When:** {{event_date | date:"full"}}, {{event_time}}
- **Where:** {{address}}
- **Price:** {{entry}}

{{about}}

Please tell us by {{answer_by | date:"full"}} if you are coming, so that we can prepare.`,
      button_label: 'Yes, I am coming',
      button_url: '{{link}}',
    },
    variables: [
      { key: 'event', label: 'Event', placeholder: 'our spring opening evening' },
      date('event_date', 'Date'),
      { key: 'event_time', label: 'Time', type: 'time', placeholder: '18:00' },
      { key: 'address', label: 'Address', placeholder: '12 Tahrir Street, Cairo' },
      {
        key: 'entry',
        label: 'Entry',
        placeholder: 'free',
        defaultValue: 'free',
      },
      {
        key: 'about',
        label: 'What happens there',
        type: 'longText',
        placeholder: 'You see the new collection first, and there is tea and cake.',
      },
      date('answer_by', 'Answer by', '@today+7d', ['@today+3d', '@today+7d', '@today+14d']),
      link,
    ],
  },
  {
    id: 'campaign-appointment',
    title: 'Appointment reminder',
    when: 'For people who are booked on the same day or for a yearly service',
    category: 'dates',
    payload: {
      subject:
        '{{#if kind is "booked"}}See you on {{visit_date | date:"short"}}, {name}{{/if}}{{#if kind is "due"}}Time for your next {{service}}?{{/if}}',
      message: `Hello {name},

{{#if kind is "booked"}}
This is a reminder of your {{service}} on **{{visit_date | date:"full"}}**. We look forward to seeing you.

Cannot make it? Please tell us by {{answer_by | date:"full"}}, so that somebody else can have your place.
{{/if}}
{{#if kind is "due"}}
Your last {{service}} was some time ago, and it may be time for the next one. The calendar is open until {{visit_date | date:"full"}}.

It takes about {{duration}}. Choose a time that suits you with the button.
{{/if}}`,
      button_label: '{{#if kind is "booked"}}Change my booking{{else}}Choose a time{{/if}}',
      button_url: '{{link}}',
    },
    variables: [
      {
        key: 'kind',
        label: 'What it is',
        type: 'choice',
        optional: false,
        defaultValue: 'booked',
        options: [
          { value: 'booked', label: 'They are booked' },
          { value: 'due', label: 'Time to book again' },
        ],
      },
      {
        key: 'service',
        label: 'Service',
        placeholder: 'yearly check',
        options: [{ value: 'yearly check' }, { value: 'haircut' }, { value: 'car service' }],
      },
      date('visit_date', 'Day of the visit, or last open day'),
      date('answer_by', 'Cancel by', '@today+2b', ['@today+1b', '@today+2b']),
      {
        key: 'duration',
        label: 'How long it takes',
        placeholder: '45 minutes',
        defaultValue: '45 minutes',
        options: [{ value: '30 minutes' }, { value: '45 minutes' }, { value: '60 minutes' }],
      },
      link,
    ],
  },
  {
    id: 'campaign-store-hours',
    title: 'New opening hours',
    when: 'A holiday, Ramadan or a permanent change',
    category: 'news',
    payload: {
      subject: 'Our opening hours {{period}}',
      message: `Hello {name},

Our opening hours change {{period}}:

{{hours | list}}
{{#if closed}}

We are closed on {{closed}}.
{{/if}}

You can order online at any time. We answer messages during opening hours.`,
      button_label: 'Find a store',
      button_url: '{{link}}',
    },
    variables: [
      {
        key: 'period',
        label: 'When',
        placeholder: 'during Ramadan',
        options: [
          { value: 'during Ramadan' },
          { value: 'over the holidays' },
          { value: 'this summer' },
          { value: 'from next month' },
        ],
      },
      {
        key: 'hours',
        label: 'Opening hours',
        type: 'longText',
        placeholder:
          'Saturday to Thursday: 10:00 to 16:00 and 20:00 to 23:00\nFriday: 20:00 to 23:00',
        help: 'One line for each group of days.',
      },
      {
        key: 'closed',
        label: 'Closed on',
        placeholder: 'the first two days of Eid',
        optional: true,
      },
      link,
    ],
  },
  {
    id: 'campaign-price-change',
    title: 'Prices are changing',
    when: 'Tell customers early and give a clear reason',
    category: 'news',
    payload: {
      subject: 'Our prices change on {{start_date}}',
      message: `Hello {name},

From **{{start_date | date:"full"}}**, {{change}}.

Why: {{reason}}

What stays the same:

{{same | list}}

If you have a question about your own order, answer this email.`,
      button_label: 'See the prices',
      button_url: '{{link}}',
    },
    variables: [
      date('start_date', 'New prices from', undefined, ['@today+14d', '@today+30d', '@monthEnd']),
      {
        key: 'change',
        label: 'What changes',
        placeholder: 'delivery costs 60 EGP instead of 45 EGP',
      },
      {
        key: 'reason',
        label: 'Why',
        type: 'longText',
        placeholder: 'fuel and packaging cost us more than last year.',
      },
      {
        key: 'same',
        label: 'What stays the same',
        type: 'longText',
        placeholder: 'Free delivery from 1,000 EGP\nReturns within 14 days',
        help: 'One per line.',
      },
      link,
    ],
  },
  {
    id: 'campaign-moving',
    title: 'We are moving or opening',
    when: 'A new store or a new address',
    category: 'news',
    payload: {
      subject:
        '{{#if kind is "new"}}We open in {{area}} on {{start_date | date:"short"}}{{/if}}{{#if kind is "move"}}We are moving to {{area}}{{/if}}',
      message: `Hello {name},

{{#if kind is "new"}}
We are opening a new store in **{{area}}** on {{start_date | date:"full"}}.
{{/if}}
{{#if kind is "move"}}
From {{start_date | date:"full"}} you find us in **{{area}}**. The old store closes the day before.
{{/if}}

- **Address:** {{address}}
- **Open:** {{hours}}
- **Parking:** {{parking}}

Come and say hello in the first week.`,
      button_label: 'Show the map',
      button_url: '{{link}}',
    },
    variables: [
      {
        key: 'kind',
        label: 'What happens',
        type: 'choice',
        optional: false,
        options: [
          { value: 'new', label: 'A new store' },
          { value: 'move', label: 'A new address' },
        ],
      },
      { key: 'area', label: 'Area', placeholder: 'New Cairo' },
      date('start_date', 'First day'),
      { key: 'address', label: 'Address', placeholder: '90th Street, building 12' },
      { key: 'hours', label: 'Opening hours', placeholder: 'every day from 10:00 to 22:00' },
      { key: 'parking', label: 'Parking', placeholder: 'free, behind the building' },
      link,
    ],
  },
  {
    id: 'campaign-review',
    title: 'Ask for a review',
    when: 'Some days after a purchase',
    category: 'feedback',
    payload: {
      subject: 'How was it, {name}?',
      message: `Hello {name},

You bought from us not long ago. Would you tell others how it was?

A review takes two minutes. Say what was good and what was not. Both help the next person decide, and both help us.

Was something wrong with your order? Please answer this email first, and we will put it right.`,
      button_label: 'Write a review',
      button_url: '{{link}}',
    },
    variables: [{ ...link, placeholder: 'https://example.com/review' }],
  },
  {
    id: 'campaign-feedback',
    title: 'Short survey',
    when: 'You want to decide something with their help',
    category: 'feedback',
    payload: {
      subject: '{{questions}} short questions about {{topic}}',
      message: `Hello {name},

We are planning {{topic}} and would like to know what you think first.

It is {{questions}} questions and takes about {{duration}}. You do not need to give your name.
{{#if reward}}

As a thank you, {{reward}}.
{{/if}}

The survey is open until {{end_date | date:"full"}}. Afterwards we will tell you what we decided.`,
      button_label: 'Answer the questions',
      button_url: '{{link}}',
    },
    variables: [
      { key: 'topic', label: 'What it is about', placeholder: 'longer opening hours' },
      {
        key: 'questions',
        label: 'Number of questions',
        type: 'number',
        placeholder: '5',
        options: [{ value: '3' }, { value: '5' }, { value: '10' }],
      },
      {
        key: 'duration',
        label: 'How long it takes',
        placeholder: '2 minutes',
        options: [{ value: '1 minute' }, { value: '2 minutes' }, { value: '5 minutes' }],
      },
      {
        key: 'reward',
        label: 'A thank you',
        placeholder: 'you get free delivery on your next order',
        optional: true,
      },
      date('end_date', 'Open until', '@today+7d', ['@today+7d', '@today+14d']),
      link,
    ],
  },
  {
    id: 'campaign-what-you-said',
    title: 'You asked, we changed it',
    when: 'After a survey or many similar comments',
    category: 'feedback',
    payload: {
      subject: 'You asked for {{change}}. It is here.',
      message: `Hello {name},

Many of you told us the same thing: {{said}}

We listened. {{done}}

It started on {{start_date | date:"full"}}. Thank you for telling us. Please keep doing it.`,
      button_label: 'See what is new',
      button_url: '{{link}}',
    },
    variables: [
      { key: 'change', label: 'What they asked for', placeholder: 'evening delivery' },
      {
        key: 'said',
        label: 'What they told you',
        type: 'longText',
        placeholder: 'delivery at noon does not help when you work until five.',
      },
      {
        key: 'done',
        label: 'What you changed',
        type: 'longText',
        placeholder: 'You can now choose a delivery between 18:00 and 21:00.',
        help: 'One full sentence.',
      },
      date('start_date', 'Since', '@today', ['@today', '@monthStart']),
      link,
    ],
  },
];
