/**
 * Canonical ERP URLs on the app router. Every link resolves directly
 * against `/` — no nested `<BrowserRouter basename="/erp">` required.
 */
export const ERP_PATHS = {
  home: '/erp',
  workspace: '/erp/workspace',
  apps: '/erp/apps',
  workspaces: '/erp/workspaces',
  gettingStarted: '/erp/settings/getting-started',
  publicSite: '/erp/site',
  publicProduct: '/erp/product',
  publicFeatures: '/erp/features',
  publicPricing: '/erp/pricing',
  onboarding: '/erp/onboarding',
  acceptInvite: '/erp/accept-invite',
  customerSignup: '/erp/customer-signup',
  posTerminal: '/erp/pos/terminal',
  posCustomerScreen: '/erp/pos/customer-screen',
} as const;

/** Canonical `/erp/<module>` or `/erp/<module>/<sub>` path. */
export function erpModulePath(moduleId: string, sub?: string): string {
  const tail = sub?.replace(/^\/+|\/+$/g, '');
  return tail ? `/erp/${moduleId}/${tail}` : `/erp/${moduleId}`;
}

/** Strips the `/erp` prefix for nested `<Route>` patterns inside `<Route path="/erp/*">`. */
export function erpRelativePath(path: string): string {
  if (path === '/erp' || path === '/erp/') return '';
  if (path.startsWith('/erp/')) return path.slice('/erp/'.length);
  return path.replace(/^\/+/, '');
}

/** Query keys the Pad side uses to deep-link a workspace (`/erp?tenant=…&company=…`). */
export const ERP_LAUNCH_PARAMS = { tenant: 'tenant', company: 'company' } as const;

/** A link to a record of another company of the workspace: following it opens that company. */
export function erpPathInCompany(path: string, tenantId: string, companyId: string): string {
  const params = new URLSearchParams({
    [ERP_LAUNCH_PARAMS.tenant]: tenantId,
    [ERP_LAUNCH_PARAMS.company]: companyId,
  });
  return `${path}${path.includes('?') ? '&' : '?'}${params.toString()}`;
}
