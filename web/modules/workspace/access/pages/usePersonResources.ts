import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { collectPages } from '@erp/kit/collectPages';
import { readAssignmentDirectory } from '../lib/assignments';
import type { CompanyAccess, SessionRow } from './PersonPanels';

interface UserRecord {
  readonly id?: string;
  readonly email?: string;
  readonly full_name?: string;
  readonly avatar_url?: string;
  readonly status?: string;
  readonly employee_id?: string | null;
  readonly position?: string | null;
  readonly department_name?: string | null;
}

export async function loadPersonRoles(userId: string, email: string, signal: AbortSignal) {
  const result = await collectPages(
    async (page, size) => {
      const parsed = readAssignmentDirectory(
        await callErpFunction(
          'listRoleAssignments',
          { status: 'all', search: email, page, size },
          signal,
        ),
      );
      return { items: parsed.rows, total: parsed.matched };
    },
    { size: 100 },
  );
  const rows = result.items.filter((row) => row.userId === userId);
  const unique = new Map(rows.map((row) => [row.key, row]));
  return { rows: [...unique.values()], truncated: result.truncated || rows.length !== unique.size };
}

export async function loadPersonSessions(userId: string, email: string, signal: AbortSignal) {
  const result = await collectPages(
    async (page, size) => {
      const parsed = await callErpFunction<{
        readonly items?: readonly SessionRow[] | null;
        readonly matched?: number;
        readonly total?: number;
      }>('listCompanyUserSessions', { status: 'all', search: email, page, size }, signal);
      if (!parsed || !Array.isArray(parsed.items))
        throw new Error('The session list could not be read.');
      const total = parsed.matched ?? parsed.total;
      if (typeof total !== 'number' || !Number.isSafeInteger(total) || total < 0)
        throw new Error('The session count could not be verified.');
      return { items: parsed.items, total };
    },
    { size: 100 },
  );
  const rows = result.items.filter((row) => row.owner_id === userId);
  const unique = new Map(rows.map((row) => [row.id, row]));
  return {
    rows: [...unique.values()],
    truncated: result.truncated || rows.length !== unique.size || rows.some((row) => !row.id),
  };
}

export function usePersonResources(
  userId: string,
  {
    canRoles,
    canSessions,
    canEmployees = false,
  }: {
    readonly canRoles: boolean;
    readonly canSessions: boolean;
    readonly canEmployees?: boolean;
  },
) {
  const user = useReviewResource(userId ? `access:person:${userId}` : null, (signal) =>
    callErpFunction<UserRecord | null>('getUser', { user_id: userId }, signal),
  );
  const email = user.data?.email?.trim() ?? '';
  const linkedEmployeeId = user.data?.employee_id?.trim() ?? '';
  const employee = useReviewResource(
    canEmployees && userId && !linkedEmployeeId ? `access:person:${userId}:employee` : null,
    async (signal) => {
      const page = await listEntities('Employee', {
        size: 1,
        filter: { user_id: userId },
        fields: ['id', 'job_title'],
        signal,
      });
      const row = page.items[0];
      if (!row?.id) return null;
      return {
        id: String(row.id),
        job_title: typeof row['job_title'] === 'string' ? row['job_title'] : '',
      };
    },
  );
  const companies = useReviewResource(
    userId ? `access:person:${userId}:companies` : null,
    (signal) =>
      callErpFunction<{ readonly companies?: readonly CompanyAccess[] | null } | null>(
        'getUserCompanies',
        { user_id: userId },
        signal,
      ),
  );
  const roles = useReviewResource(
    canRoles && email ? `access:person:${userId}:roles` : null,
    (signal) => loadPersonRoles(userId, email, signal),
  );
  const sessions = useReviewResource(
    canSessions && email ? `access:person:${userId}:sessions` : null,
    (signal) => loadPersonSessions(userId, email, signal),
  );
  return { user, email, employee, companies, roles, sessions };
}
