import type { ProjectTemplate } from './templatePayloads';
import { CLIENT, number, optional, projectTemplate, step, text } from './templateSpec';

/** Stock, finance, people and client work. */
export const BUSINESS_PROJECT_TEMPLATES: readonly ProjectTemplate[] = [
  projectTemplate({
    id: 'project-stocktake',
    name: 'Full stocktake',
    category: 'control',
    when: 'Counting every item once, usually at year end',
    title: 'Stocktake {{period}} at {{warehouse}}',
    description:
      'Counting all stock at {{warehouse}} on {{finish_date | date:"full"}}. Led by {{lead}}. A difference above {{limit}} is counted twice.',
    priority: 'high',
    finish: { label: 'Count day', day: 14 },
    variables: [
      text('period', 'Year or period', '2026', { defaultValue: '@year' }),
      text('warehouse', 'Warehouse or store', 'Main warehouse'),
      text('lead', 'Who leads it', 'Hoda Kamal'),
      text('limit', 'Count again above', '2% or 100 in value'),
    ],
    tasks: [
      step(
        0,
        'Set the date and the rules',
        [
          'Pick a day with little trade',
          'Agree what stops: sales, receiving and transfers',
          'Decide who may approve a difference',
        ],
        { priority: 'high', hours: 2 },
      ),
      step(2, 'Draw the count map', [
        'Give every aisle and room a number',
        'Put two people on each area',
        'Do not let people count what they manage',
      ]),
      step(5, 'Clean up the item list', [
        'Merge double items',
        'Add missing barcodes',
        'Fix units: piece, box and pallet',
      ]),
      step(7, 'Tidy the shelves', [
        'One item in one place where you can',
        'Set aside damaged and expired goods',
        'Mark goods that belong to others',
      ]),
      step(10, 'Train the counters and test', [
        'Count one small area',
        'Try the scanners',
        'Agree how to write boxes and loose pieces',
      ]),
      step(
        13,
        'Finish open paperwork',
        ['Post receipts and returns', 'Close transfers', 'Ship or hold open orders'],
        { priority: 'high' },
      ),
      step(
        14,
        'Count day',
        [
          'Stop stock from moving',
          'First count without the system number',
          'Second count of every difference',
          'Tick each area off the map',
        ],
        { priority: 'urgent', hours: 10 },
      ),
      step(15, 'Explain the differences', [
        'Largest value first',
        'Check late receipts and wrong units',
        'Write a reason for each one above the limit',
      ]),
      step(17, 'Approve and post the adjustments', [], { priority: 'high', hours: 2 }),
      step(20, 'Report and improve', [
        'Total difference in value and percent',
        'Three causes and who fixes them',
        'Plan smaller counts during the year',
      ]),
    ],
  }),
  projectTemplate({
    id: 'project-audit-preparation',
    name: 'Prepare for an audit',
    category: 'control',
    when: 'The auditor has given you a date',
    title: '{{audit}} audit {{period}}',
    description:
      '{{audit}} audit for {{period}}, starting on {{finish_date | date:"full"}}. Auditor: {{auditor}}.',
    priority: 'high',
    finish: { label: 'Audit starts', day: 30 },
    variables: [
      text('audit', 'Kind of audit', 'Financial', {
        options: ['Financial', 'Tax', 'Food safety', 'ISO 9001', 'Customer'].map((value) => ({
          value,
        })),
      }),
      text('period', 'Year or period', '2026'),
      text('auditor', 'Auditor', 'Amin and Partners'),
    ],
    tasks: [
      step(
        0,
        'Get the request list',
        ['Ask what they need and in what form', 'Agree dates, room and one contact person'],
        { priority: 'high', hours: 1 },
      ),
      step(2, 'Give every request an owner and a date'),
      step(5, 'Read the last audit report', [
        'List what was found',
        'Collect proof that each point is fixed',
      ]),
      step(8, 'Match the accounts', [
        'Bank and cash',
        'Customers and suppliers',
        'Stock and fixed assets',
        'Tax and payroll',
      ]),
      step(14, 'Collect the papers', [
        'Contracts and board decisions',
        'A sample of invoices with approval and delivery',
        'Payroll and leave records',
        'Licenses and insurance',
      ]),
      step(18, 'Check who can do what in the system', [
        'Nobody can both create and approve',
        'People who left have no access',
        'Closed months are locked',
      ]),
      step(
        22,
        'Do your own test audit',
        [
          'Pick ten sales and ten purchases',
          'Follow each from order to payment',
          'Write down each gap',
        ],
        { priority: 'high', hours: 6 },
      ),
      step(26, 'Close the gaps', [], { priority: 'high' }),
      step(28, 'Brief the team', [
        'Who answers which subject',
        'Give facts, and say so when you do not know',
      ]),
      step(30, 'Audit starts', [], { priority: 'urgent', hours: 8 }),
      step(45, 'Answer the findings', [
        'Give each one an owner and a date',
        'Reply to the auditor in writing',
        'Check again in three months',
      ]),
    ],
  }),
  projectTemplate({
    id: 'project-price-change',
    name: 'Change prices',
    category: 'control',
    when: 'Costs went up and many prices must move on one day',
    title: 'Price change {{period}}',
    description:
      'New prices for {{range}} from {{finish_date | date:"full"}}. Reason: {{reason}}.{{#if keep}} Prices that stay: {{keep}}.{{/if}}',
    priority: 'high',
    finish: { label: 'New prices start', day: 21 },
    variables: [
      text('period', 'Name it', 'January 2027'),
      text('range', 'What changes', 'all dairy and bakery items'),
      text('reason', 'Reason', 'supplier prices rose in November'),
      text('keep', 'Prices that stay', 'milk 1 L and white bread', optional),
    ],
    tasks: [
      step(0, 'Update the costs', [
        'Enter the new supplier prices',
        'Add freight and duty',
        'List items that now lose money',
      ]),
      step(3, 'Check other shops', [
        'Pick the twenty items customers compare',
        'Note the price and the date',
      ]),
      step(5, 'Work out the new prices', [
        'Target margin for each group',
        'Round to the endings you use',
        'Show the effect on last month of sales',
      ]),
      step(9, 'Get the new prices approved', [], { priority: 'high', hours: 1 }),
      step(11, 'Tell business customers', [
        'Check contracts with fixed prices',
        'Write to each with the date',
      ]),
      step(15, 'Prepare the price list', [
        'Import it with the start date',
        'Compare ten items by hand',
        'Check running promotions',
      ]),
      step(18, 'Print price tags', ['Sort them by aisle', 'Plan who changes which aisle']),
      step(
        21,
        'New prices start',
        [
          'Change the tags before opening',
          'Scan ten items at each till',
          'Check the website',
          'Give cashiers a short answer for questions',
        ],
        { priority: 'urgent', hours: 6 },
      ),
      step(35, 'See what happened', [
        'Units and margin before and after',
        'Items that dropped sharply',
        'Correct what went wrong',
      ]),
    ],
  }),
  projectTemplate({
    id: 'project-hiring-round',
    name: 'Hire for a role',
    category: 'people',
    when: 'From an approved vacancy to the first day',
    title: 'Hire: {{role}}',
    description:
      'Job: {{role}} at {{place}}. People to hire: {{openings}}. First day: {{finish_date | date:"full"}}. {{decider}} decides.',
    priority: 'high',
    finish: { label: 'First day', day: 56 },
    variables: [
      text('role', 'Job', 'Warehouse supervisor'),
      number('openings', 'How many people', '1'),
      text('place', 'Where they will work', 'Main warehouse'),
      text('decider', 'Who decides', 'Hassan, operations'),
    ],
    tasks: [
      step(
        0,
        'Agree the job and the salary range',
        [
          'Five things this person will do',
          'What they must know, and what they can learn',
          'Salary range, hours and approval',
        ],
        { priority: 'high', hours: 2 },
      ),
      step(3, 'Write and publish the job post', [
        'Say the pay range and the hours',
        'Post it on two job sites',
        'Ask the team who they know',
      ]),
      step(5, 'Agree the questions and the scoring', [
        'The same questions for everyone',
        'A short work test',
        'Who is in each interview',
      ]),
      step(17, 'Choose who to call', [
        'Score each application against the list',
        'Reply to everyone you will not call',
      ]),
      step(20, 'Phone calls', ['Pay, notice period and hours', 'Why they want this job']),
      step(24, 'Interviews and work test', [], { priority: 'high', hours: 12 }),
      step(28, 'Check references', [
        'Speak to two past managers',
        'Ask about the points you doubt',
      ]),
      step(
        30,
        'Decide and make the offer',
        ['Compare scores before opinions', 'Call first, then send it in writing'],
        { priority: 'high' },
      ),
      step(34, 'Tell the other candidates', []),
      step(45, 'Prepare the first week', [
        'Contract signed',
        'Account, desk and uniform',
        'Plan for days one to five',
      ]),
      step(56, 'First day', [], { priority: 'high', hours: 4 }),
      step(86, 'Talk after 30 days', [
        'What is going well',
        'What is unclear',
        'Goals for the next two months',
      ]),
    ],
  }),
  projectTemplate({
    id: 'project-client-onboarding',
    name: 'Start a new client',
    category: 'people',
    when: 'From a signed contract to a client who works without help',
    title: '{{client}}: {{service}}',
    client: '{{client}}',
    description:
      '{{service}} for {{client}}, in use from {{finish_date | date:"full"}}. Their contact: {{contact}}.',
    budget: true,
    priority: 'high',
    finish: { label: 'First day of use', day: 28 },
    variables: [
      CLIENT,
      text('service', 'What you deliver', 'Stock system for three stores'),
      text('contact', 'Their contact', 'Sara Haddad'),
    ],
    tasks: [
      step(
        0,
        'Hand over from sales',
        [
          'Read the contract and every promise made',
          'Note dates, price and what is not included',
          'Create the client record',
        ],
        { priority: 'high', hours: 1 },
      ),
      step(
        2,
        'Kickoff call',
        [
          'Who decides and who does the work',
          'What makes this a success',
          'Dates, and how often you report',
        ],
        { priority: 'high', hours: 1.5 },
      ),
      step(4, 'Send the first invoice'),
      step(5, 'Collect what you need from them', [
        'Access and accounts',
        'Lists and files',
        'Logo and wording',
      ]),
      step(10, 'Set it up', [], { hours: 16 }),
      step(17, 'Test with their real data', [
        'Three normal cases',
        'One case that should fail',
        'Fix, and test again',
      ]),
      step(21, 'Show it and get approval', [
        'Go through it with the contact',
        'Approval in writing',
      ]),
      step(24, 'Train their team', [
        'One session for each role',
        'A one-page guide',
        'Who to call for help',
      ]),
      step(
        28,
        'First day of use',
        ['Be there or on the line', 'Check the numbers at closing time'],
        {
          priority: 'urgent',
          hours: 6,
        },
      ),
      step(35, 'One-week check', ['What is hard for them', 'Open questions', 'Close the setup']),
      step(58, 'One-month review', [
        'Compare with what success meant',
        'Ask for a rating or a reference',
        'Talk about what comes next',
      ]),
    ],
  }),
];
