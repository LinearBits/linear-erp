import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { readAssignmentDirectory } from '../lib/assignments';
import type { CompanyAccess, SessionRow } from './PersonPanels';

interface UserRecord {
  readonly id?: string;
  readonly email?: string;
  readonly full_name?: string;
  readonly avatar_url?: string;
  readonly status?: string;
}

export function usePersonResources(
  userId: string,
  { canRoles, canSessions }: { readonly canRoles: boolean; readonly canSessions: boolean },
) {
  const user = useErpResource(userId ? `access:person:${userId}` : null, (signal) =>
    callErpFunction<UserRecord | null>('getUser', { user_id: userId }, signal),
  );
  const email = user.data?.email?.trim() ?? '';
  const companies = useErpResource(userId ? `access:person:${userId}:companies` : null, (signal) =>
    callErpFunction<{ readonly companies?: readonly CompanyAccess[] | null } | null>(
      'getUserCompanies',
      { user_id: userId },
      signal,
    ),
  );
  const roles = useErpResource(
    canRoles && email ? `access:person:${userId}:roles` : null,
    async (signal) =>
      readAssignmentDirectory(
        await callErpFunction(
          'listRoleAssignments',
          { status: 'all', search: email, page: 1, size: 100 },
          signal,
        ),
      ).rows.filter((r) => r.userId === userId),
  );
  const sessions = useErpResource(
    canSessions && email ? `access:person:${userId}:sessions` : null,
    async (signal) => {
      const result = await callErpFunction<{
        readonly items?: readonly SessionRow[] | null;
      } | null>(
        'listCompanyUserSessions',
        { status: 'all', search: email, page: 1, size: 100 },
        signal,
      );
      return (result?.items ?? []).filter((s) => s.owner_id === userId);
    },
  );
  return { user, email, companies, roles, sessions };
}
