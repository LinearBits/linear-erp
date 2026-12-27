import { DASHBOARD_SHORTCUTS } from './dashboardWidgets';
import type { DashboardWidgetId } from './dashboardLayout';

/** Who is looking: their permissions, the modules that are on, and their advisor checks. */
export interface WidgetViewer {
  readonly can: (permission: string) => boolean;
  readonly on: (backendModules: readonly string[]) => boolean;
  /** At least one advisor check is open to them. */
  readonly hasChecks: boolean;
}

interface WidgetNeed {
  readonly permission: string;
  /** What the permission lets a person see, as in "Your role cannot see sales." */
  readonly sees: string;
  readonly module?: { readonly codes: readonly string[]; readonly name: string } | undefined;
}

const SALES: WidgetNeed = { permission: 'sales:view', sees: 'sales' };

const WIDGET_NEEDS: Readonly<Partial<Record<DashboardWidgetId, WidgetNeed>>> = {
  revenue: SALES,
  'sales-count': SALES,
  'best-sellers': SALES,
  tenders: SALES,
  'latest-sales': SALES,
  'low-stock': {
    permission: 'stocklevel:view',
    sees: 'stock levels',
    module: { codes: ['inventory'], name: 'Inventory' },
  },
  receivables: {
    permission: 'reports:view',
    sees: 'financial reports',
    module: { codes: ['accounting'], name: 'Accounting' },
  },
};

/** Why a widget stays empty for this viewer, as a sentence; null when they can see it. */
export function widgetBlock(id: DashboardWidgetId, viewer: WidgetViewer): string | null {
  if (id === 'attention') {
    return viewer.hasChecks ? null : 'None of the advisor checks is open to your role.';
  }
  if (id === 'shortcuts') {
    const some = DASHBOARD_SHORTCUTS.some(
      (link) => viewer.on(link.backendModules) && viewer.can(link.permission),
    );
    return some ? null : 'None of the pages it links to is open to your role.';
  }
  const need = WIDGET_NEEDS[id];
  if (!need) return null;
  if (need.module && !viewer.on(need.module.codes)) return `${need.module.name} is off.`;
  return viewer.can(need.permission) ? null : `Your role cannot see ${need.sees}.`;
}
