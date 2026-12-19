import { ERP_LAUNCH_PARAMS } from '@erp/erpPaths';
import { readStoredSelection, type ErpWorkspaceSelection } from '@erp-platform/api/session';
import { openableSelection, type ErpWorkspaceSummary } from './bridgeApi';
import { extractWorkspaceSubdomain } from './workspaceSubdomain';

/**
 * Which workspace to open automatically:
 * 1. explicit `?tenant=` deep link;
 * 2. live wildcard subdomain (`<slug>.<baseDomain>` or `<slug>.localhost`);
 * 3. remembered workspace for this account;
 * 4. primary/first workspace the account belongs to.
 * Returns null when the account has no company workspace yet.
 */
export function pickInitialWorkspace(
  workspaces: readonly ErpWorkspaceSummary[],
  padUserId: string,
  search: string = window.location.search,
  hostname: string = window.location.hostname,
  baseDomain?: string,
): ErpWorkspaceSelection | null {
  const params = new URLSearchParams(search);
  const linked = params.get(ERP_LAUNCH_PARAMS.tenant);
  const linkedWorkspace = linked ? workspaces.find((w) => w.tenantId === linked) : undefined;
  if (linkedWorkspace) {
    return openableSelection(linkedWorkspace, params.get(ERP_LAUNCH_PARAMS.company));
  }
  const subdomain = extractWorkspaceSubdomain(hostname, baseDomain);
  if (subdomain) {
    for (const workspace of workspaces) {
      const matchedCompany = workspace.companies.find(
        (c) => typeof c.host === 'string' && c.host.trim().toLowerCase() === subdomain,
      );
      if (matchedCompany) {
        return openableSelection(workspace, matchedCompany.id);
      }
    }
    const matchedByHost = workspaces.find(
      (w) => typeof w.host === 'string' && w.host.trim().toLowerCase() === subdomain,
    );
    if (matchedByHost) {
      return openableSelection(matchedByHost, matchedByHost.defaultCompanyId);
    }
  }
  const stored = readStoredSelection(padUserId);
  const remembered = stored && workspaces.find((w) => w.tenantId === stored.tenantId);
  if (stored && remembered) return openableSelection(remembered, stored.companyId);
  const primary = workspaces[0];
  return primary ? openableSelection(primary, primary.defaultCompanyId) : null;
}
