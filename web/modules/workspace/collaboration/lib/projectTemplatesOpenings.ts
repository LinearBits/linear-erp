import type { ProjectTemplate } from './templatePayloads';
import { number, optional, projectTemplate, step, text } from './templateSpec';

/** Openings, moves, launches and events. */
export const OPENING_PROJECT_TEMPLATES: readonly ProjectTemplate[] = [
  projectTemplate({
    id: 'project-store-opening',
    name: 'Open a store',
    category: 'opening',
    when: 'From a signed lease to the first sale',
    title: 'Open {{store}}',
    description:
      'Opening {{store}} at {{address}} on {{finish_date | date:"full"}}.{{#if first_offer}} Opening offer: {{first_offer}}.{{/if}}',
    budget: true,
    priority: 'high',
    finish: { label: 'Opening day', day: 60 },
    variables: [
      text('store', 'Store name', 'Marina branch'),
      text('address', 'Address', '12 Harbor Street'),
      text('first_offer', 'Opening offer', '15% off in the first week', optional),
    ],
    tasks: [
      step(
        0,
        'Sign the lease and take the keys',
        [
          'Read the exit and repair clauses',
          'Take photos of every room',
          'Note the meter readings',
          'Save the signed copy',
        ],
        { priority: 'high', hours: 4 },
      ),
      step(
        3,
        'Apply for the licenses',
        ['Trade license', 'Sign permit', 'Fire safety check', 'Tax registration of the branch'],
        { priority: 'high', hours: 6 },
      ),
      step(7, 'Agree the floor plan and the fittings', [
        'Mark the till, shelves and storage on a plan',
        'Get two quotes for the fittings',
        'Order with a delivery date in writing',
      ]),
      step(10, 'Order internet, power and card machines', [], { priority: 'high', hours: 2 }),
      step(
        14,
        'Hire the team',
        ['Publish the jobs', 'Interview', 'Send the offers', 'Plan the first two weeks of shifts'],
        { priority: 'high', hours: 16 },
      ),
      step(21, 'Set up the branch in the system', [
        'Add the branch, warehouse and tills',
        'Set prices, taxes and the receipt text',
        'Give the store manager access',
      ]),
      step(28, 'Order the opening stock', [
        'Choose the range with the store manager',
        'Set the quantity for four weeks of sales',
        'Send the purchase orders',
      ]),
      step(40, 'Fit out the store', [
        'Shelves and lights',
        'Till counter and cables',
        'Cameras and alarm',
        'Sign over the door',
      ]),
      step(46, 'Receive and shelve the stock', [
        'Check each delivery against its order',
        'Print and place price tags',
        'Count the storage room',
      ]),
      step(50, 'Train the team', [
        'Sale, return and discount at the till',
        'Opening and closing the store',
        'What to do when a customer complains',
        'Fire exits and first aid',
      ]),
      step(52, 'Tell customers', [
        'Map listing and opening hours',
        'Social posts and a message to nearby customers',
        'Posters in the window',
      ]),
      step(
        57,
        'Run a full test day',
        [
          'Sell, return and close a till with real cards',
          'Test the printer without internet',
          'Fix what failed',
        ],
        { priority: 'high', hours: 8 },
      ),
      step(60, 'Opening day', [], { priority: 'urgent', hours: 10 }),
      step(67, 'Look back at the first week', [
        'Compare sales with the plan',
        'Reorder what sold out',
        'Ask the team what to change',
      ]),
    ],
  }),
  projectTemplate({
    id: 'project-office-move',
    name: 'Move office',
    category: 'opening',
    when: 'Changing address without losing a working day',
    title: 'Move to {{new_place}}',
    description: 'Moving from {{old_place}} to {{new_place}} on {{finish_date | date:"full"}}.',
    budget: true,
    priority: 'high',
    finish: { label: 'Moving day', day: 42 },
    variables: [
      text('old_place', 'Old address', '4 Garden Road'),
      text('new_place', 'New address', '18 River Tower, floor 3'),
    ],
    tasks: [
      step(0, 'Give notice on the old office', [
        'Check the last day in the lease',
        'Send notice in writing',
        'Ask what must be repaired',
      ]),
      step(
        2,
        'Order internet for the new office',
        ['Ask for the installation date in writing', 'Plan a backup line for the first week'],
        { priority: 'high' },
      ),
      step(5, 'Draw the seating plan', [
        'Count desks, sockets and meeting rooms',
        'Ask each team what they need nearby',
      ]),
      step(10, 'Choose the moving company', [
        'Get three quotes after a visit',
        'Check their insurance',
        'Book the day and the lift',
      ]),
      step(20, 'Throw away, give away or sell', [
        'Go through old papers and shred what is private',
        'List furniture that will not come',
      ]),
      step(28, 'Change the address', [
        'Bank, tax office and insurance',
        'Clients and suppliers',
        'Website, map listing and email signatures',
        'Address on invoices and receipts',
      ]),
      step(35, 'Pack and label', [
        'Give each person boxes and labels',
        'Number each box by room',
        'Back up servers before they are switched off',
      ]),
      step(40, 'Test the new office', [
        'Internet, phones and printers',
        'Door cards and alarm',
        'Water, light and heating',
      ]),
      step(42, 'Moving day', [], { priority: 'urgent', hours: 10 }),
      step(45, 'Hand back the old office', [
        'Clean and repair',
        'Take photos',
        'Read the meters',
        'Return the keys, and ask for the deposit',
      ]),
    ],
  }),
  projectTemplate({
    id: 'project-product-launch',
    name: 'Launch a product',
    category: 'launch',
    when: 'A new product has to be ready everywhere on one day',
    title: 'Launch {{product}}',
    description:
      'Launching {{product}} for {{audience}} on {{finish_date | date:"full"}}. It worked if: {{target}}.',
    budget: true,
    priority: 'high',
    finish: { label: 'Launch day', day: 45 },
    variables: [
      text('product', 'Product', 'Travel mug, 3 colors'),
      text('audience', 'Who it is for', 'commuters who buy coffee on the way'),
      text('target', 'What success looks like', '400 sold in the first month'),
    ],
    tasks: [
      step(
        0,
        'Agree the goal and who owns what',
        ['Write the goal with a number and a date', 'Name one owner for each part'],
        { priority: 'high', hours: 2 },
      ),
      step(4, 'Talk to ten possible buyers', [
        'Ask what they use today',
        'Show the product and listen',
        'Write down the words they use',
      ]),
      step(8, 'Set the price', [
        'Work out the full cost',
        'Compare with three similar products',
        'Decide the margin and the first offer',
      ]),
      step(
        12,
        'Order the first stock',
        ['Check the sample', 'Agree quantity and delivery date', 'Send the purchase order'],
        { priority: 'high' },
      ),
      step(18, 'Write the product page and take photos', [
        'Size, material and care',
        'Six photos, one in use',
        'Answers to the five likely questions',
      ]),
      step(24, 'Add the product to the system', [
        'Item, variants and barcodes',
        'Price lists and tax',
        'Reorder point',
      ]),
      step(28, 'Plan the campaign', [
        'Email, social and in-store',
        'Who posts what, and when',
        'A link that shows where buyers come from',
      ]),
      step(36, 'Train sales and support', [
        'What it does and who it suits',
        'Returns and warranty',
        'Let everyone try it',
      ]),
      step(
        42,
        'Check that everything is ready',
        ['Stock is on shelves', 'Prices match in store and online', 'Place a test order'],
        { priority: 'high' },
      ),
      step(45, 'Launch day', [], { priority: 'urgent', hours: 8 }),
      step(52, 'First week report', [
        'Sales against the goal',
        'What people ask and complain about',
        'What to change now',
      ]),
      step(75, 'Decide what is next', ['Reorder, change or stop', 'Write down what you learned']),
    ],
  }),
  projectTemplate({
    id: 'project-website-launch',
    name: 'Launch a website',
    category: 'launch',
    when: 'A new or rebuilt site, from first plan to go-live',
    title: 'Website for {{client}}',
    client: '{{client}}',
    description:
      'New website at {{domain}}, live on {{finish_date | date:"full"}}. Its main job: {{main_job}}.',
    budget: true,
    priority: 'high',
    finish: { label: 'Go-live day', day: 56 },
    variables: [
      text('client', 'Client or team', 'Northwind Trading', { sources: ['company'] }),
      text('domain', 'Web address', 'www.example.com'),
      text('main_job', 'What visitors should do', 'book a visit'),
    ],
    tasks: [
      step(0, 'Agree the goal and the pages', [
        'Who visits, and what they want',
        'List of pages',
        'Who approves text and design',
      ]),
      step(5, 'Collect access and material', [
        'Domain and hosting',
        'Logo, colors and fonts',
        'Photos you are allowed to use',
      ]),
      step(10, 'Write the text', [
        'Home page first',
        'One clear action on each page',
        'Contact, privacy and terms',
      ]),
      step(14, 'Design the main pages', [
        'Phone first, then desktop',
        'Forms with errors and success',
        'Approval in writing',
      ]),
      step(26, 'Build the site', [], { hours: 40 }),
      step(40, 'Add the content', [
        'Text and photos in every page',
        'Page titles and descriptions',
        'Text for people who cannot see the images',
      ]),
      step(
        45,
        'Test',
        [
          'Phone, tablet and three browsers',
          'Each form, all the way to the inbox',
          'Keyboard only',
          'Speed on a slow connection',
        ],
        { priority: 'high' },
      ),
      step(50, 'Move old addresses', [
        'List the old pages people visit',
        'Send each to its new page',
      ]),
      step(
        56,
        'Go live',
        [
          'Back up the old site',
          'Point the domain',
          'Check the padlock in the address bar',
          'Send the site map to search engines',
        ],
        { priority: 'urgent', hours: 4 },
      ),
      step(58, 'Train the people who will edit it', [
        'Change a text and a photo',
        'Add a news item',
        'Who to call when it breaks',
      ]),
      step(70, 'Look at the first two weeks', [
        'Visits and the main action',
        'Broken links',
        'Three things to improve',
      ]),
    ],
  }),
  projectTemplate({
    id: 'project-event',
    name: 'Run an event',
    category: 'launch',
    when: 'A customer evening, a stand at a fair or a team day',
    title: '{{event}}',
    description:
      '{{event}} at {{place}} on {{finish_date | date:"full"}}, for about {{guests}} people. The aim: {{aim}}.',
    budget: true,
    priority: 'high',
    finish: { label: 'Event day', day: 35 },
    variables: [
      text('event', 'Event name', 'Winter customer evening'),
      text('place', 'Place', 'City branch'),
      number('guests', 'How many people', '60'),
      text('aim', 'What it is for', 'show the new range to our best customers'),
    ],
    tasks: [
      step(0, 'Agree the aim, date and budget', [], { priority: 'high', hours: 2 }),
      step(
        3,
        'Book the place',
        [
          'Visit it at the same hour',
          'Check power, parking and access',
          'Sign and pay the deposit',
        ],
        { priority: 'high' },
      ),
      step(6, 'Book food, sound and photos', [
        'Two quotes for each',
        'Ask about allergies and diets',
        'Confirm arrival times in writing',
      ]),
      step(8, 'Write the guest list and send invitations', [
        'Invite about twice as many as you need',
        'Ask for an answer by a date',
      ]),
      step(15, 'Plan the program', [
        'Who opens, who speaks and for how long',
        'What guests do in the first ten minutes',
      ]),
      step(21, 'Print signs, badges and handouts'),
      step(27, 'Remind guests who have not answered'),
      step(31, 'Brief the team', [
        'Who stands where',
        'Phone numbers of every supplier',
        'What to do if it rains or someone is ill',
      ]),
      step(34, 'Set up and test', ['Sound, screen and light', 'Walk the route of a guest']),
      step(35, 'Event day', [], { priority: 'urgent', hours: 10 }),
      step(37, 'Thank guests and send photos'),
      step(42, 'Close the event', [
        'Pay the suppliers',
        'Compare cost with budget',
        'Follow up on new contacts',
        'Write what to do better',
      ]),
    ],
  }),
];
