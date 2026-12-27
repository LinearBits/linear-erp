import type { TaskTemplate } from './templatePayloads';
import { choice, date, long, money, optional, taskTemplate, text, time } from './templateSpec';

/** Where the person works stays the same from one day to the next. */
const STORE = text('store', 'Store', 'City branch', { sources: ['branch'], remember: true });
const WAREHOUSE = text('warehouse', 'Warehouse', 'Main warehouse', { remember: true });

/** Stores, stock, marketing and IT. */
export const OPERATIONS_TASK_TEMPLATES: readonly TaskTemplate[] = [
  taskTemplate({
    id: '110e8400-e29b-41d4-a716-446655440102',
    name: 'Open the store',
    category: 'operations',
    when: 'Every morning before the doors open',
    title: 'Open {{store}}, {{day | date:"short"}}',
    description: `Store: {{store}}
Day: {{day | date:"full"}}{{#if float}}
Cash to start with: {{float | money}} in each drawer{{/if}}{{#if note}}
For today: {{note}}{{/if}}`,
    checklist: [
      'Switch off the alarm, and look for anything out of place',
      'Turn on lights, music, fridges and screens',
      'Count the starting cash in each drawer and open the tills',
      'Test the card machine and the receipt printer',
      'Walk the floor: prices, gaps on shelves, clean entrance',
      'Tell the team about offers and items that are out of stock',
      'Open the doors on time',
    ],
    priority: 'high',
    hours: 0.75,
    due: 'day',
    variables: [
      STORE,
      money('float', 'Starting cash per drawer', '200', { optional: true, remember: true }),
      text('note', 'Anything special today', 'Delivery at 11:00', optional),
      date('day', 'Day', '@tomorrow'),
    ],
  }),
  taskTemplate({
    id: '110e8400-e29b-41d4-a716-446655440103',
    name: 'Close the store',
    category: 'operations',
    when: 'Every evening after the last customer',
    title: 'Close {{store}}, {{day | date:"short"}}',
    description: `Store: {{store}}
Day: {{day | date:"full"}}{{#if note}}
For tonight: {{note}}{{/if}}`,
    checklist: [
      'Check that no customer is left inside',
      'Count each drawer with a second person',
      'Close the tills, and explain any difference in writing',
      'Put the cash in the safe, and note the amount and the bag number',
      'Match card totals with the card machine',
      'Put away fresh goods and check the fridge temperature',
      'Take out the trash and clean the counters',
      'Lock windows and back door, then set the alarm',
    ],
    priority: 'high',
    hours: 0.75,
    due: 'day',
    variables: [
      STORE,
      text('note', 'Anything special tonight', 'Window cleaners come at 22:00', optional),
      date('day', 'Day', '@today'),
    ],
  }),
  taskTemplate({
    id: '1313e84b-ac22-5ebe-882c-eabcba938205',
    name: 'Maintenance visit',
    category: 'operations',
    when: 'A technician is coming, or should be',
    title: 'Service {{equipment}} at {{place}}',
    description: `Equipment: {{equipment}}
Where: {{place}}
Problem or service: {{problem}}
Technician: {{technician}}
Visit: {{visit_date | date:"full"}}`,
    checklist: [
      'Check the warranty and the date of the last service',
      'Agree the price for the visit before they come',
      'Clear the space, and tell the team when it will be off',
      'Stay with the technician and note what was changed',
      'Test it before they leave',
      'Save the report and the bill',
      'Set the next service date',
    ],
    priority: 'medium',
    hours: 1,
    due: 'visit_date',
    variables: [
      text('equipment', 'Equipment', 'Walk-in fridge'),
      text('place', 'Where it is', 'City branch, back room'),
      text('problem', 'Problem or service', 'Yearly service, door does not seal'),
      text('technician', 'Technician', 'CoolFix, Mr. Adham'),
      date('visit_date', 'Visit date', '@today+3b'),
    ],
  }),
  taskTemplate({
    id: 'b08fd753-7dbd-53f7-ac1f-1b199841fda9',
    name: 'Incident report',
    category: 'operations',
    when: 'An injury, a theft, damage or a near miss',
    title: 'Incident at {{place}}: {{summary}}',
    description: `Kind: {{kind}}
Where: {{place}}
When: {{incident_date | date:"full"}}{{#if incident_time}} at {{incident_time}}{{/if}}
What happened: {{details}}{{#if witnesses}}
Who saw it: {{witnesses}}{{/if}}`,
    checklist: [
      'Make sure people are safe and get help if anyone is hurt',
      'Take photos before anything is moved',
      'Save the camera recording',
      'Write down what each person saw, in their own words',
      'Tell the manager, and the police or insurer if needed',
      'Find the cause',
      'Agree what changes, who does it and by when',
    ],
    priority: 'urgent',
    hours: 1.5,
    dueIn: '@today',
    variables: [
      choice('kind', 'Kind of incident', ['Injury', 'Theft', 'Damage', 'Near miss', 'Other']),
      text('place', 'Where', 'Loading bay'),
      text('summary', 'In a few words', 'pallet fell from the rack'),
      long(
        'details',
        'What happened',
        'The rack leg was bent. One pallet slid off. Nobody was near.',
      ),
      text('witnesses', 'Who saw it', 'Tarek and the driver', optional),
      date('incident_date', 'Day it happened', '@today'),
      time('incident_time', 'Time it happened', optional),
    ],
  }),
  taskTemplate({
    id: '110e8400-e29b-41d4-a716-446655440104',
    name: 'Stock count',
    category: 'inventory',
    when: 'Counting one area and explaining the difference',
    title: 'Count {{area}} at {{warehouse}}',
    description: `Warehouse: {{warehouse}}
Area: {{area}}
Count on: {{count_date | date:"full"}}
Counted by: {{counters}}`,
    checklist: [
      'Finish open receipts, transfers and sales for the area',
      'Tidy the shelves and label what has no label',
      'Stop stock moving in or out during the count',
      'Count without looking at the system number',
      'Have a second person count every difference again',
      'Look for the reason: wrong unit, wrong place, theft or damage',
      'Post the adjustment once it is approved',
    ],
    priority: 'high',
    hours: 4,
    due: 'count_date',
    variables: [
      WAREHOUSE,
      text('area', 'Area', 'Aisles 1 to 4'),
      text('counters', 'Who counts', 'Hoda and Ziad'),
      date('count_date', 'Count date', '@today+3b'),
    ],
  }),
  taskTemplate({
    id: '4ed72018-2d31-5c11-b381-9f4b3e0e83fb',
    name: 'Receive a delivery',
    category: 'inventory',
    when: 'A supplier truck is on its way',
    title: 'Receive {{order}} from {{supplier}}',
    description: `Supplier: {{supplier}}
Purchase order: {{order}}
Warehouse: {{warehouse}}
Expected: {{arrival | date:"full"}}{{#if note}}
Watch for: {{note}}{{/if}}`,
    checklist: [
      'Make space and have the purchase order ready',
      'Check the seal, the boxes and the temperature before unloading',
      'Count each line against the order, not the delivery note',
      'Check batch numbers and expiry dates',
      'Write missing or damaged goods on the driver copy, with photos',
      'Post the goods receipt the same day',
      'Label the goods and put them away, oldest in front',
      'Tell purchasing about any difference',
    ],
    priority: 'high',
    hours: 2,
    due: 'arrival',
    variables: [
      text('supplier', 'Supplier', 'Delta Packaging', { sources: ['vendor'] }),
      text('order', 'Purchase order', 'PO-0912'),
      WAREHOUSE,
      text('note', 'What to watch for', 'Two boxes were wet last time', optional),
      date('arrival', 'Expected on', '@today+2b'),
    ],
  }),
  taskTemplate({
    id: '7f4562b9-1c81-5a11-960e-f3100cdfb89d',
    name: 'Write off damaged stock',
    category: 'inventory',
    when: 'Goods are broken, expired or cannot be sold',
    title: 'Write off {{item}} at {{warehouse}}',
    description: `Item: {{item}}
How much: {{quantity}}
Where: {{warehouse}}
Reason: {{reason}}{{#if value}}
Cost value: {{value | money}}{{/if}}`,
    checklist: [
      'Move the goods away from stock that can be sold',
      'Take photos and count them with a second person',
      'Check whether the supplier or insurer will pay',
      'Ask whether they can be sold at a lower price or given away',
      'Get the write-off approved',
      'Post the stock adjustment with the reason',
      'Throw them away safely and note the date',
    ],
    priority: 'medium',
    hours: 1,
    variables: [
      text('item', 'Item', 'Olive oil 1 L'),
      text('quantity', 'How much', '18 bottles'),
      WAREHOUSE,
      choice('reason', 'Reason', ['Broken', 'Expired', 'Water damage', 'Recalled', 'Other']),
      money('value', 'Cost value', '140', optional),
    ],
  }),
  taskTemplate({
    id: 'f82247df-e48a-595e-87c8-ed4ccefc3a3d',
    name: 'Set up a promotion',
    category: 'marketing',
    when: 'An offer has to be right at the till on day one',
    title: 'Set up the {{offer}} offer',
    description: `Offer: {{offer}}
Runs: {{offer_start | date:"short"}} to {{offer_end | date:"short"}}
On: {{products}}
Where: {{stores}}`,
    checklist: [
      'Check the margin after the discount',
      'Check there is enough stock, and order more if not',
      'Create the promotion with its start and end date',
      'Test it at a till: right items, right price, works with a return',
      'Print price tags and posters',
      'Tell cashiers how it works and what is left out',
      'Put it on the website and social pages',
      'After it ends, compare sales and margin with a normal week',
    ],
    priority: 'high',
    hours: 3,
    dueIn: '@today+5b',
    variables: [
      text('offer', 'Offer', 'Buy 2 get 1 free'),
      text('products', 'Products', 'All school bags'),
      text('stores', 'Where it is valid', 'All stores and online'),
      date('offer_start', 'First day', '@today+7d'),
      date('offer_end', 'Last day', '@today+14d'),
    ],
  }),
  taskTemplate({
    id: '2452f025-1cd1-5d9d-8f56-6edcab25d0de',
    name: 'Send a customer email',
    category: 'marketing',
    when: 'News or an offer for a group of customers',
    title: 'Customer email: {{subject}}',
    description: `About: {{subject}}
For: {{audience}}
What they should do: {{action}}
Send on: {{send_date | date:"full"}}`,
    checklist: [
      'Pick only people who agreed to get email',
      'Write the subject line in under 50 characters',
      'Say the news in the first two lines',
      'Use one button with a clear action',
      'Send a test, and open it on a phone',
      'Check every link, price and date',
      'Have someone else read it',
      'After two days, write down opens, clicks and orders',
    ],
    priority: 'medium',
    hours: 2,
    due: 'send_date',
    variables: [
      text('subject', 'Subject', 'New winter opening hours'),
      text('audience', 'Who gets it', 'Customers who bought in the last six months'),
      text('action', 'What they should do', 'Book a fitting online'),
      date('send_date', 'Send date', '@today+5b'),
    ],
  }),
  taskTemplate({
    id: 'e41c2f73-1b94-5fc5-a061-8170b503bb27',
    name: 'Set up a device',
    category: 'it',
    when: 'A new till, laptop or phone before someone uses it',
    title: 'Set up {{device}} for {{person}}',
    description: `Device: {{device}}
For: {{person}}
Needed by: {{needed_by | date}}{{#if apps}}
Needs: {{apps}}{{/if}}`,
    checklist: [
      'Write down the serial number and add it to the asset list',
      'Install updates',
      'Turn on the screen lock and disk encryption',
      'Create an account for this person, without admin rights',
      'Install only the apps they need',
      'Connect the printer, scanner and Wi-Fi, and test them',
      'Turn on backup and find-my-device',
      'Hand it over, and get a signature',
    ],
    priority: 'medium',
    hours: 2,
    due: 'needed_by',
    variables: [
      text('device', 'Device', 'till tablet'),
      text('person', 'Who will use it', 'Nour, City branch'),
      text('apps', 'What it needs', 'Till, email and the label printer', optional),
      date('needed_by', 'Needed by', '@today+3b'),
    ],
  }),
  taskTemplate({
    id: '97200f0e-acf9-520d-8c99-76eed64a7c7b',
    name: 'Review who has access',
    category: 'it',
    when: 'Every quarter, or after people change jobs',
    title: 'Access review: {{system}}',
    description: `System: {{system}}
Reviewed with: {{owner}}
Finish by: {{due_date | date}}`,
    checklist: [
      'Export the list of people and their roles',
      'Mark people who left, and end their access today',
      'Mark people who changed jobs',
      'Ask {{owner}} to confirm everyone else',
      'Check each administrator: do they still need it?',
      'Check shared accounts and old API keys',
      'Turn on two-step sign-in where it is off',
      'Save the list with the date and who confirmed it',
    ],
    priority: 'high',
    hours: 2,
    dueIn: '@today+10b',
    variables: [
      text('system', 'System', 'This ERP workspace'),
      text('owner', 'Who confirms the list', 'Operations manager'),
    ],
  }),
];
