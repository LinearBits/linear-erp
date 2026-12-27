import type { TaskTemplate } from './templatePayloads';
import {
  choice,
  CLIENT,
  date,
  long,
  optional,
  taskTemplate,
  text,
  time,
  url,
} from './templateSpec';

const DURATION = text('duration', 'Length', '45 minutes', {
  options: ['15 minutes', '30 minutes', '45 minutes', '60 minutes', '90 minutes'].map((value) => ({
    value,
  })),
  group: 'Schedule',
});

/** Meetings, and the work of a product team. */
export const TEAM_TASK_TEMPLATES: readonly TaskTemplate[] = [
  taskTemplate({
    id: 'cac6bdc1-f0a7-511c-992b-e547bd101968',
    name: 'Team meeting',
    category: 'meeting',
    when: 'A meeting that has to end with a decision',
    title: 'Team meeting: {{topic}}',
    description: `What we need to decide: {{goal}}
When: {{meeting_date | date:"full"}} at {{meeting_time}}, {{duration}}{{#if place}}
Where: {{place}}{{/if}}{{#if attendees}}
Who: {{attendees}}{{/if}}`,
    checklist: [
      'Write the agenda with minutes for each item',
      'Invite the people who must decide, and send the agenda with it',
      'Share anything they should read first',
      'Write down each decision, its owner and its date',
      'Add a task for every action',
      'Send the notes the same day',
    ],
    priority: 'medium',
    hours: 1,
    due: 'meeting_date',
    time: 'meeting_time',
    variables: [
      text('topic', 'Topic', 'Holiday opening hours'),
      text('goal', 'What to decide', 'Which stores open late, and who covers them'),
      text('attendees', 'Who should come', 'Store managers and the rota planner', optional),
      text('place', 'Room or link', 'Meeting room 2', optional),
      date('meeting_date', 'Meeting date', '@today+3b'),
      time('meeting_time', 'Start time'),
      DURATION,
    ],
  }),
  taskTemplate({
    id: '6d7976a8-f332-5074-a15b-37e2c8123804',
    name: 'One-to-one',
    category: 'meeting',
    when: 'A regular talk with someone you manage',
    title: 'One-to-one with {{person}}',
    description: `When: {{meeting_date | date:"full"}} at {{meeting_time}}
{{#if topics}}
To talk about:
{{topics}}{{/if}}`,
    checklist: [
      'Read the notes and actions from last time',
      'Ask {{person}} what they want to cover first',
      'Talk about how work is going and what is in the way',
      'Agree one thing each of you will do',
      'Write the notes and share them with {{person}}',
      'Book the next one',
    ],
    priority: 'medium',
    hours: 0.75,
    due: 'meeting_date',
    time: 'meeting_time',
    variables: [
      text('person', 'Who with', 'Omar'),
      long(
        'topics',
        'Topics you have so far',
        'Workload in January, the new till process',
        optional,
      ),
      date('meeting_date', 'Meeting date', '@today+3b'),
      time('meeting_time', 'Start time'),
    ],
  }),
  taskTemplate({
    id: 'd4ebf6c2-2340-511e-856a-5b818e6e74b7',
    name: 'Client kickoff call',
    category: 'sales',
    when: 'The first working call after a client says yes',
    title: 'Kickoff call with {{client}}',
    description: `Client: {{client}}
Work agreed: {{scope}}
When: {{meeting_date | date:"full"}} at {{meeting_time}}
Their main contact: {{contact}}`,
    checklist: [
      'Read the signed quote or contract, and note anything unclear',
      'Confirm who decides, who does the work and who pays on their side',
      'Agree the first date they will see something',
      'Agree how often you will report, and where',
      'Ask what would make this a success for them',
      'Send a summary with owners and dates within one day',
    ],
    priority: 'high',
    hours: 1.5,
    due: 'meeting_date',
    time: 'meeting_time',
    variables: [
      CLIENT,
      text('contact', 'Their main contact', 'Sara Haddad, operations manager'),
      text('scope', 'What they bought', 'Stock system for three stores'),
      date('meeting_date', 'Call date', '@today+3b'),
      time('meeting_time', 'Start time'),
    ],
  }),
  taskTemplate({
    id: '3d2b60c8-78bc-56fc-9763-754d523a8174',
    name: 'Sprint planning',
    category: 'product',
    when: 'Choosing the work for the next one or two weeks',
    title: 'Plan sprint {{sprint}}',
    description: `Sprint {{sprint}}: {{sprint_start | date:"short"}} to {{sprint_end | date:"short"}}
Goal: {{goal}}{{#if away}}
Away or part time: {{away}}{{/if}}`,
    checklist: [
      'Close or move what is left from the last sprint',
      'Work out how many days the team really has',
      'Write the goal in one sentence',
      'Pick the work that serves the goal, most important first',
      'Split anything larger than two days',
      'Check that each task has an owner and a clear finish line',
    ],
    priority: 'high',
    hours: 2,
    due: 'sprint_start',
    variables: [
      text('sprint', 'Sprint name or number', '24'),
      text('goal', 'Goal', 'Customers can pay with a saved card'),
      text('away', 'Who is away', 'Lina on Thursday and Friday', optional),
      date('sprint_start', 'First day', '@next:monday'),
      date('sprint_end', 'Last day', '@today+14d'),
    ],
  }),
  taskTemplate({
    id: '24e243bd-fea6-5e43-b57e-fe5f12ed9fef',
    name: 'Bug report',
    category: 'product',
    when: 'Something in the system does not work as it should',
    title: 'Fix: {{summary}}',
    description: `Where: {{where}}
How bad: {{impact}}

Steps to see it:
{{steps}}

What should happen: {{expected}}
What happens: {{actual}}`,
    checklist: [
      'See the problem yourself by following the steps',
      'Find out who is affected and since when',
      'Find the cause, not only the place it shows',
      'Fix it, and add a test that fails without the fix',
      'Check the screens nearby still work',
      'Tell the person who reported it',
    ],
    priority: 'high',
    hours: 2,
    dueIn: '@today+1b',
    variables: [
      text('summary', 'What is wrong', 'Discount is lost when the cart is saved'),
      text('where', 'Screen or feature', 'Till, saved carts'),
      choice('impact', 'How bad is it', [
        'Work has stopped',
        'There is a way around it',
        'It only looks wrong',
      ]),
      long(
        'steps',
        'Steps to see it',
        '1. Add an item with a discount\n2. Save the cart\n3. Open it',
      ),
      text('expected', 'What should happen', 'The discount is still there'),
      text('actual', 'What happens', 'The full price shows'),
    ],
  }),
  taskTemplate({
    id: '4e3b48a5-4613-5888-8f69-01fe7434905f',
    name: 'Feature request',
    category: 'product',
    when: 'An idea worth describing before anyone builds it',
    title: 'Feature: {{feature}}',
    description: `Who needs it: {{who}}
What they cannot do today: {{problem}}
How we will know it helped: {{outcome}}{{#if limits}}

Not part of this: {{limits}}{{/if}}`,
    checklist: [
      'Talk to two people who asked for it',
      'Write what the person can do when this is finished',
      'Sketch the screens, with the empty and the error state',
      'Agree what is left out of the first version',
      'Build it with tests',
      'Show it to the people who asked, and fix what confuses them',
      'Write the help text and tell the team it is live',
    ],
    priority: 'medium',
    hours: 8,
    dueIn: '@today+10b',
    variables: [
      text('feature', 'Feature', 'Print shelf labels from a delivery'),
      text('who', 'Who needs it', 'Warehouse staff in every branch'),
      text('problem', 'What they cannot do today', 'They copy each price by hand after a delivery'),
      text('outcome', 'How you will know it helped', 'Labels are up within an hour of a delivery'),
      text('limits', 'What is left out', 'Labels with pictures', optional),
    ],
  }),
  taskTemplate({
    id: '67da8973-97f1-5d33-9cbc-b17c2c76ec73',
    name: 'Design a screen',
    category: 'product',
    when: 'A new or changed screen, before it is built',
    title: 'Design: {{screen}}',
    description: `Screen: {{screen}}
Who uses it: {{user}}
What they come to do: {{job}}{{#if reference}}
See also: {{reference}}{{/if}}`,
    checklist: [
      'Watch one person do this job today',
      'List what must be on the screen, most used first',
      'Draw two different layouts and compare them',
      'Design the empty, loading and error states',
      'Check it on a phone, with the keyboard only, and in dark mode',
      'Show it to a user before the build starts',
      'Hand over with sizes, words and behavior written down',
    ],
    priority: 'medium',
    hours: 5,
    dueIn: '@today+5b',
    variables: [
      text('screen', 'Screen', 'Returns at the till'),
      text('user', 'Who uses it', 'Cashiers with a queue waiting'),
      text('job', 'What they come to do', 'Refund one item from an old receipt'),
      url('reference', 'Link to a file or example', 'https://example.com/file', optional),
    ],
  }),
  taskTemplate({
    id: '4fc576df-194b-5346-9ac9-0647787afeb8',
    name: 'Code review',
    category: 'product',
    when: 'Someone is waiting for a second pair of eyes',
    title: 'Review: {{change}}',
    description: `Change: {{change}}
Link: {{link}}
Written by: {{author}}{{#if focus}}
Look closely at: {{focus}}{{/if}}`,
    checklist: [
      'Read what the change is meant to do',
      'Run it, and try what a person would try',
      'Check errors, empty data and permissions',
      'Check that a test fails without the change',
      'Look for secrets, unsafe input and slow queries',
      'Say which comments must be fixed and which are ideas',
      'Approve it or ask for changes',
    ],
    priority: 'high',
    hours: 1,
    dueIn: '@today+1b',
    variables: [
      text('change', 'Change', 'Faster stock search'),
      url('link', 'Link to the change', 'https://example.com/pull/214'),
      text('author', 'Written by', 'Karim'),
      text('focus', 'What worries you most', 'The new index on a large table', optional),
    ],
  }),
  taskTemplate({
    id: 'e8a125dd-b900-51f4-a41a-73d877986755',
    name: 'Release to production',
    category: 'product',
    when: 'Putting a new version in front of customers',
    title: 'Release {{version}}',
    description: `Version: {{version}}
What changes for people: {{changes}}
When: {{release_date | date:"full"}} at {{release_time}}
Who can undo it: {{rollback_owner}}`,
    checklist: [
      'Check that every test passes on the exact version',
      'Take a backup, and check that it opens',
      'Write the steps to go back, and who takes them',
      'Tell support and the store managers what changes',
      'Release at a quiet time',
      'Try sign-in, a sale and a report on the live system',
      'Watch errors for an hour',
      'Write what went wrong, if anything did',
    ],
    priority: 'high',
    hours: 2,
    due: 'release_date',
    time: 'release_time',
    variables: [
      text('version', 'Version', '4.2.0'),
      text('changes', 'What changes for people', 'Receipts can be sent by email'),
      text('rollback_owner', 'Who can undo it', 'Mona, on call'),
      date('release_date', 'Release date', '@today+3b'),
      time('release_time', 'Start time'),
    ],
  }),
  taskTemplate({
    id: '61568b2a-34bb-5cd8-8955-54e01cbd8b1d',
    name: 'Write a guide',
    category: 'general',
    when: 'People keep asking how something is done',
    title: 'Guide: {{subject}}',
    description: `Guide about: {{subject}}
Written for: {{reader}}
After reading they can: {{result}}`,
    checklist: [
      'Do the job yourself and write each step as you go',
      'Put the most common case first',
      'Add a picture where words are slow',
      'Say what to do when it goes wrong',
      'Ask someone new to follow it without help',
      'Fix the places where they stopped',
      'Publish it in the knowledge base with an owner and a review date',
    ],
    priority: 'low',
    hours: 3,
    dueIn: '@today+5b',
    variables: [
      text('subject', 'Subject', 'Closing the till at night'),
      text('reader', 'Who will read it', 'New cashiers in their first week'),
      text('result', 'What they can do after', 'Close a till alone and explain a difference'),
    ],
  }),
  taskTemplate({
    id: '6e23e518-d317-58a0-a2db-6c4990e71728',
    name: 'Research a question',
    category: 'general',
    when: 'You need facts before a decision',
    title: 'Research: {{topic}}',
    description: `Question: {{question}}
The decision it is for: {{decision}}
{{#if options}}
Options so far: {{options}}{{/if}}`,
    checklist: [
      'Write down what would change your mind',
      'Collect what the team already knows',
      'Find at least three sources, and note the date of each',
      'Compare the options on cost, effort and risk',
      'Write one page: the answer, why, and what is still not known',
      'Share it with whoever decides',
    ],
    priority: 'medium',
    hours: 4,
    dueIn: '@today+5b',
    variables: [
      text('topic', 'Topic', 'Courier for same-day delivery'),
      text('question', 'Question to answer', 'Which courier can deliver in the city before 18:00?'),
      text('decision', 'Decision it is for', 'Who we sign with in February'),
      text('options', 'Options so far', 'Two local couriers, or our own driver', optional),
    ],
  }),
  taskTemplate({
    id: '8e4a3b98-bfa0-5037-8f4a-a5686cae2634',
    name: 'Learn a skill',
    category: 'general',
    when: 'Time set aside to learn something the team needs',
    title: 'Learn: {{topic}}',
    description: `What to learn: {{topic}}
Why now: {{reason}}{{#if source}}
Start with: {{source}}{{/if}}`,
    checklist: [
      'Write what you want to be able to do at the end',
      'Pick one main source and stay with it',
      'Practice on a real piece of our work',
      'Write what you would tell someone starting today',
      'Show the team in ten minutes',
    ],
    priority: 'low',
    hours: 6,
    dueIn: '@today+14d',
    variables: [
      text('topic', 'Topic', 'Pivot tables in the sales export'),
      text('reason', 'Why now', 'The monthly report still takes a day by hand'),
      text('source', 'Course, book or person', 'Hana from finance', optional),
    ],
  }),
];
