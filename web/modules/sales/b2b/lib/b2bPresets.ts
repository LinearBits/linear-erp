import type { ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

export const B2B_CONTRACT_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'one-year-supply',
    label: 'Supply agreement, one year',
    category: 'Fixed period',
    description: 'Starts today and runs for 12 months.',
    values: {
      start_date: '@today',
      end_date: '@today+12m',
      description:
        'Goods covered:\nOrdering: written orders by email or in the portal\nDelivery:\nPayment:\nPrice changes:\nHow either side can end it:',
    },
  },
  {
    id: 'calendar-year',
    label: 'Calendar-year agreement',
    category: 'Fixed period',
    description: 'January to December of next year, so all contracts renew together.',
    values: {
      start_date: '@yearStart+1y',
      end_date: '@yearEnd+1y',
      description:
        'Agreement for {{@year+1y}}.\nExpected yearly volume:\nPrices held until:\nReview meeting: each quarter',
    },
  },
  {
    id: 'trial-90',
    label: 'Trial, 90 days',
    category: 'Fixed period',
    description: 'A short first contract to see if it works for both sides.',
    values: {
      start_date: '@today',
      end_date: '@today+90d',
      description:
        'Trial period. No minimum volume.\nWhat we will check at the end:\n- Order accuracy\n- Delivery on time\n- Payment on time',
    },
  },
  {
    id: 'framework',
    label: 'Framework agreement, orders as needed',
    category: 'Ongoing',
    description: 'Prices and terms are agreed now, and each order calls on them. Two years.',
    values: {
      start_date: '@today',
      end_date: '@today+24m',
      description:
        'Framework agreement. Each order names the goods, quantity and delivery date.\nWho may place orders:\nLead time:\nPrice review: every 6 months',
    },
  },
  {
    id: 'open-ended',
    label: 'Open agreement, no end date',
    category: 'Ongoing',
    description: 'Runs until one side ends it.',
    values: {
      start_date: '@today',
      description:
        'Runs until ended in writing.\nNotice to end it:\nGoods or services covered:\nPayment:',
    },
  },
];

export const B2B_TIER_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'bronze-5',
    label: 'Bronze, 5% off',
    category: 'Volume levels',
    description: 'For new accounts.',
    values: {
      tier_code: 'BRONZE',
      name: 'Bronze',
      discount_percent: 5,
      status: 'active',
      description: 'New trade accounts.',
    },
  },
  {
    id: 'silver-10',
    label: 'Silver, 10% off',
    category: 'Volume levels',
    description: 'For regular accounts.',
    values: {
      tier_code: 'SILVER',
      name: 'Silver',
      discount_percent: 10,
      status: 'active',
      description: 'Regular accounts with steady orders.',
    },
  },
  {
    id: 'gold-15',
    label: 'Gold, 15% off',
    category: 'Volume levels',
    description: 'For your largest accounts.',
    values: {
      tier_code: 'GOLD',
      name: 'Gold',
      discount_percent: 15,
      status: 'active',
      description: 'Largest accounts, reviewed every year.',
    },
  },
  {
    id: 'distributor-25',
    label: 'Distributor, 25% off',
    category: 'Partners',
    description: 'Buys to sell on. Set the minimum order as well.',
    values: {
      tier_code: 'DISTRIBUTOR',
      name: 'Distributor',
      discount_percent: 25,
      status: 'active',
      description: 'Buys to sell on in an agreed area.',
    },
  },
  {
    id: 'franchise',
    label: 'Franchise branch',
    category: 'Partners',
    description:
      'Your own brand run by someone else. Set the discount from the franchise contract.',
    values: {
      tier_code: 'FRANCHISE',
      name: 'Franchise branch',
      status: 'active',
      description: 'Branches run under our brand. Terms come from the franchise contract.',
    },
  },
];

export const B2B_TIER_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'bronze',
    label: 'Bronze',
    description: 'Off until you set its discount and switch it to active.',
    matchField: 'tier_code',
    payload: {
      tier_code: 'BRONZE',
      name: 'Bronze',
      discount_percent: 0,
      status: 'inactive',
      description: 'New trade accounts.',
    },
  },
  {
    id: 'silver',
    label: 'Silver',
    description: 'Off until you set its discount and switch it to active.',
    matchField: 'tier_code',
    payload: {
      tier_code: 'SILVER',
      name: 'Silver',
      discount_percent: 0,
      status: 'inactive',
      description: 'Regular accounts with steady orders.',
    },
  },
  {
    id: 'gold',
    label: 'Gold',
    description: 'Off until you set its discount and switch it to active.',
    matchField: 'tier_code',
    payload: {
      tier_code: 'GOLD',
      name: 'Gold',
      discount_percent: 0,
      status: 'inactive',
      description: 'Largest accounts, reviewed every year.',
    },
  },
  {
    id: 'distributor',
    label: 'Distributor',
    description: 'Off until you set its discount and switch it to active.',
    matchField: 'tier_code',
    payload: {
      tier_code: 'DISTRIBUTOR',
      name: 'Distributor',
      discount_percent: 0,
      status: 'inactive',
      description: 'Buys to sell on in an agreed area.',
    },
  },
];
