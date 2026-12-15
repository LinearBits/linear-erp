import { ERP_LAUNCH_PARAMS } from '@erp/erpPaths';
import {
  isPersonalModePreferred,
  readStoredSelection,
  type ErpWorkspaceSelection,
} from '@erp-platform/api/session';
import { openableSelection, type ErpWorkspaceSummary } from './bridgeApi';

/**
 * Which workspace to open automatically: deep link first; otherwise, unless the
 * user switched into Personal Mode, the remembered one or the primary/first
 * workspace they belong to. Returns null to open Personal/Platform Mode directly.
 */
export function pickInitialWorkspace(
  workspaces: readonly ErpWorkspaceSummary[],
  padUserId: string,
  search: string = window.location.search,
): ErpWorkspaceSelection | null {
  const params = new URLSearchParams(search);
  const linked = params.get(ERP_LAUNCH_PARAMS.tenant);
  const linkedWorkspace = linked ? workspaces.find((w) => w.tenantId === linked) : undefined;
  if (linkedWorkspace) {
    return openableSelection(linkedWorkspace, params.get(ERP_LAUNCH_PARAMS.company));
  }
  if (isPersonalModePreferred(padUserId)) return null;
  const stored = readStoredSelection(padUserId);
  const remembered = stored && workspaces.find((w) => w.tenantId === stored.tenantId);
  if (stored && remembered) return openableSelection(remembered, stored.companyId);
  const primary = workspaces[0];
  return primary ? openableSelection(primary, primary.defaultCompanyId) : null;
}
