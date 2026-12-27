import type { ErpFormPreset } from '@erp/kit/entity';

export const LOYALTY_PROGRAM_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'back-1',
    label: 'Gives 1% back',
    category: 'Points',
    description: 'One point for each 1 spent, and 100 points are worth 1. Starts as a draft.',
    values: {
      name: 'Points club',
      points_per_unit: 1,
      redemption_rate: 0.01,
      welcome_points: 0,
      status: 'draft',
    },
  },
  {
    id: 'back-2',
    label: 'Gives 2% back',
    category: 'Points',
    description: 'One point for each 1 spent, and 50 points are worth 1. Starts as a draft.',
    values: {
      name: 'Points club',
      points_per_unit: 1,
      redemption_rate: 0.02,
      welcome_points: 0,
      status: 'draft',
    },
  },
  {
    id: 'back-5',
    label: 'Gives 5% back',
    category: 'Points',
    description: 'For high margins, such as coffee or beauty. Starts as a draft.',
    values: {
      name: 'Regulars club',
      points_per_unit: 1,
      redemption_rate: 0.05,
      welcome_points: 0,
      status: 'draft',
    },
  },
  {
    id: 'big-numbers',
    label: 'Large point totals, 1% back',
    category: 'Points',
    description: 'Ten points for each 1 spent, so totals grow fast. 1,000 points are worth 1.',
    values: {
      name: 'Star points',
      points_per_unit: 10,
      redemption_rate: 0.001,
      welcome_points: 0,
      status: 'draft',
    },
  },
  {
    id: 'welcome-gift',
    label: 'Gives 1% back and a welcome gift',
    category: 'With a gift',
    description: 'New customers start with 100 points, worth 1. Starts as a draft.',
    values: {
      name: 'Welcome club',
      points_per_unit: 1,
      redemption_rate: 0.01,
      welcome_points: 100,
      status: 'draft',
    },
  },
];

export const LOYALTY_REWARD_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'free-drink',
    label: 'Free drink, 100 points',
    category: 'Small treats',
    description: 'Easy to reach, so people come back soon.',
    values: {
      name: 'Free drink',
      points_cost: 100,
      description: 'Any regular size drink. One per visit.',
    },
  },
  {
    id: 'free-delivery',
    label: 'Free delivery, 150 points',
    category: 'Small treats',
    description: 'For one order.',
    values: { name: 'Free delivery', points_cost: 150, description: 'Free delivery on one order.' },
  },
  {
    id: 'birthday',
    label: 'Birthday gift, no points',
    category: 'Small treats',
    description: 'A gift in the birthday month.',
    values: {
      name: 'Birthday gift',
      points_cost: 0,
      description: 'A small gift in their birthday month. Ask for the date when they join.',
    },
  },
  {
    id: 'tote-bag',
    label: 'Branded gift, 500 points',
    category: 'Larger rewards',
    description: 'A tote bag, a mug or a T-shirt.',
    values: { name: 'Tote bag', points_cost: 500, description: 'While stock lasts.' },
  },
  {
    id: 'private-event',
    label: 'Seat at a private evening, 1,000 points',
    category: 'Larger rewards',
    description: 'A tasting or a preview. Ends in 60 days.',
    values: {
      name: 'Private evening',
      points_cost: 1000,
      expires_at: '@today+60dT23:59',
      description: 'One seat. We confirm the date by email.',
    },
  },
];
