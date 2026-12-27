import { company, day, KEPT_BY, owner, reviewDay, type ArticleTemplate } from './articleParts';

export const TEAM_ARTICLES: readonly ArticleTemplate[] = [
  {
    id: 'article-onboarding',
    title: 'Onboarding checklist',
    when: 'A new colleague starts',
    category: 'team',
    payload: {
      title: 'Onboarding: {{role}}',
      category: 'Onboarding',
      content: `Welcome to {{company}}. This list takes you through your first month. Your contact for everything is {{buddy}}.

## Before the first day

- [ ] Contract signed and papers handed in
- [ ] Account, email and access ready
- [ ] Workplace, keys and uniform ready

## First day

- [ ] Meet the team and see the building
- [ ] Learn where to find help, first aid and the exits
- [ ] Sign in to the systems you will use: [[systems]]
- [ ] Have lunch with {{buddy}}

## First week

- [ ] Watch how a colleague does [[main task]]
- [ ] Do it yourself with help
- [ ] Read these articles: [[titles]]
- [ ] Talk with {{manager}} about how the week went

## First month

- [ ] Do [[main task]] alone
- [ ] Finish the training on [[topic]]
- [ ] Agree on two goals for the next months

## What good looks like after 30 days

- You can [[skill]] without help.
- You know who to ask about [[topic]].

## Useful contacts

- Work questions: {{buddy}}
- Pay and leave: [[name]]
- Computers and passwords: [[name]]`,
    },
    variables: [
      { key: 'role', label: 'Role', placeholder: 'Sales assistant' },
      company,
      { key: 'buddy', label: 'Contact for questions', placeholder: 'Sara Nabil' },
      { key: 'manager', label: 'Manager', placeholder: 'Karim Fouad' },
    ],
  },
  {
    id: 'article-role-guide',
    title: 'Role description',
    when: 'Say what a job is responsible for',
    category: 'team',
    payload: {
      title: 'Role: {{role}}',
      category: 'Roles',
      content: `**Reports to:** {{manager}}
**Works with:** [[teams or people]]

## Why this role exists

{{role}} makes sure that [[the result this person is responsible for]].

## Main responsibilities

- [[Responsibility]]
- [[Responsibility]]
- [[Responsibility]]

## A normal week

- **Every day:** [[tasks]]
- **Every week:** [[tasks]]
- **Every month:** [[tasks]]

## Can decide alone

- [[Decision, with a limit if there is one]]

## Asks first

- [[Decision that needs approval, and from whom]]

## How we measure it

- [[Number or result, and the target]]

## When this person is away

[[Name or role]] takes over [[the urgent parts]].

${KEPT_BY}`,
    },
    variables: [
      { key: 'role', label: 'Role', placeholder: 'Shift leader' },
      { key: 'manager', label: 'Reports to', placeholder: 'Store manager' },
      owner,
      reviewDay,
    ],
  },
  {
    id: 'article-meeting',
    title: 'Meeting notes',
    when: 'Write down what was decided and who does what',
    category: 'news',
    payload: {
      title: '{{meeting}}, {{meeting_date}}',
      category: 'Meetings',
      content: `**Date:** {{meeting_date | date:"full"}}
**Present:** {{people}}
**Not present:** [[names]]

## Decisions

- [[What was decided, in one sentence]]
- [[Decision]]

## To do

- [ ] [[Task]]: [[name]], by [[date]]
- [ ] [[Task]]: [[name]], by [[date]]
- [ ] [[Task]]: [[name]], by [[date]]

## What we talked about

### [[Topic]]

[[The main points, not every word]]

### [[Topic]]

[[The main points]]

## Still open

- [[Question and who will answer it]]

## Next meeting

{{next_date | date:"full"}}. Send topics to {{owner}} before then.`,
    },
    variables: [
      {
        key: 'meeting',
        label: 'Meeting',
        placeholder: 'Weekly store meeting',
        options: [
          { value: 'Weekly team meeting' },
          { value: 'Monthly review' },
          { value: 'Supplier meeting' },
        ],
      },
      day('meeting_date', 'Date', '@today'),
      { key: 'people', label: 'Who was there', placeholder: 'Sara, Karim, Omar' },
      day('next_date', 'Next meeting', '@today+7d'),
      { ...owner, label: 'Who collects topics' },
    ],
  },
  {
    id: 'article-release-note',
    title: 'What is new',
    when: 'Tell people about a change in a system, product or service',
    category: 'news',
    payload: {
      title: 'What is new: {{headline}}',
      category: 'News',
      content: `From {{start_date | date:"full"}}, {{headline_sentence}}

## What changes for you

- [[What people see or do differently]]
- [[Second change]]

## What stays the same

- [[What people worry about, and that it does not change]]

## What you need to do

1. [[Action, with a date]]
2. Nothing else. The rest happens by itself.

## Why we did this

[[One or two sentences about the problem it solves.]]

## Known limits

- [[What does not work yet, and when it will]]

## Questions

Ask {{owner}}.`,
    },
    variables: [
      { key: 'headline', label: 'The news in a few words', placeholder: 'faster stock counts' },
      {
        key: 'headline_sentence',
        label: 'The news in one sentence',
        placeholder: 'you can count stock with your phone camera.',
        help: 'It follows “From Monday,”.',
      },
      day('start_date', 'From', '@next:monday'),
      owner,
    ],
  },
  {
    id: 'article-incident',
    title: 'Incident review',
    when: 'Something went wrong and you want it never to happen again',
    category: 'news',
    payload: {
      title: 'Incident review: {{incident}}',
      category: 'Incidents',
      content: `**When:** {{incident_date | date:"full"}}, from [[start time]] to [[end time]]
**How serious:** {{severity}}
**Written by:** {{owner}}

This review looks for causes in how we work, not for someone to blame.

## What happened

[[Two or three sentences that anybody can understand.]]

## What it cost

- Customers: [[how many, and what they noticed]]
- Money: [[amount, or none]]
- Time: [[hours of work]]

## Timeline

- [[Time]]: [[what happened]]
- [[Time]]: [[who noticed, and how]]
- [[Time]]: [[what was done]]
- [[Time]]: back to normal

## Why it happened

1. Why? [[Direct cause]]
2. Why did that happen? [[Cause behind it]]
3. Why was it not noticed earlier? [[Missing check]]

## What went well

- [[What helped]]

## What we change

- [ ] [[Action that removes the cause]]: [[name]], by [[date]]
- [ ] [[Action that shows it sooner next time]]: [[name]], by [[date]]

We look at these actions again on {{check_date | date:"full"}}.`,
    },
    variables: [
      { key: 'incident', label: 'Incident', placeholder: 'cold room off overnight' },
      day('incident_date', 'Day it happened', '@today-1d'),
      {
        key: 'severity',
        label: 'How serious',
        type: 'choice',
        optional: false,
        options: [
          { value: 'Small: a few people, no loss', label: 'Small' },
          { value: 'Medium: customers noticed it', label: 'Medium' },
          { value: 'Serious: loss of money, data or safety', label: 'Serious' },
        ],
      },
      { ...owner, label: 'Written by' },
      day('check_date', 'Check the actions on', '@today+1m'),
    ],
  },
  {
    id: 'article-decision',
    title: 'Decision record',
    when: 'Remember later why you chose one way',
    category: 'news',
    payload: {
      title: 'Decision: {{decision | capitalize}}',
      category: 'Decisions',
      content: `**Decided on:** {{today}}
**Decided by:** {{deciders}}

## The decision

We will {{decision}}.

## The situation

[[What made us decide now, and what we know for sure.]]

## What we looked at

### [[Option we chose]]

- Good: [[reason]]
- Bad: [[cost or risk we accept]]

### [[Other option]]

- Good: [[reason]]
- Bad: [[why we did not choose it]]

### Do nothing

- [[What would happen]]

## What follows

- [[What changes, for whom and when]]

We look at this decision again on {{review_on}}, or earlier if [[what would change our mind]].`,
    },
    variables: [
      {
        key: 'decision',
        label: 'The decision',
        placeholder: 'open on Friday evenings',
        help: 'It follows “We will”.',
      },
      day('today', 'Decided on', '@today'),
      { key: 'deciders', label: 'Decided by', placeholder: 'Sara Nabil and Karim Fouad' },
      reviewDay,
    ],
  },
];
