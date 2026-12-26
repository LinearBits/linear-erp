import { ShieldCheckIcon } from 'lucide-react';
import { Chip, chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { heldRoleName } from '@erp/kit/roleAccess';
import { useErpCan } from '@erp/hooks/useErpSession';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { SeeAll } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';

interface AccessSummary {
  readonly user_id: string;
  readonly roles?:
    | readonly { readonly type?: string; readonly name?: string; readonly branches?: number }[]
    | null;
}

/**
 * What the employee's login may do in this company: every role it holds, with
 * the way to add one or change them. Shown to who may read roles.
 */
export function EmployeeRolesPanel({
  userId,
  name,
}: {
  readonly userId: string;
  readonly name: string;
}) {
  const can = useErpCan();
  const visible = can('user_roles:view');
  const summary = useErpResource(
    visible && userId ? `access:people:roles:${userId}` : null,
    async (signal) => {
      const page = await callErpFunction<{
        readonly items?: readonly AccessSummary[] | null;
      } | null>('listUserAccessSummaries', { user_ids: [userId] }, signal);
      return page?.items?.find((item) => item.user_id === userId)?.roles ?? [];
    },
  );
  if (!visible) return null;
  const names = [
    ...new Set(
      (summary.data ?? [])
        .map((r) => heldRoleName(r.type ?? '', r.name ?? '', r.branches))
        .filter(Boolean),
    ),
  ];
  return (
    <ErpSection
      title="Roles"
      icon={ShieldCheckIcon}
      description={`What ${name} may open and do. Several roles add up.`}
      padded
      actions={
        userId && can('access_control:manage') ? (
          <SeeAll to={erpModulePath('access', `person/${encodeURIComponent(userId)}`)}>
            Add or change roles
          </SeeAll>
        ) : undefined
      }
    >
      {!userId ? (
        <p className={cn(chromeText.sm, 'text-ink3')}>
          No login yet. Link one to give them a role.
        </p>
      ) : summary.error ? (
        <LoadFailed
          bare
          title="Their roles could not load"
          error={summary.error}
          onRetry={summary.reload}
        />
      ) : !summary.data ? (
        <div role="status" aria-label="Loading their roles">
          <Skeleton className="h-6 w-48" />
        </div>
      ) : names.length === 0 ? (
        <p className={cn(chromeText.sm, 'text-ink3')}>No role in this company.</p>
      ) : (
        <ul aria-label="Roles" className="m-0 flex list-none flex-wrap gap-1.5 p-0">
          {names.map((role) => (
            <li key={role}>
              <Chip tone="accent" icon={null}>
                {role}
              </Chip>
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  );
}
