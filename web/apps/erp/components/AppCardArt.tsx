import { BoxesIcon, type LucideIcon } from 'lucide-react';
import './AppCard.css';

// Four columns per sheet, in reading order. Keep the coordinates independent of menu order.
const sheets = {
  core: [
    'dashboard',
    'reports',
    'assistant',
    'sales',
    'pos',
    'returns',
    'price-tags',
    'customers',
    'finance',
    'purchasing',
    'tax',
    'hr',
    'payroll',
    'operations',
    'catalog',
    'inventory',
  ],
  workspace: [
    'workflow',
    'edge-functions',
    'dev-tools',
    'collaboration',
    'access',
    'knowledge',
    'settings',
    'templates',
    'docs',
    'platform-admin',
    'promotions',
    'b2b',
    'tips',
    'subscriptions',
    'commissions',
    'bookings',
  ],
  services: [
    'loyalty',
    'memberships',
    'giftcards',
    'reservations',
    'budgeting',
    'assets',
    'timesheets',
    'scheduling',
    'benefits',
    'performance',
    'training',
    'recruitment',
    'events',
    'support',
    'forecasting',
    'ticketing',
  ],
};

const artByApp = new Map(
  Object.entries(sheets).flatMap(([sheet, ids]) =>
    ids.map(
      (id, cell) =>
        [
          id,
          {
            sheet,
            backgroundPosition: `${((cell % 4) * 100) / 3}% ${(Math.floor(cell / 4) * 100) / 3}%`,
          },
        ] as const,
    ),
  ),
);

const artAliases = new Map([
  ['admin-console', 'platform-admin'],
  ['receiving', 'operations'],
  ['rma', 'templates'],
  ['tickets', 'docs'],
]);

export function AppCardIcon({ icon: Icon }: { readonly icon: LucideIcon }) {
  return <Icon aria-hidden="true" className="erp-app-card__icon" strokeWidth={1.65} />;
}

export function AppCardArt({
  appId,
  moduleId,
  icon: Icon = BoxesIcon,
}: {
  readonly appId: string;
  readonly moduleId?: string | undefined;
  readonly icon?: LucideIcon | undefined;
}) {
  const art = artByApp.get(artAliases.get(appId) ?? appId) ?? artByApp.get(moduleId ?? '');
  return (
    <span className="erp-app-art" data-app-art={appId} aria-hidden="true">
      {art ? (
        <span data-sheet={art.sheet} style={{ backgroundPosition: art.backgroundPosition }} />
      ) : (
        <Icon size={48} strokeWidth={1.5} />
      )}
    </span>
  );
}
