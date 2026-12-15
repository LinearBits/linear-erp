import { useCallback } from 'react';
import { profileCanAccessModule } from '@linearbits/shared/permissions';
import { useFeatureFlag } from '@/platform/config/useSiteConfigFeatures';
import { useAuth } from '@/platform/session/authContext';
import {
  fetchErpWorkspaces,
  type ErpWorkspaceSummary,
  type ErpWorkspacesResponse,
} from '@erp/platform/bridgeApi';
import { connectErpWorkspace, type ErpWorkspaceSelection } from '@erp-platform/api/session';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';
import { useErpSession } from './useErpSession';

/** The signed-in Pad account's id, or null for guests and signed-out visitors. */
export function usePadAccountId(): { readonly id: string | null; readonly loading: boolean } {
  const auth = useAuth();
  return { id: auth.isAnonymous ? null : auth.userId, loading: auth.loading };
}

/** ERP workspaces this Pad account can open, and the action that opens one. */
export function useErpWorkspaces({
  background = false,
} = {}): ErpResource<ErpWorkspacesResponse> & {
  readonly open: (selection: ErpWorkspaceSelection) => void;
} {
  const auth = useAuth();
  const runtimeMounted = useFeatureFlag('erp');
  const accountId = auth.isAnonymous ? null : auth.userId;
  const profile = auth.profile;
  const canDiscover =
    runtimeMounted &&
    !auth.impersonating &&
    Boolean(profile?.email?.trim()) &&
    (Boolean(profile?.email_verified_at) || profileCanAccessModule(profile, 'erp-platform'));
  const resource = useErpResource(
    accountId && (!background || canDiscover) ? `pad:workspaces:${accountId}` : null,
    fetchErpWorkspaces,
    {
      unscoped: true,
    },
  );
  const open = useCallback(
    (selection: ErpWorkspaceSelection) => {
      if (accountId) connectErpWorkspace(selection, accountId);
    },
    [accountId],
  );
  return { ...resource, open };
}

/** The open workspace as LinearBits lists it: its name, and the account's role and companies there. */
export function useErpCurrentWorkspace(): ErpWorkspaceSummary | undefined {
  const session = useErpSession();
  const { data } = useErpWorkspaces({ background: true });
  const tenantId = session.status === 'ready' ? session.selection.tenantId : null;
  return tenantId ? data?.workspaces.find((w) => w.tenantId === tenantId) : undefined;
}
