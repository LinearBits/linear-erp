import type { ErpFormPreset } from '@erp/kit/entity';

export const SUPPLIER_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'wholesaler',
    label: 'Wholesaler',
    category: 'Goods',
    description: 'Regular orders, paid in 30 days.',
    values: {
      payment_terms: 'net_30',
      tax_treatment: 'standard',
      description: 'Order days:\nMinimum order:\nDelivery days:',
    },
  },
  {
    id: 'manufacturer-abroad',
    label: 'Factory in another country',
    category: 'Goods',
    description: 'Paid in 60 days. Set the currency they bill in.',
    values: {
      payment_terms: 'net_60',
      tax_treatment: 'exempt',
      description: 'Production time:\nShipping terms and port:\nInspection before shipping:',
    },
  },
  {
    id: 'local-maker',
    label: 'Local maker or farm',
    category: 'Goods',
    description: 'Small batches, paid on delivery.',
    values: {
      payment_terms: 'due_on_receipt',
      tax_treatment: 'not_registered',
      description: 'What they make and in which season:',
    },
  },
  {
    id: 'online-shop',
    label: 'Online shop',
    category: 'Goods',
    description: 'Paid by card when you order.',
    values: {
      payment_terms: 'due_on_receipt',
      tax_treatment: 'standard',
      description: 'Account email:\nReturn period:',
    },
  },
  {
    id: 'utility',
    label: 'Electricity, water or internet',
    category: 'Services',
    description: 'A monthly bill, paid in 15 days.',
    values: {
      payment_terms: 'net_15',
      tax_treatment: 'standard',
      description: 'Contract or meter number:\nEmergency phone:',
    },
  },
  {
    id: 'landlord',
    label: 'Landlord',
    category: 'Services',
    description: 'Rent on the first of the month.',
    values: {
      payment_terms: 'due_on_receipt',
      tax_treatment: 'exempt',
      description: 'Property address:\nLease ends:',
    },
  },
  {
    id: 'freelancer',
    label: 'Freelancer',
    category: 'Services',
    description: 'Paid in 15 days, with no tax on their bills.',
    values: {
      payment_terms: 'net_15',
      tax_treatment: 'not_registered',
      description: 'What they do for us:\nUsual rate:',
    },
  },
  {
    id: 'courier',
    label: 'Courier or freight',
    category: 'Services',
    description: 'One bill for the month, paid in 30 days.',
    values: {
      payment_terms: 'net_30',
      tax_treatment: 'standard',
      description: 'Our account number:\nPickup time:\nClaims contact:',
    },
  },
  {
    id: 'repair-company',
    label: 'Repair or maintenance company',
    category: 'Services',
    description: 'Keep the emergency number at hand.',
    values: {
      payment_terms: 'net_30',
      tax_treatment: 'standard',
      description: 'What they look after:\nEmergency phone:\nResponse time agreed:',
    },
  },
  {
    id: 'government',
    label: 'Government office',
    category: 'Services',
    description: 'Fees and licenses, with no tax added.',
    values: {
      payment_terms: 'due_on_receipt',
      tax_treatment: 'exempt',
      description: 'Our file number:\nOpening hours:',
    },
  },
];

export const SUPPLIER_CONTRACT_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'annual-supply',
    label: 'Yearly supply contract',
    category: 'Goods',
    description: 'Twelve months from today.',
    values: {
      status: 'draft',
      start_date: '@today',
      end_date: '@today+12m',
      description:
        'Goods and prices:\nDelivery time:\nWhat happens when goods are late or faulty:\nHow to renew or end it:',
    },
  },
  {
    id: 'framework',
    label: 'Order as you need, two years',
    category: 'Goods',
    description: 'Prices are fixed now. Each order names the quantity.',
    values: {
      status: 'draft',
      start_date: '@today',
      end_date: '@today+24m',
      description: 'Price list:\nLead time:\nPrice review: every 6 months\nWho may order:',
    },
  },
  {
    id: 'consignment',
    label: 'Pay only for what sells',
    category: 'Goods',
    description: 'The supplier owns the stock until you sell it.',
    values: {
      status: 'draft',
      start_date: '@today',
      end_date: '@today+6m',
      description:
        'Goods held for the supplier:\nHow often we count and report:\nWho pays for loss or damage:',
    },
  },
  {
    id: 'maintenance',
    label: 'Maintenance agreement',
    category: 'Services',
    description: 'Regular visits for a year.',
    values: {
      status: 'draft',
      start_date: '@monthStart+1m',
      end_date: '@monthEnd+12m',
      description:
        'Machines covered:\nVisits each year:\nResponse time in an emergency:\nParts included:',
    },
  },
  {
    id: 'rental',
    label: 'Rental or lease',
    category: 'Services',
    description: 'Three years for a place or a machine.',
    values: {
      status: 'draft',
      start_date: '@monthStart+1m',
      end_date: '@monthEnd+36m',
      description:
        'What we rent:\nMonthly amount and deposit:\nWho pays for repairs:\nNotice to leave:',
    },
  },
  {
    id: 'trial',
    label: 'Trial with a new supplier',
    category: 'Services',
    description: 'Three months to see how they work.',
    values: {
      status: 'draft',
      start_date: '@today',
      end_date: '@today+3m',
      description: 'We decide on:\n- Quality\n- Delivery on time\n- How they handle problems',
    },
  },
];

export const SUPPLIER_PRICE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'single',
    label: 'Price for one',
    category: 'Units',
    description: 'Any quantity, from today.',
    values: { min_quantity: 0, valid_from: '@today' },
  },
  {
    id: 'by-case',
    label: 'Price for a case',
    category: 'Units',
    description: 'Say how many are in the case.',
    values: { unit_of_measure: 'Case', min_quantity: 1, valid_from: '@today' },
  },
  {
    id: 'by-pallet',
    label: 'Price for a pallet',
    category: 'Units',
    description: 'Say how many are on the pallet.',
    values: { unit_of_measure: 'Pallet', min_quantity: 1, valid_from: '@today' },
  },
  {
    id: 'this-month',
    label: 'Special price this month',
    category: 'Dates',
    description: 'Ends by itself on the last day.',
    values: {
      valid_from: '@today',
      valid_to: '@monthEnd',
      notes: 'Special price for {{@month}}. Confirmed by:',
    },
  },
  {
    id: 'next-month',
    label: 'New price from next month',
    category: 'Dates',
    description: 'Takes over from the old price by itself.',
    values: { valid_from: '@monthStart+1m', notes: 'New price list from {{@month+1m}}' },
  },
  {
    id: 'quote-90',
    label: 'Quote, good for 90 days',
    category: 'Dates',
    description: 'Keep the quote number in the notes.',
    values: { valid_from: '@today', valid_to: '@today+90d', notes: 'Quote number:' },
  },
];
