import type { TaskTemplate } from './templatePayloads';
import {
  choice,
  CLIENT,
  date,
  long,
  money,
  optional,
  taskTemplate,
  text,
  time,
} from './templateSpec';

const INVOICE = text('invoice', 'Invoice number', 'INV-1042', { sources: ['invoice_number'] });
const SUPPLIER = text('supplier', 'Supplier', 'Delta Packaging', { sources: ['vendor'] });

/** Sales, customer care, finance, people and purchasing. */
export const OFFICE_TASK_TEMPLATES: readonly TaskTemplate[] = [
  taskTemplate({
    id: 'c7f5e152-a7c0-5f51-aabf-4a8b4fdb218d',
    name: 'Follow up on a quote',
    category: 'sales',
    when: 'A quote went out and nobody has answered',
    title: 'Follow up: quote {{quote}} for {{client}}',
    description: `Client: {{client}}
Quote: {{quote}}, {{amount | money}}
Sent on: {{sent_date | date}}
Speak to: {{contact}}{{#if concern}}
Their concern so far: {{concern}}{{/if}}`,
    checklist: [
      'Read the quote and the last messages again',
      'Call first, then write if there is no answer',
      'Ask what is holding the decision back',
      'Offer a smaller scope before a lower price',
      'Agree a date for their answer and write it on the quote',
      'Mark the quote won or lost, with the reason',
    ],
    priority: 'high',
    hours: 0.5,
    dueIn: '@today+2b',
    variables: [
      CLIENT,
      text('quote', 'Quote number', 'QT-2031'),
      money('amount', 'Quote total', '4,800'),
      text('contact', 'Who to speak to', 'Sara Haddad'),
      text('concern', 'Their concern so far', 'Delivery before the season starts', optional),
      date('sent_date', 'Sent on', '@today-7d'),
    ],
  }),
  taskTemplate({
    id: '6798ddf6-2c74-5d50-97e4-b1ef35ba5cfb',
    name: 'Resolve a complaint',
    category: 'support',
    when: 'A customer is unhappy and needs one owner',
    title: 'Complaint from {{customer}}: {{summary}}',
    description: `Customer: {{customer}}
What happened: {{details}}
They ask for: {{request}}{{#if order}}
Order or receipt: {{order}}{{/if}}`,
    checklist: [
      'Reply today: say you have it and when they will hear back',
      'Check the order, the receipt and past messages',
      'Speak to the person who served them',
      'Decide what you can offer, and ask for approval if it is over your limit',
      'Call the customer with the answer, and say sorry once',
      'Do what you promised, and check that it reached them',
      'Write what would stop this from happening again',
    ],
    priority: 'high',
    hours: 1,
    dueIn: '@today+1b',
    variables: [
      text('customer', 'Customer', 'Mr. Farid', { sources: ['client_name', 'client'] }),
      text('summary', 'In a few words', 'wrong size delivered twice'),
      long(
        'details',
        'What happened',
        'Ordered size 42 on Monday. Size 44 came, and again on Thursday.',
      ),
      choice('request', 'What they ask for', [
        'A refund',
        'A replacement',
        'An apology',
        'An explanation',
        'They have not said',
      ]),
      text('order', 'Order or receipt number', 'SO-3310', optional),
    ],
  }),
  taskTemplate({
    id: '2d1971d7-4b6d-549d-af34-298f0b015b4d',
    name: 'Chase an overdue invoice',
    category: 'finance',
    when: 'An invoice is past its due date',
    title: 'Collect {{invoice}} from {{client}}',
    description: `Client: {{client}}
Invoice: {{invoice}}, {{amount | money}}
Was due: {{invoice_due | date}}
Speak to: {{contact}}`,
    checklist: [
      'Check the bank and the client account for a payment nobody matched',
      'Check for an open complaint or credit note on the invoice',
      'Send the invoice again with the payment details',
      'Call, and ask for a payment date',
      'Write the promised date on the invoice',
      'If the date passes, agree a plan or hold new orders',
    ],
    priority: 'high',
    hours: 0.5,
    dueIn: '@today+1b',
    variables: [
      CLIENT,
      INVOICE,
      money('amount', 'Amount still open', '1,250'),
      text('contact', 'Who pays invoices there', 'Accounts, Mr. Nabil'),
      date('invoice_due', 'Invoice was due', '@today-7d'),
    ],
  }),
  taskTemplate({
    id: 'ffe04ea7-0fe3-5623-8eb9-9dc5bdbe7cf5',
    name: 'Check a supplier bill',
    category: 'finance',
    when: 'Before a bill is approved for payment',
    title: 'Check bill {{bill}} from {{supplier}}',
    description: `Supplier: {{supplier}}
Bill: {{bill}}, {{amount | money}}
Pay by: {{pay_by | date}}{{#if order}}
Purchase order: {{order}}{{/if}}`,
    checklist: [
      'Match the bill to the purchase order',
      'Match quantities to what the warehouse received',
      'Check prices, discount and tax',
      'Make sure the same bill was not entered before',
      'If the bank details changed, call the supplier on the number you already have',
      'Send it for approval, or back to the supplier with the reason',
    ],
    priority: 'medium',
    hours: 0.5,
    due: 'pay_by',
    variables: [
      SUPPLIER,
      text('bill', 'Bill number', 'B-7781'),
      money('amount', 'Bill total', '2,340'),
      text('order', 'Purchase order', 'PO-0912', optional),
      date('pay_by', 'Pay by', '@today+5b'),
    ],
  }),
  taskTemplate({
    id: '31205ad5-6898-58d6-afeb-627d3adc68c5',
    name: 'Check payroll before it runs',
    category: 'finance',
    when: 'The day before a payroll run is approved',
    title: 'Check payroll for {{period}}',
    description: `Period: {{period}}
Pay day: {{pay_day | date:"full"}}
Approved by: {{approver}}`,
    checklist: [
      'Check people who joined or left in the period',
      'Check unpaid leave, overtime and late hours with managers',
      'Check new salaries, bonuses and deductions against signed papers',
      'Compare the total with last month and explain the difference',
      'Look at the highest, the lowest and any zero payslip',
      'Get the approval in the system before you make the bank file',
      'Check the bank file total against the approved total',
    ],
    priority: 'high',
    hours: 2,
    dueIn: '@today+2b',
    variables: [
      text('period', 'Pay period', 'December 2026', { defaultValue: '@month' }),
      text('approver', 'Who approves it', 'Finance manager'),
      date('pay_day', 'Pay day', '@monthEnd'),
    ],
  }),
  taskTemplate({
    id: '110e8400-e29b-41d4-a716-446655440105',
    name: 'Month-end close',
    category: 'finance',
    when: 'The first working days after a month ends',
    title: 'Close {{period}}',
    description: `Month: {{period}}
Reports go to: {{reader}}{{#if watch}}
Look closely at: {{watch}}{{/if}}`,
    checklist: [
      'Enter the last supplier bills and expense claims',
      'Match the bank, cash and card accounts',
      'Post depreciation, prepaid costs and salaries',
      'Count cash and compare stock value with the ledger',
      'Go through unpaid invoices, and decide what may not be paid',
      'Read the trial balance and explain odd amounts',
      'Prepare the tax figures',
      'Lock the month once it is approved',
      'Send the profit and loss with three lines on what changed',
    ],
    priority: 'high',
    hours: 6,
    dueIn: '@today+5b',
    variables: [
      text('period', 'Month to close', 'November 2026', { defaultValue: '@month-1m' }),
      text('reader', 'Who gets the reports', 'The owner and the accountant'),
      text('watch', 'What to look at closely', 'Courier costs, which doubled', optional),
    ],
  }),
  taskTemplate({
    id: '110e8400-e29b-41d4-a716-446655440101',
    name: 'Welcome a new employee',
    category: 'hr',
    when: 'Someone has signed and has a start date',
    title: 'Welcome {{employee}}, {{role}}',
    description: `New employee: {{employee}}
Job: {{role}}
First day: {{first_day | date:"full"}}
Manager: {{manager}}{{#if place}}
Works at: {{place}}{{/if}}`,
    checklist: [
      'Collect the signed contract, ID copy and bank details',
      'Create the employee record, with salary and leave',
      'Give system access for this job only',
      'Prepare the desk, uniform, keys and device',
      'Send the first-day plan to {{employee}}',
      'Introduce the team and the person who will help them',
      'Go through safety, hours and leave rules',
      'Meet after one week, and again after one month',
    ],
    priority: 'high',
    hours: 4,
    due: 'first_day',
    variables: [
      text('employee', 'Employee', 'Nour Salem'),
      text('role', 'Job', 'Senior cashier'),
      text('manager', 'Manager', 'Omar Adel'),
      text('place', 'Where they work', 'City branch', optional),
      date('first_day', 'First day', '@today+14d'),
    ],
  }),
  taskTemplate({
    id: '088303f7-d76b-519d-b9f6-45435b51f267',
    name: 'Interview a candidate',
    category: 'hr',
    when: 'An interview is booked and you lead it',
    title: 'Interview {{candidate}} for {{role}}',
    description: `Candidate: {{candidate}}
Job: {{role}}
When: {{interview_date | date:"full"}} at {{interview_time}}
With you in the room: {{panel | default:"nobody else"}}

What this interview must find out: {{focus}}`,
    checklist: [
      'Read the application, and mark what you want to hear more about',
      'Choose five questions about real work, the same for every candidate',
      'Agree who asks what',
      'Leave ten minutes for their questions',
      'Write your score before you talk to the others',
      'Tell the candidate when they will hear from you, and keep to it',
    ],
    priority: 'high',
    hours: 1.5,
    due: 'interview_date',
    time: 'interview_time',
    variables: [
      text('candidate', 'Candidate', 'Yara Mansour'),
      text('role', 'Job', 'Warehouse supervisor'),
      text('focus', 'What to find out', 'How they handled a stock shortage'),
      text('panel', 'Who joins you', 'Hassan from operations', optional),
      date('interview_date', 'Interview date', '@today+3b'),
      time('interview_time', 'Start time'),
    ],
  }),
  taskTemplate({
    id: '83b5cff0-58b6-541d-bafa-e323a734394f',
    name: 'Prepare a performance review',
    category: 'hr',
    when: 'Two weeks before you sit down with someone',
    title: 'Performance review: {{employee}}',
    description: `Employee: {{employee}}
Period: {{period}}
Meeting: {{review_date | date:"full"}}`,
    checklist: [
      'Ask {{employee}} to write their own view first',
      'Collect facts: goals, numbers and examples from the whole period',
      'Ask two people who work with them',
      'Write what went well, with an example for each point',
      'Write one or two things to change, with an example',
      'Have the talk before any rating is final',
      'Agree goals with dates and save them',
    ],
    priority: 'medium',
    hours: 3,
    due: 'review_date',
    variables: [
      text('employee', 'Employee', 'Karim Fathy'),
      text('period', 'Period', 'July to December 2026'),
      date('review_date', 'Review meeting', '@today+14d'),
    ],
  }),
  taskTemplate({
    id: '74523370-f669-5a8c-9c60-fa91a2412092',
    name: 'Employee leaving',
    category: 'hr',
    when: 'Someone resigned or their contract ends',
    title: 'Last day of {{employee}}',
    description: `Employee: {{employee}}
Job: {{role}}
Last day: {{last_day | date:"full"}}
Work goes to: {{takeover}}`,
    checklist: [
      'Confirm the last day in writing',
      'List open work, and hand each item to {{takeover}}',
      'Work out unused leave and the final pay',
      'Collect keys, card, uniform and devices',
      'End system access at the end of the last day',
      'Move files, email and customer contacts to {{takeover}}',
      'Have an exit talk and write down what you learn',
      'Give the final papers',
    ],
    priority: 'high',
    hours: 3,
    due: 'last_day',
    variables: [
      text('employee', 'Employee', 'Dina Hosny'),
      text('role', 'Job', 'Purchasing officer'),
      text('takeover', 'Who takes over the work', 'Samir'),
      date('last_day', 'Last day', '@today+14d'),
    ],
  }),
  taskTemplate({
    id: '110e8400-e29b-41d4-a716-446655440106',
    name: 'Approve a new supplier',
    category: 'purchasing',
    when: 'Before the first order with someone new',
    title: 'Check new supplier: {{supplier}}',
    description: `Supplier: {{supplier}}
What they would supply: {{supplies}}
Contact: {{contact}}`,
    checklist: [
      'Collect the tax registration and trade license',
      'Get bank details in writing, and confirm them by phone',
      'Ask two of their customers how they deliver',
      'Agree price, payment terms, lead time and returns',
      'Order a sample or a small first delivery',
      'Check the sample against what was agreed',
      'Create the supplier record and link the products',
    ],
    priority: 'medium',
    hours: 2,
    dueIn: '@today+10b',
    variables: [
      SUPPLIER,
      text('supplies', 'What they supply', 'Boxes and paper bags'),
      text('contact', 'Contact', 'Ms. Laila, sales'),
    ],
  }),
  taskTemplate({
    id: '8c274571-1ddc-5041-8a20-2bdf2bb80b44',
    name: 'Compare supplier quotes',
    category: 'purchasing',
    when: 'A purchase large enough to ask more than one supplier',
    title: 'Compare quotes for {{item}}',
    description: `To buy: {{item}}
How much: {{quantity}}
Needed by: {{needed_by | date}}{{#if suppliers}}
Ask: {{suppliers}}{{/if}}`,
    checklist: [
      'Write one clear request, so the quotes can be compared',
      'Send it to at least three suppliers with the same reply date',
      'Compare the full cost with delivery, tax and fees',
      'Compare payment terms, lead time and warranty',
      'Ask the best two for a better offer',
      'Write why you chose the winner',
      'Tell the others, and create the purchase order',
    ],
    priority: 'medium',
    hours: 3,
    dueIn: '@today+5b',
    variables: [
      text('item', 'What to buy', 'Receipt printers'),
      text('quantity', 'How much', '12 pieces'),
      text('suppliers', 'Suppliers to ask', 'Delta, OfficePro and Matrix', optional),
      date('needed_by', 'Needed by', '@today+14d'),
    ],
  }),
  taskTemplate({
    id: '37ea78c0-14d0-594d-a958-a7982c61503d',
    name: 'Contract renewal',
    category: 'purchasing',
    when: 'A contract ends soon or renews by itself',
    title: 'Decide on the {{contract}} contract',
    description: `Contract: {{contract}}
With: {{supplier}}
Ends or renews: {{end_date | date}}
Last day to cancel: {{notice_date | date}}{{#if cost}}
Cost a year: {{cost | money}}{{/if}}`,
    checklist: [
      'Read the renewal and notice clauses',
      'Ask the people who use it whether it still helps',
      'Compare what you pay with what you use',
      'Get one other price',
      'Decide: renew, change or end it',
      'Send the decision in writing before the last day to cancel',
      'Save the signed copy and set the next reminder',
    ],
    priority: 'high',
    hours: 1.5,
    due: 'notice_date',
    variables: [
      text('contract', 'What it is for', 'cleaning'),
      text('supplier', 'With whom', 'BrightCare', { sources: ['vendor'] }),
      money('cost', 'Cost a year', '6,000', optional),
      date('notice_date', 'Last day to cancel', '@today+14d'),
      date('end_date', 'Ends or renews on', '@today+45d'),
    ],
  }),
];
