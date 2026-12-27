import type { ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

export const PRICE_LIST_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'retail',
    label: 'Standard retail',
    category: 'Everyday',
    description: 'The usual shop prices, with no end date.',
    values: { name: 'Standard retail', approval_status: 'approved', is_active: true },
  },
  {
    id: 'wholesale',
    label: 'Wholesale',
    category: 'Everyday',
    description:
      'Prices for shops and resellers. Starts as a draft, so the till ignores it until you add prices and approve it.',
    values: { name: 'Wholesale', approval_status: 'draft', is_active: true },
  },
  {
    id: 'staff',
    label: 'Staff prices',
    category: 'Everyday',
    description:
      'What employees pay. Starts as a draft, so the till ignores it until you add prices and approve it.',
    values: { name: 'Staff prices', approval_status: 'draft', is_active: true },
  },
  {
    id: 'season-sale',
    label: 'Sale for 30 days',
    category: 'Limited time',
    description: 'Starts today and ends by itself after 30 days.',
    values: {
      name: 'Sale {{@month}}',
      effective_from: '@today',
      effective_to: '@today+30d',
      approval_status: 'draft',
      is_active: true,
    },
  },
  {
    id: 'next-quarter',
    label: 'New prices from next quarter',
    category: 'Limited time',
    description: 'Get the new prices ready now. They start on the first day of next quarter.',
    values: {
      name: 'Prices {{@quarter+3m}}',
      effective_from: '@quarterStart+3m',
      approval_status: 'draft',
      is_active: true,
    },
  },
  {
    id: 'next-year',
    label: 'Next year’s prices',
    category: 'Limited time',
    description: 'Valid from January to December of next year.',
    values: {
      name: 'Prices {{@year+1y}}',
      effective_from: '@yearStart+1y',
      effective_to: '@yearEnd+1y',
      approval_status: 'draft',
      is_active: true,
    },
  },
];

export const PRICE_LIST_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'wholesale',
    label: 'Wholesale',
    description:
      'Prices for shops and resellers. Starts as a draft, so the till ignores it until you add prices and approve it.',
    payload: { name: 'Wholesale', approval_status: 'draft', is_active: true },
  },
  {
    id: 'staff',
    label: 'Staff prices',
    description:
      'What employees pay. Starts as a draft, so the till ignores it until you add prices and approve it.',
    payload: { name: 'Staff prices', approval_status: 'draft', is_active: true },
  },
  {
    id: 'online',
    label: 'Online store',
    description:
      'Prices for orders placed online. Starts as a draft, so the till ignores it until you add prices and approve it.',
    payload: { name: 'Online store', approval_status: 'draft', is_active: true },
  },
  {
    id: 'contract',
    label: 'Contract customers',
    description:
      'Agreed prices for customers with a contract. Starts as a draft, so the till ignores it until you add prices and approve it.',
    payload: { name: 'Contract customers', approval_status: 'draft', is_active: true },
  },
];

export const COUPON_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'welcome-10',
    label: 'Welcome, 10% off',
    category: 'New customers',
    description: 'WELCOME10: 10% off, once per customer.',
    values: {
      code: 'WELCOME10',
      name: 'Welcome 10% off',
      discount_type: 'percentage',
      discount_value: 10,
      max_uses_per_customer: 1,
      status: 'active',
    },
  },
  {
    id: 'newsletter',
    label: 'Newsletter sign-up, 10% off',
    category: 'New customers',
    description: 'NEWS10: a thank-you for joining your list, once per customer, for 90 days.',
    values: {
      code: 'NEWS10',
      name: 'Newsletter sign-up',
      discount_type: 'percentage',
      discount_value: 10,
      max_uses_per_customer: 1,
      valid_from: '@today',
      valid_to: '@today+90d',
      status: 'active',
    },
  },
  {
    id: 'flat-50-off-500',
    label: '50 off orders over 500',
    category: 'Bigger baskets',
    description: 'SAVE50: a fixed amount off, only when the basket reaches 500.',
    values: {
      code: 'SAVE50',
      name: '50 off orders over 500',
      discount_type: 'fixed_amount',
      discount_value: 50,
      min_order_amount: 500,
      status: 'active',
    },
  },
  {
    id: 'weekend-20',
    label: 'Weekend, 20% off',
    category: 'Limited time',
    description: 'WEEKEND20: 20% off for the next three days.',
    values: {
      code: 'WEEKEND20',
      name: 'Weekend 20% off',
      discount_type: 'percentage',
      discount_value: 20,
      valid_from: '@today',
      valid_to: '@today+2d',
      status: 'active',
    },
  },
  {
    id: 'flash-100',
    label: 'Flash sale, first 100 orders',
    category: 'Limited time',
    description: 'FLASH25: 25% off for two days or 100 uses, whichever comes first.',
    values: {
      code: 'FLASH25',
      name: 'Flash sale 25% off',
      discount_type: 'percentage',
      discount_value: 25,
      valid_from: '@today',
      valid_to: '@today+1d',
      max_uses: 100,
      max_uses_per_customer: 1,
      status: 'active',
    },
  },
  {
    id: 'win-back',
    label: 'Win back a quiet customer, 15% off',
    category: 'Loyal customers',
    description: 'COMEBACK15: 15% off for 30 days, once per customer.',
    values: {
      code: 'COMEBACK15',
      name: 'We miss you 15% off',
      discount_type: 'percentage',
      discount_value: 15,
      valid_from: '@today',
      valid_to: '@today+30d',
      max_uses_per_customer: 1,
      status: 'active',
    },
  },
  {
    id: 'apology',
    label: 'Sorry for the trouble, single use',
    category: 'Loyal customers',
    description: 'One use, for 60 days. Give it its own code and choose the amount.',
    values: {
      name: 'Apology for a problem',
      discount_type: 'fixed_amount',
      valid_from: '@today',
      valid_to: '@today+60d',
      max_uses: 1,
      status: 'active',
    },
  },
  {
    id: 'partner',
    label: 'Partner or influencer code',
    category: 'Loyal customers',
    description: 'Not limited per person, so you can count the orders each partner sends.',
    values: {
      name: 'Partner code',
      discount_type: 'percentage',
      discount_value: 10,
      valid_from: '@today',
      valid_to: '@today+6m',
      status: 'active',
    },
  },
];

export const CUSTOMER_GROUP_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'wholesale-15',
    label: 'Wholesale, 15% off',
    category: 'Business',
    description: 'Shops and resellers that buy in quantity.',
    values: {
      name: 'Wholesale',
      discount_percentage: 15,
      is_active: true,
      description: 'Shops and resellers that buy in quantity.',
    },
  },
  {
    id: 'trade-10',
    label: 'Trade, 10% off',
    category: 'Business',
    description: 'Builders, decorators and other professionals who buy for their jobs.',
    values: {
      name: 'Trade',
      discount_percentage: 10,
      is_active: true,
      description: 'Professionals who buy for their own jobs.',
    },
  },
  {
    id: 'nonprofit-10',
    label: 'Schools and charities, 10% off',
    category: 'Business',
    description: 'Ask for proof once and note it on the customer.',
    values: {
      name: 'Schools and charities',
      discount_percentage: 10,
      is_active: true,
      description: 'Schools, charities and other nonprofit buyers.',
    },
  },
  {
    id: 'staff-20',
    label: 'Staff, 20% off',
    category: 'People',
    description: 'Employees buying for themselves.',
    values: {
      name: 'Staff',
      discount_percentage: 20,
      is_active: true,
      description: 'Employees buying for themselves.',
    },
  },
  {
    id: 'students-10',
    label: 'Students and seniors, 10% off',
    category: 'People',
    description: 'Ask for a card at the till.',
    values: {
      name: 'Students and seniors',
      discount_percentage: 10,
      is_active: true,
      description: 'Students and seniors.',
    },
  },
  {
    id: 'neighbors-5',
    label: 'Neighbors, 5% off',
    category: 'People',
    description: 'People who live or work nearby.',
    values: {
      name: 'Neighbors',
      discount_percentage: 5,
      is_active: true,
      description: 'People who live or work nearby.',
    },
  },
];

export const CUSTOMER_GROUP_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'wholesale',
    label: 'Wholesale',
    description: 'Shops and resellers. No discount until you set one.',
    payload: {
      name: 'Wholesale',
      discount_percentage: 0,
      is_active: true,
      description: 'Shops and resellers that buy in quantity.',
    },
  },
  {
    id: 'trade',
    label: 'Trade',
    description: 'Professionals who buy for their jobs. No discount until you set one.',
    payload: {
      name: 'Trade',
      discount_percentage: 0,
      is_active: true,
      description: 'Professionals who buy for their own jobs.',
    },
  },
  {
    id: 'staff',
    label: 'Staff',
    description: 'Employees buying for themselves. No discount until you set one.',
    payload: {
      name: 'Staff',
      discount_percentage: 0,
      is_active: true,
      description: 'Employees buying for themselves.',
    },
  },
  {
    id: 'schools-charities',
    label: 'Schools and charities',
    description: 'Nonprofit buyers. No discount until you set one.',
    payload: {
      name: 'Schools and charities',
      discount_percentage: 0,
      is_active: true,
      description: 'Schools, charities and other nonprofit buyers.',
    },
  },
];

export const CUSTOMER_SEGMENT_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'event-guests',
    label: 'Guests of one event',
    category: 'By hand',
    description: 'People you met at an event or fair.',
    values: {
      name: 'Event guests {{@month}}',
      code: 'EVENT_GUESTS',
      status: 'active',
      description: 'People we met at the event. Added by hand.',
    },
  },
  {
    id: 'tasting-panel',
    label: 'Product testers',
    category: 'By hand',
    description: 'Regulars who agreed to try new things and tell you what they think.',
    values: {
      name: 'Product testers',
      code: 'TESTERS',
      status: 'active',
      description: 'Regular customers who try new products and give feedback.',
    },
  },
  {
    id: 'season-buyers',
    label: 'Holiday season buyers',
    category: 'By rules',
    description: 'Bought in the busy season. Add the dates as rules after you save.',
    values: {
      name: 'Holiday buyers {{@year}}',
      code: 'HOLIDAY_BUYERS',
      status: 'active',
      description: 'Bought during the holiday season.',
    },
  },
  {
    id: 'at-risk',
    label: 'Slowing down',
    category: 'By rules',
    description: 'Used to buy often and now buy less. Add the rules after you save.',
    values: {
      name: 'Slowing down',
      code: 'SLOWING_DOWN',
      status: 'active',
      description: 'Bought often before and less in the last three months.',
    },
  },
];

export const CUSTOMER_SEGMENT_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'big-spenders',
    label: 'Big spenders',
    description: 'Open it after adding and set the rule: spent more than an amount you choose.',
    matchField: 'code',
    payload: {
      name: 'Big spenders',
      code: 'BIG_SPENDERS',
      status: 'active',
      description: 'Customers who spent the most with us.',
    },
  },
  {
    id: 'new-customers',
    label: 'New customers',
    description: 'Set the rule: first bought in the last 30 days.',
    matchField: 'code',
    payload: {
      name: 'New customers',
      code: 'NEW_CUSTOMERS',
      status: 'active',
      description: 'First bought in the last 30 days.',
    },
  },
  {
    id: 'frequent-buyers',
    label: 'Frequent buyers',
    description: 'Set the rule: number of orders above a number you choose.',
    matchField: 'code',
    payload: {
      name: 'Frequent buyers',
      code: 'FREQUENT_BUYERS',
      status: 'active',
      description: 'Customers who come back often.',
    },
  },
  {
    id: 'lapsed',
    label: 'Not seen for a while',
    description: 'Set the rule: last bought more than 90 days ago.',
    matchField: 'code',
    payload: {
      name: 'Not seen for a while',
      code: 'LAPSED',
      status: 'active',
      description: 'Last bought more than 90 days ago.',
    },
  },
  {
    id: 'one-time',
    label: 'Bought once',
    description: 'Set the rule: exactly one order.',
    matchField: 'code',
    payload: {
      name: 'Bought once',
      code: 'BOUGHT_ONCE',
      status: 'active',
      description: 'Placed one order and has not come back yet.',
    },
  },
];
