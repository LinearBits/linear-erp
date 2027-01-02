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
    description: 'For one company with up to three users.',
    features: [
      'Core ERP modules (excludes POS)',
      'Up to 3 users',
      'Single company',
      'Community support',
    ],
    ctaLabel: 'Get started',
    ctaAction: 'signup',
  },
  {
    id: 'growth',
    name: 'Growth',
    price: 'Custom',
    period: 'pricing',
    description: 'For growing retailers and wholesalers with multiple locations.',
    features: [
      'Unlimited users (fair use)',
      'Multiple companies',
      'POS terminals',
      'Priority support',
      'Advanced reporting',
    ],
    highlighted: true,
    badge: 'Most popular',
    ctaLabel: 'Contact sales',
    ctaAction: 'contact',
  },
  {
    id: 'enterprise',
    name: 'Enterprise',
    price: 'Custom',
    period: 'annual pricing',
    description:
      'For teams that need dedicated onboarding, service agreements, and custom integrations.',
    features: [
      'Everything in Growth',
      'Single sign-on and advanced security',
      'Custom workflows',
      'Dedicated success manager',
      'On-premises deployment options',
    ],
    ctaLabel: 'Contact sales',
    ctaAction: 'contact',
  },
];

export const PRICING_COMPARISON_ROWS: PricingComparisonRow[] = [
  { label: 'Price', starter: '$5 per month', growth: 'Custom', enterprise: 'Custom' },
  { label: 'Core ERP modules', starter: true, growth: true, enterprise: true },
  { label: 'Users', starter: 'Up to 3', growth: 'Fair use', enterprise: 'Unlimited' },
  { label: 'Multiple companies', starter: false, growth: true, enterprise: true },
  { label: 'POS terminals', starter: false, growth: true, enterprise: true },
  { label: 'Advanced reporting', starter: false, growth: true, enterprise: true },
  {
    label: 'Single sign-on and advanced security',
    starter: false,
    growth: false,
    enterprise: true,
  },
  { label: 'Dedicated success manager', starter: false, growth: false, enterprise: true },
  { label: 'On-premises deployment options', starter: false, growth: false, enterprise: true },
  { label: 'Support', starter: 'Community', growth: 'Priority', enterprise: 'Dedicated SLA' },
];

export const PRICING_FAQ = [
  {
    q: 'How much does Linear ERP cost?',
    a: 'Starter costs $5 per month for one company. Growth and Enterprise pricing depends on your team size, data volume, and number of locations. Contact hello@linearbits.com for a quote.',
  },
  {
    q: 'Which plans include point of sale?',
    a: 'Growth and Enterprise include point of sale (POS). Terminal licensing depends on the number of stores.',
  },
  {
    q: 'How does multi-company pricing work?',
    a: 'Growth and Enterprise support multiple companies. Contact us for a quote based on your company structure.',
  },
  {
    q: 'Can I migrate from another ERP?',
    a: 'Enterprise includes guided onboarding and help migrating inventory, customer records, and your chart of accounts.',
  },
];
