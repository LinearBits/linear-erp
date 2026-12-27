import type { DraftTemplate } from '@erp/components/templates/DraftTemplateBar';

/**
 * Orders, requests for quotation and purchase requests to start from. They
 * name no supplier, product or price; each says what a buyer would otherwise
 * type again.
 */

export const ORDER_STARTS: readonly DraftTemplate[] = [
  {
    id: 'restock',
    title: 'Regular restock',
    description: 'The usual goods within a week, in one delivery.',
    category: 'Stock',
    payload: {
      expected: '@today+7d',
      notes:
        'Please send everything in one delivery. If something is out of stock, tell us before you ship so we can change the order.',
    },
  },
  {
    id: 'urgent-restock',
    title: 'Urgent restock',
    description: 'Needed in two days, in parts if that is faster.',
    category: 'Stock',
    payload: {
      expected: '@today+2d',
      notes:
        'We are out of stock. Send what you have today and the rest when it is ready, and share the tracking number.',
    },
  },
  {
    id: 'fresh-goods',
    title: 'Fresh goods for tomorrow',
    description: 'Food and flowers for the morning delivery.',
    category: 'Stock',
    payload: {
      expected: '@tomorrow',
      notes:
        'Deliver before opening time in cooled transport. Please leave out anything close to its use-by date and call us instead of sending a substitute.',
    },
  },
  {
    id: 'season-stock',
    title: 'Stock for the season',
    description: 'A large order that can arrive in two parts.',
    category: 'Stock',
    payload: {
      expected: '@today+45d',
      terms: 'net_30',
      notes:
        'Deliver in two parts: half by the date on this order and the rest two weeks later. Bill each delivery separately.',
    },
  },
  {
    id: 'monthly-order',
    title: 'Monthly standing order',
    description: 'The same goods for the first day of next month.',
    category: 'Stock',
    payload: {
      expected: '@monthStart+1m',
      notes: 'Monthly order for {{@month+1m}}. Tell us a week ahead if a price will change.',
    },
  },
  {
    id: 'import-order',
    title: 'Order from abroad',
    description: 'Two months by sea, with the papers customs asks for.',
    category: 'Special orders',
    payload: {
      expected: '@today+60d',
      notes:
        'Before the goods leave, email us the commercial invoice, the packing list and the transport document. Write the country of origin on every carton.',
    },
  },
  {
    id: 'sample-order',
    title: 'Samples to approve',
    description: 'One of each before the full order.',
    category: 'Special orders',
    payload: {
      expected: '@today+10d',
      notes:
        'Samples for approval. Mark each piece with its item code, color and size. The full order follows once we approve them.',
    },
  },
  {
    id: 'printed-goods',
    title: 'Printed or branded goods',
    description: 'Packaging, labels and clothing with your logo.',
    category: 'Special orders',
    payload: {
      expected: '@today+21d',
      notes:
        'Send a proof first and print only after we approve it in writing. Keep the printing plates for repeat orders.',
    },
  },
  {
    id: 'equipment-order',
    title: 'Equipment',
    description: 'Machines and tools, with papers and serial numbers.',
    category: 'Special orders',
    payload: {
      expected: '@today+30d',
      terms: 'net_30',
      notes:
        'Include the manual and the warranty papers, and list the serial numbers on the delivery note. Call us two days ahead so someone can receive it.',
    },
  },
  {
    id: 'send-to-customer',
    title: 'Send straight to our customer',
    description: 'The supplier ships to the customer’s address.',
    category: 'Special orders',
    payload: {
      expected: '@today+5d',
      notes:
        'Ship to the address on this order. Leave prices and invoices out of the parcel, and email us the tracking number.',
    },
  },
  {
    id: 'service-visit',
    title: 'Service visit',
    description: 'Repairs, cleaning or maintenance on site.',
    category: 'Special orders',
    payload: {
      expected: '@today+14d',
      terms: 'net_15',
      notes:
        'Please confirm the day and the name of the person coming. Get our signature on the work report before you leave.',
    },
  },
];

export const RFQ_STARTS: readonly DraftTemplate[] = [
  {
    id: 'compare-prices',
    title: 'Compare prices',
    description: 'The same goods from several suppliers, answers in a week.',
    category: 'Goods',
    payload: {
      title: 'Price comparison, {{@month}}',
      due: '@today+7d',
      description:
        'Please quote for each item:\n- unit price and the price for larger quantities\n- delivery time from your order confirmation\n- delivery cost to our address\n- how long the price is valid',
    },
  },
  {
    id: 'urgent-quote',
    title: 'Urgent quote',
    description: 'Answers in two days for something that cannot wait.',
    category: 'Goods',
    payload: {
      title: 'Urgent: quote needed this week',
      due: '@today+2d',
      description:
        'Please quote only for what you have in stock now, with the earliest day you can deliver. A part delivery is fine.',
    },
  },
  {
    id: 'yearly-supply',
    title: 'Supply for next year',
    description: 'Fixed prices for a year of regular orders.',
    category: 'Goods',
    payload: {
      title: 'Supply for {{@year+1y}}',
      due: '@today+30d',
      description:
        'The quantities below are what we expect to order over the year, in monthly deliveries.\nPlease quote:\n- a price fixed for the year, or how and when it can change\n- the smallest order you accept\n- payment terms\n- the stock you keep ready for us',
    },
  },
  {
    id: 'packaging-quote',
    title: 'Packaging and print',
    description: 'Boxes, bags and labels with sizes, colors and run lengths.',
    category: 'Goods',
    payload: {
      title: 'Printed packaging',
      due: '@today+14d',
      description:
        'Size:\nMaterial and thickness:\nPrint colors and sides:\nQuantity for each run:\n\nPlease include the cost of plates and proofs, and send samples of a similar job.',
    },
  },
  {
    id: 'materials-quote',
    title: 'Raw materials',
    description: 'Grade, certificates and batch sizes.',
    category: 'Goods',
    payload: {
      title: 'Raw materials for {{@quarter+3m}}',
      due: '@today+14d',
      description:
        'Grade or specification:\nCertificates needed:\nPackaging (bags, drums, bulk):\n\nPlease quote the price for each batch size, the lead time and the shelf life.',
    },
  },
  {
    id: 'workwear-quote',
    title: 'Uniforms and workwear',
    description: 'Clothing in several sizes with a logo.',
    category: 'Goods',
    payload: {
      title: 'Staff uniforms',
      due: '@today+14d',
      description:
        'Pieces for each size:\nColors:\nLogo and where it goes:\n\nPlease quote embroidery and print separately, and tell us the price for adding a few pieces later.',
    },
  },
  {
    id: 'equipment-quote',
    title: 'Equipment',
    description: 'A machine with delivery, installation and support.',
    category: 'Equipment and services',
    payload: {
      title: 'Equipment purchase',
      due: '@today+21d',
      description:
        'What it has to do:\nSpace, power and water available:\n\nPlease quote separately:\n- the machine\n- delivery and installation\n- training\n- warranty and yearly service\n- spare parts we should keep',
    },
  },
  {
    id: 'service-quote',
    title: 'Cleaning or maintenance',
    description: 'A regular service, after a visit to the site.',
    category: 'Equipment and services',
    payload: {
      title: 'Service contract',
      due: '@today+21d',
      description:
        'Sites and floor area:\nHow often and at what hours:\n\nPlease visit before you quote. Include a monthly price, what counts as extra work, your insurance and two customers we can call.',
    },
  },
  {
    id: 'software-quote',
    title: 'Software or IT',
    description: 'Licenses, support and what happens at renewal.',
    category: 'Equipment and services',
    payload: {
      title: 'Software licenses',
      due: '@today+14d',
      description:
        'Number of users:\nSystems it has to work with:\n\nPlease quote the price for one year and for three, setup and training, support hours, the renewal price and how we get our data out if we leave.',
    },
  },
  {
    id: 'freight-quote',
    title: 'Freight',
    description: 'A route with weights, sizes and dates.',
    category: 'Equipment and services',
    payload: {
      title: 'Freight quote',
      due: '@today+5d',
      description:
        'From and to:\nPallets or cartons, total weight and size:\nReady to collect on:\n\nPlease quote door to door with the transit time, insurance, customs handling and any fuel surcharge.',
    },
  },
];

export const REQUEST_STARTS: readonly DraftTemplate[] = [
  {
    id: 'running-low',
    title: 'Running low',
    description: 'Stock that will not last until the usual order.',
    category: 'Stock',
    payload: {
      needed: '@today+7d',
      notes: 'Running low.\nLeft on the shelf:\nLasts until about:',
    },
  },
  {
    id: 'out-of-stock',
    title: 'Out of stock',
    description: 'Nothing left and work or sales are waiting.',
    category: 'Stock',
    payload: {
      needed: '@today+2d',
      notes: 'Out of stock.\nWhat is waiting for it:\nA substitute that would do:',
    },
  },
  {
    id: 'promotion-stock',
    title: 'For a promotion or event',
    description: 'Extra stock for a day everyone knows about.',
    category: 'Stock',
    payload: {
      needed: '@today+21d',
      notes: 'For a promotion or event.\nName and dates:\nCan we send back what is left over?',
    },
  },
  {
    id: 'office-supplies',
    title: 'Office supplies',
    description: 'Paper, ink and the rest, by the end of the month.',
    category: 'Workplace',
    payload: {
      needed: '@monthEnd',
      notes: 'Office supplies for {{@month+1m}}. The usual brands are fine.',
    },
  },
  {
    id: 'cleaning-supplies',
    title: 'Kitchen and cleaning',
    description: 'Coffee, soap and cleaning products.',
    category: 'Workplace',
    payload: {
      needed: '@today+7d',
      notes:
        'Kitchen and cleaning supplies. Please pick unscented products where there is a choice.',
    },
  },
  {
    id: 'new-starter',
    title: 'For someone new',
    description: 'What a new colleague needs on the first day.',
    category: 'Workplace',
    payload: {
      needed: '@today+14d',
      notes: 'For a new colleague.\nFirst day:\nTeam and place of work:\nClothing size, if needed:',
    },
  },
  {
    id: 'spare-part',
    title: 'Part for a repair',
    description: 'A machine that is down or about to be.',
    category: 'Repairs and equipment',
    payload: {
      needed: '@today+3d',
      notes: 'Spare part.\nMachine and model:\nPart number:\nIs the machine stopped?',
    },
  },
  {
    id: 'replace-broken',
    title: 'Replace something broken',
    description: 'The same item again, or something better.',
    category: 'Repairs and equipment',
    payload: {
      needed: '@today+10d',
      notes:
        'To replace a broken item.\nWhat happened to it:\nAge of the old one:\nStill under warranty?',
    },
  },
  {
    id: 'new-equipment',
    title: 'New equipment',
    description: 'Something you do not have yet, with the reason for it.',
    category: 'Repairs and equipment',
    payload: {
      needed: '@today+30d',
      notes:
        'New equipment.\nWhat it is for:\nHow we manage without it now:\nA model that would do:',
    },
  },
  {
    id: 'safety-gear',
    title: 'Safety gear',
    description: 'Gloves, helmets and first aid.',
    category: 'Repairs and equipment',
    payload: {
      needed: '@today+7d',
      notes: 'Safety gear. Please keep to the same standard as the items we have.\nSizes:',
    },
  },
];
