import { day, KEPT_BY, owner, reviewDay, type ArticleTemplate } from './articleParts';

export const RULE_ARTICLES: readonly ArticleTemplate[] = [
  {
    id: 'article-policy',
    title: 'Policy',
    when: 'A rule everyone has to follow',
    category: 'rules',
    payload: {
      title: '{{subject}} policy',
      category: 'Policies',
      content: `Applies to: {{applies_to}}
In force from: {{start_date}}

## Why we have this policy

[[One or two sentences: the problem it prevents or the promise it keeps.]]

## The rules

1. [[Rule, written as what to do]]
2. [[Rule]]
3. [[Rule]]

## Examples

- **Allowed:** [[example]]
- **Not allowed:** [[example]]

## Exceptions

Only {{approver}} can approve an exception. Ask in writing before you act, and say why you need it.

## If the policy is not followed

Tell {{approver}} as soon as you notice. [[What happens next.]]

## Questions

Ask {{owner}}.

${KEPT_BY}`,
    },
    variables: [
      { key: 'subject', label: 'What it is about', placeholder: 'Staff discount' },
      {
        key: 'applies_to',
        label: 'Who it applies to',
        placeholder: 'All employees',
        options: [
          { value: 'All employees' },
          { value: 'Store staff' },
          { value: 'Managers' },
          { value: 'Contractors and visitors' },
        ],
      },
      day('start_date', 'In force from', '@monthEnd'),
      { key: 'approver', label: 'Who approves exceptions', placeholder: 'the general manager' },
      owner,
      reviewDay,
    ],
  },
  {
    id: 'article-sop',
    title: 'Standard procedure (SOP)',
    when: 'A process with several people and records',
    category: 'rules',
    payload: {
      title: 'SOP: {{process}}',
      category: 'Procedures',
      content: `## Purpose

This procedure makes sure that [[the result it protects]].

## When it runs

{{frequency}}

## Who does what

- **{{doer}}:** does the steps below and signs the record
- **{{checker}}:** checks the record and handles problems

## What you need

- [[Form, tool or system]]
- [[Safety equipment, if any]]

## Procedure

1. [[Step]]
2. [[Step]]
3. [[Step, with the limit or number to check]]
4. Sign the record with your name, the date and the time.

## If a step fails

Stop. Mark the item or area so that nobody uses it, and tell {{checker}} at once.

## Records

Keep the signed record for {{keep_for}} in [[place]].

## Changes to this procedure

- {{today | date}}: first version

${KEPT_BY}`,
    },
    variables: [
      { key: 'process', label: 'Process', placeholder: 'Receiving chilled goods' },
      {
        key: 'frequency',
        label: 'When it runs',
        placeholder: 'Every delivery, before the driver leaves.',
        options: [
          { value: 'Every day, before opening.', label: 'Daily' },
          { value: 'Every week, on the first working day.', label: 'Weekly' },
          { value: 'Every month, before the books close.', label: 'Monthly' },
        ],
      },
      { key: 'doer', label: 'Who does it', placeholder: 'Warehouse assistant' },
      { key: 'checker', label: 'Who checks it', placeholder: 'Shift leader' },
      {
        key: 'keep_for',
        label: 'Keep records for',
        placeholder: '5 years',
        options: [{ value: '1 year' }, { value: '3 years' }, { value: '5 years' }],
      },
      day('today', 'Written on', '@today'),
      owner,
      reviewDay,
    ],
  },
  {
    id: 'article-daily-checklist',
    title: 'Opening and closing checklist',
    when: 'The same small jobs at the start or end of a day',
    category: 'rules',
    payload: {
      title: '{{moment}} checklist: {{place}}',
      category: 'Checklists',
      content: `{{#if moment is "Opening"}}Start {{lead_time}} before the doors open. Tick each line as you finish it.

## Outside and safety

- [ ] Alarm off, lights on
- [ ] Entrance, windows and floor clean and dry
- [ ] Fire exits free

## Till and systems

- [ ] Open the till and count the float
- [ ] Test the card reader and the receipt printer
- [ ] Read the messages from yesterday

## Shop floor

- [ ] Fill the shelves that sell out first
- [ ] Prices and offers are right for today
- [ ] [[A job that is special to this place]]

## Ready

- [ ] Everyone knows today’s target and offers
- [ ] Doors open on time{{else}}Start {{lead_time}} before the doors close. Tick each line as you finish it.

## Customers

- [ ] Say when we close, politely
- [ ] Serve everyone who is already inside

## Till and money

- [ ] Count the till with a second person
- [ ] Write down any difference and why
- [ ] Put the cash in the safe

## Shop floor

- [ ] Put items back and write down what is running low
- [ ] Clean the floor, counter and fitting rooms
- [ ] [[A job that is special to this place]]

## Leaving

- [ ] Fridges on, everything else off
- [ ] Windows and back door locked
- [ ] Alarm on{{/if}}

---

Something is missing or broken? Tell {{owner}} today, not tomorrow.`,
    },
    variables: [
      {
        key: 'moment',
        label: 'Which one',
        type: 'choice',
        optional: false,
        defaultValue: 'Opening',
        options: [{ value: 'Opening' }, { value: 'Closing' }],
      },
      { key: 'place', label: 'Place', placeholder: 'Zamalek store' },
      {
        key: 'lead_time',
        label: 'How early to start',
        placeholder: '30 minutes',
        options: [{ value: '15 minutes' }, { value: '30 minutes' }, { value: '45 minutes' }],
      },
      owner,
    ],
  },
];
