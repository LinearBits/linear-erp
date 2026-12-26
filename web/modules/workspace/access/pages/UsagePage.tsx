import { useMemo } from 'react';
import { ChartAreaIcon, DatabaseIcon, UsersIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { shareOfMax } from '@erp/kit/salesAnalytics';
import { plural } from '@/lib/utils/plural';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCompanyId } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { RefreshButton } from '@erp/components/RefreshButton';
import { BreakdownList, StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { listInvitations } from '../lib/api';
import { countMembers, countRecords } from '../lib/workspace';
import { PlanUsage } from '../components/PlanUsage';

/** Record types counted, each shown only when its app is on and the viewer may read it. */
const RECORD_TYPES: readonly {
  readonly entity: string;
  readonly label: string;
  readonly module: string | null;
  readonly permission: string;
}[] = [
  { entity: 'Customer', label: 'Customers', module: 'customers', permission: 'customers:view' },
  { entity: 'Product', label: 'Products', module: 'catalog', permission: 'product:view' },
  { entity: 'SalesOrder', label: 'Sales orders', module: 'sales', permission: 'sales_orders:view' },
  { entity: 'Invoice', label: 'Invoices', module: 'sales', permission: 'invoices:view' },
  { entity: 'Vendor', label: 'Vendors', module: 'purchasing', permission: 'vendor:view' },
  {
    entity: 'PurchaseOrder',
    label: 'Purchase orders',
    module: 'purchasing',
    permission: 'purchaseorder:view',
  },
  { entity: 'Employee', label: 'Employees', module: 'hr', permission: 'employees:view' },
  {
    entity: 'JobApplication',
    label: 'Job applications',
    module: 'recruitment',
    permission: 'job_applications:view',
  },
  { entity: 'Task', label: 'Tasks', module: null, permission: 'tasks:view' },
];

interface Counted {
  readonly key: string;
  readonly name: string;
  readonly count: number;
}

function isCounted<T extends { readonly count: number | null }>(
  row: T,
): row is T & { readonly count: number } {
  return row.count !== null;
}

/** Breakdown rows, largest first, each bar scaled to the largest count. */
function breakdownRows(rows: readonly Counted[]) {
  const counts = rows.map((r) => r.count);
  return [...rows]
    .sort((a, b) => b.count - a.count)
    .map((r) => ({
      key: r.key,
      name: r.name,
      value: formatCount(r.count),
      share: shareOfMax(r.count, counts),
    }));
}

/**
 * `/erp/access/usage` (linear-erp `CompanyHubUsage`): the workspace's people,
 * companies and tills next to what its plan covers, and the records it holds.
 */
export default function UsagePage() {
  const can = useErpCan();
  const bootstrap = useErpBootstrap();
  const companyId = useErpCompanyId() ?? '';
  const enabled = bootstrap.data?.enabledModules;
  const companies = bootstrap.data?.companies ?? [];
  const canUsers = can('users:view');
  const [showEmpty, setShowEmpty] = useScreenPref<boolean>('showEmpty', true);

  const types = useMemo(
    () =>
      RECORD_TYPES.filter(
        (t) =>
          (!t.module || !enabled || enabled.size === 0 || enabled.has(t.module)) &&
          can(t.permission),
      ),
    [enabled, can],
  );

  const invitesOn = Boolean(companyId) && can('invitation:view');
  // Members are counted in the open company only: the server scopes the user
  // list to it, so another company's count would be refused.
  const members = useErpResource(canUsers ? 'access:usage:members' : null, (signal) =>
    countMembers('', signal),
  );
  const openCompany = companies.find((c) => c.id === companyId);
  const invites = useErpResource(invitesOn ? 'access:invitations' : null, (signal) =>
    listInvitations(companyId, signal),
  );
  const records = useErpResource(
    types.length ? `access:usage:records:${types.map((t) => t.entity).join(',')}` : null,
    async (signal) =>
      Promise.all(
        types.map(async (t) => ({
          ...t,
          count: await countRecords(t.entity, signal).catch(() => null),
        })),
      ),
  );

  const counted = useMemo(
    () =>
      (records.data ?? [])
        .filter(isCounted)
        .map((r): Counted => ({ key: r.entity, name: r.label, count: r.count })),
    [records.data],
  );
  const emptyTypes = counted.filter((r) => r.count === 0).length;
  const recordRows = useMemo(
    () => breakdownRows(showEmpty ? counted : counted.filter((r) => r.count > 0)),
    [counted, showEmpty],
  );
  const totalRecords = counted.reduce((sum, r) => sum + r.count, 0);
  const pendingInvites = (invites.data ?? []).filter((i) => i.status === 'pending').length;
  const companyRows = useMemo(
    () =>
      openCompany && members.data !== undefined
        ? breakdownRows([{ key: openCompany.id, name: openCompany.name, count: members.data }])
        : [],
    [openCompany, members.data],
  );

  const reload = () => {
    invalidateErpResources('access:usage:plan');
    members.reload();
    invites.reload();
    records.reload();
  };

  return (
    <ErpPage
      size="default"
      icon={ChartAreaIcon}
      eyebrow="Workspace"
      title="Usage"
      description="Who uses the workspace and how much it holds. A plan can limit people, companies and tills, never how many records you keep."
      actions={
        <RefreshButton
          loading={records.loading || members.loading}
          onClick={reload}
          updatedAt={[
            ...(canUsers ? [members.updatedAt] : []),
            ...(invitesOn ? [invites.updatedAt] : []),
            ...(types.length > 0 ? [records.updatedAt] : []),
          ]}
        />
      }
    >
      <ErpStack>
        <PlanUsage />
        <KpiRow
          label="Usage at a glance"
          className="xl:grid-cols-5"
          busy={members.loading || invites.loading || records.loading}
        >
          {canUsers &&
            (members.data !== undefined || members.error ? (
              <StatTile
                label="Team members"
                value={members.data !== undefined ? formatCount(members.data) : '—'}
                hint={members.error ? 'Could not count' : 'With access to this company'}
              />
            ) : (
              <StatTileSkeleton />
            ))}
          {bootstrap.data ? (
            <>
              <StatTile
                label="Companies"
                value={formatCount(companies.length)}
                hint="You can open"
              />
              <StatTile
                label="Apps on"
                value={enabled && enabled.size > 0 ? formatCount(enabled.size) : '—'}
                hint="Enabled for the workspace"
              />
            </>
          ) : (
            <>
              <StatTileSkeleton />
              <StatTileSkeleton />
            </>
          )}
          {invites.data !== undefined && (
            <StatTile
              label="Pending invitations"
              value={formatCount(pendingInvites)}
              hint="For this company"
              tone={pendingInvites > 0 ? 'warn' : 'neutral'}
            />
          )}
          {types.length > 0 &&
            (records.data || records.error ? (
              <StatTile
                label="Records"
                value={records.data ? formatCount(totalRecords) : '—'}
                hint={
                  records.data
                    ? `Across ${countOf(counted.length, 'record type')}`
                    : 'Could not count'
                }
              />
            ) : (
              <StatTileSkeleton />
            ))}
        </KpiRow>

        <ErpColumns>
          <ErpSection
            title="Records by type"
            icon={DatabaseIcon}
            count={records.data ? counted.length : undefined}
            padded
            landmark
            actions={
              emptyTypes > 0 && (
                <ErpSwitch checked={showEmpty} onChange={setShowEmpty} label="Show empty types" />
              )
            }
          >
            {types.length === 0 ? (
              <EmptyState
                icon={<DatabaseIcon />}
                title="Nothing to count"
                hint="Your role reads none of the counted record types."
              />
            ) : records.error && !records.data ? (
              <LoadFailed
                bare
                title="Counts could not load"
                error={records.error}
                onRetry={records.reload}
              />
            ) : !records.data ? (
              <div className="flex flex-col gap-2" role="status" aria-label="Counting records">
                {[0, 1, 2, 3].map((n) => (
                  <Skeleton key={n} className="h-8 w-full" />
                ))}
              </div>
            ) : (
              <>
                <BreakdownList label="Records per type" rows={recordRows} />
                {counted.length < records.data.length && (
                  <div className="mt-2 flex flex-wrap items-center gap-2" role="status">
                    <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                      {`${countOf(records.data.length - counted.length, 'record type')} could not be counted.`}
                    </p>
                    <RefreshButton
                      label="Retry counts"
                      loading={records.loading}
                      onClick={records.reload}
                    />
                  </div>
                )}
                {!showEmpty && emptyTypes > 0 && (
                  <p className={cn(chromeText.xs, 'mt-2 text-ink3')}>
                    {`${countOf(emptyTypes, 'empty type')} ${plural(emptyTypes, 'is', 'are')} hidden.`}
                  </p>
                )}
              </>
            )}
          </ErpSection>
          <ErpSection
            title="Members per company"
            icon={UsersIcon}
            count={
              companies.length > 1 && members.data !== undefined ? companyRows.length : undefined
            }
            padded
            landmark
          >
            {!canUsers ? (
              <EmptyState
                icon={<UsersIcon />}
                title="Members are hidden"
                hint="Counting people needs access to users."
              />
            ) : companies.length <= 1 ? (
              <EmptyState
                icon={<UsersIcon />}
                title={members.data !== undefined ? countOf(members.data, 'member') : 'One company'}
                hint="You can open only this company, so these are its members."
              />
            ) : members.error && members.data === undefined ? (
              <LoadFailed
                bare
                title="Counts could not load"
                error={members.error}
                onRetry={members.reload}
              />
            ) : members.data === undefined ? (
              <div className="flex flex-col gap-2" role="status" aria-label="Counting members">
                {[0, 1, 2].map((n) => (
                  <Skeleton key={n} className="h-8 w-full" />
                ))}
              </div>
            ) : (
              <>
                <BreakdownList label="Members per company" tone="good" rows={companyRows} />
                <p className={cn(chromeText.xs, 'mt-2 text-ink3')}>
                  Other companies are counted when you open them.
                </p>
              </>
            )}
          </ErpSection>
        </ErpColumns>
      </ErpStack>
    </ErpPage>
  );
}
