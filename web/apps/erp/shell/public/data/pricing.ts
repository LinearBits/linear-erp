export interface PricingComparisonRow {
  label: string;
  starter: boolean | string;
  growth: boolean | string;
  enterprise: boolean | string;
}

export interface PricingTier {
  id: string;
  name: string;
  price: string;
  period: string;
  description: string;
  features: string[];
  highlighted?: boolean;
  badge?: string;
  ctaLabel: string;
  ctaAction?: 'signup' | 'contact';
}

export const PRICING_TIERS: PricingTier[] = [
  {
    id: 'starter',
    name: 'Starter',
    price: '$5',
    period: 'per month',
    description: 'Run a single company on the core modules — everything you need to start.',
    features: ['Core ERP modules', 'Up to 3 users', 'Single company', 'Community support'],
    ctaLabel: 'Get started',
    ctaAction: 'signup',
  },
  {
    id: 'growth',
    name: 'Growth',
    price: 'Custom',
    period: 'talk to us',
    description: 'For growing retailers and wholesalers with multiple locations.',
    features: [
      'Unlimited users (fair use)',
      'Multi-company scoping',
      'POS terminals',
      'Priority support',
      'Advanced reporting',
    ],
    highlighted: true,
    badge: 'Most Popular',
    ctaLabel: 'Contact sales',
    ctaAction: 'contact',
  },
  {
    id: 'enterprise',
    name: 'Enterprise',
    price: 'Custom',
    period: 'annual',
    description: 'Dedicated onboarding, SLAs, and custom integrations.',
    features: [
      'Everything in Growth',
      'SSO & advanced security',
      'Custom workflows',
      'Dedicated success manager',
      'On-premise options',
    ],
    ctaLabel: 'Talk to us',
    ctaAction: 'contact',
  },
];

export const PRICING_COMPARISON_ROWS: PricingComparisonRow[] = [
  { label: 'Price', starter: '$5 / mo', growth: 'Custom', enterprise: 'Custom' },
  { label: 'Core ERP modules', starter: true, growth: true, enterprise: true },
  { label: 'Users', starter: 'Up to 3', growth: 'Fair use', enterprise: 'Unlimited' },
  { label: 'Multi-company scoping', starter: false, growth: true, enterprise: true },
  { label: 'POS terminals', starter: false, growth: true, enterprise: true },
  { label: 'Advanced reporting', starter: false, growth: true, enterprise: true },
  { label: 'SSO & advanced security', starter: false, growth: false, enterprise: true },
  { label: 'Dedicated success manager', starter: false, growth: false, enterprise: true },
  { label: 'On-premise options', starter: false, growth: false, enterprise: true },
  { label: 'Support', starter: 'Community', growth: 'Priority', enterprise: 'Dedicated SLA' },
];

export const PRICING_FAQ = [
  {
    q: 'How much does Linear ERP cost?',
    a: 'Starter is $5 a month for a single company with the core modules. Growth and Enterprise are custom-priced to your size, data volume, and number of locations — contact us at support@linearbits.com for a quote.',
  },
  {
    q: 'Is POS included?',
    a: 'POS is available on Growth and Enterprise plans with terminal licensing based on your store count.',
  },
  {
    q: 'How does multi-company pricing work?',
    a: 'Growth and Enterprise plans support company scoping; contact us for a quote aligned to your structure.',
  },
  {
    q: 'Can I migrate from another ERP?',
    a: 'Enterprise plans include guided onboarding and data migration support for inventory, customers, and chart of accounts.',
  },
];
