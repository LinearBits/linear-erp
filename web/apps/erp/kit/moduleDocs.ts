import { erpModulePath } from '@erp/erpPaths';

/**
 * Canonical mapping from ERP module id (and optional page subpath) to the
 * documentation entry id under `web/modules/workspace/docs/content/docs/`.
 * `null` hides the contextual Docs button (used for the Docs library itself).
 */
export const MODULE_DOC_IDS: Readonly<Record<string, string | null>> = {
  // Overview
  assistant: 'linear-erp/backend/modules/ai',
  dashboard: 'linear-erp/backend/modules/dashboard',
  reports: 'linear-erp/backend/modules/reports',
  // Sales
  b2b: 'linear-erp/backend/modules/b2b',
  commissions: 'linear-erp/backend/modules/commissions',
  pos: 'linear-erp/backend/modules/pos',
  'price-tags': 'frontend-apps/pricetag-studio',
  promotions: 'linear-erp/backend/modules/promotions',
  returns: 'linear-erp/backend/modules/returns',
  sales: 'linear-erp/backend/modules/sales',
  subscriptions: 'linear-erp/backend/modules/subscriptions',
  tips: 'linear-erp/backend/modules/tips',
  // Customers
  bookings: 'linear-erp/backend/modules/bookings',
  customers: 'linear-erp/backend/modules/customers',
  giftcards: 'linear-erp/backend/modules/giftcards',
  loyalty: 'linear-erp/backend/modules/loyalty',
  memberships: 'linear-erp/backend/modules/memberships',
  reservations: 'linear-erp/backend/modules/reservations',
  // Operations
  catalog: 'linear-erp/backend/modules/catalog',
  events: 'linear-erp/backend/modules/events',
  inventory: 'linear-erp/backend/modules/inventory',
  operations: 'linear-erp/backend/architecture',
  support: 'linear-erp/backend/modules/support',
  // Finance
  assets: 'linear-erp/backend/modules/assets',
  budgeting: 'linear-erp/backend/modules/budgeting',
  finance: 'linear-erp/backend/modules/finance',
  purchasing: 'linear-erp/backend/modules/purchasing',
  tax: 'linear-erp/backend/modules/tax',
  // People
  benefits: 'linear-erp/backend/modules/benefits',
  hr: 'linear-erp/backend/modules/hr',
  payroll: 'linear-erp/backend/modules/payroll',
  performance: 'linear-erp/backend/modules/performance',
  recruitment: 'linear-erp/backend/modules/recruitment',
  scheduling: 'linear-erp/backend/modules/scheduling',
  timesheets: 'linear-erp/backend/modules/timesheets',
  training: 'linear-erp/backend/modules/training',
  // Automation
  'dev-tools': 'frontend-apps/dev-tools-and-docs',
  'edge-functions': 'linear-erp/backend/modules/edge_functions',
  workflow: 'linear-erp/backend/modules/workflow',
  // Workspace
  access: 'linear-erp/backend/modules/auth',
  collaboration: 'linear-erp/backend/modules/collaboration',
  docs: null,
  knowledge: 'linear-erp/backend/modules/knowledge',
  settings: 'linear-erp/backend/modules/system',
  templates: 'linear-erp/backend/modules/templates',
};

/** Optional deeper doc targets for specific sub-pages (`"<moduleId>/<subpath>"`). */
export const PAGE_DOC_IDS: Readonly<Record<string, string>> = {
  'access/api-keys': 'linear-erp/backend/modules/apikeys',
  'access/billing': 'linear-erp/backend/modules/billing',
  'access/integrations': 'linear-erp/backend/modules/system',
  'access/people': 'linear-erp/backend/modules/invitations',
  'access/webhooks': 'linear-erp/backend/modules/webhooks',
  'access/webhook-queue': 'linear-erp/backend/modules/webhooks',
  'access/webhook-logs': 'linear-erp/backend/modules/webhooks',
  'assets/depreciation': 'linear-erp/backend/modules/assets',
  'assets/schedules': 'linear-erp/backend/modules/assets',
  'budgeting/forecast-models': 'linear-erp/backend/modules/forecasting',
  'budgeting/forecast-predictions': 'linear-erp/backend/modules/forecasting',
  'finance/expense-board': 'linear-erp/backend/modules/finance',
  'finance/tax-compliance': 'linear-erp/backend/modules/tax',
  'finance/withholding-tax': 'linear-erp/backend/modules/tax',
  'finance/generate-tax-return': 'linear-erp/backend/modules/tax',
  'inventory/receive': 'linear-erp/backend/modules/receiving',
  'inventory/quick-receive': 'linear-erp/backend/modules/receiving',
  'inventory/warehouse-overview': 'linear-erp/backend/modules/inventory',
  'inventory/matrix': 'linear-erp/backend/modules/inventory',
  'operations/export': 'linear-erp/backend/modules/export',
  'purchasing/suppliers': 'linear-erp/backend/modules/vendors',
  'returns/rma-requests': 'linear-erp/backend/modules/rma',
  'returns/rma-items': 'linear-erp/backend/modules/rma',
  'settings/finance': 'linear-erp/backend/modules/finance',
  'settings/inventory': 'linear-erp/backend/modules/inventory',
  'settings/online-payments': 'linear-erp/backend/modules/finance',
  'settings/pos': 'linear-erp/backend/modules/pos',
  'settings/purchasing': 'linear-erp/backend/modules/purchasing',
  'support/queue': 'linear-erp/backend/modules/tickets',
  'support/comments': 'linear-erp/backend/modules/tickets',
};

/** Resolves the in-ERP documentation reader href for a module screen, or `null` when hidden. */
export function moduleDocsHref(moduleId: string | undefined, screenPath?: string): string | null {
  if (!moduleId) return null;
  if (moduleId === 'docs') return null;

  let docId: string | null | undefined;
  if (screenPath) {
    const prefix = `/erp/${moduleId}/`;
    const sub = screenPath.startsWith(prefix) ? screenPath.slice(prefix.length).split('?')[0] : '';
    if (sub) {
      docId = PAGE_DOC_IDS[`${moduleId}/${sub}`];
    }
  }
  if (docId === undefined) {
    docId = MODULE_DOC_IDS[moduleId];
  }
  if (docId === null) return null;
  return erpModulePath('docs', docId ? `read/${docId}` : undefined);
}
