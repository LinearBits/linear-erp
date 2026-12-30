import { useMemo } from 'react';
import { ChartAreaIcon, DatabaseIcon, UsersIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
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

/** Each bar shows the share of counted records. */
function breakdownRows(rows: readonly Counted[], byName = false) {
  const total = rows.reduce((sum, row) => sum + row.count, 0);
  return [...rows]
    .sort((a, b) => (byName ? 0 : b.count - a.count) || a.name.localeCompare(b.name))
    .map((r) => ({
      ...r,
      value: formatCount(r.count),
      share: total > 0 ? r.count / total : 0,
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
  const [byName, setByName] = useScreenPref<boolean>('sortByName', false);

  const types = useMemo(
    () =>
      RECORD_TYPES.filter(
        (t) =>
          (!t.module || !enabled || enabled.size === 0 || enabled.has(t.module)) &&
          can(t.permission),
      ),
    [enabled, can],
  );

  const invitesOn =
    Boolean(companyId) &&
    can('invitation:view') &&
    (!enabled || enabled.size === 0 || enabled.has('invitations'));
  // Members are counted in the open company only: the server scopes the user
  // list to it, so another company's count would be refused.
  const members = useReviewResource(
    canUsers && companyId ? 'access:usage:members' : null,
    (signal) => countMembers('', signal),
  );
  const openCompany = companies.find((c) => c.id === companyId);
  const invites = useReviewResource(invitesOn ? 'access:invitations' : null, (signal) =>
    listInvitations(companyId, signal),
  );
  const records = useReviewResource(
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
    () => breakdownRows(showEmpty ? counted : counted.filter((r) => r.count > 0), byName),
    [counted, showEmpty, byName],
  );
  const totalRecords = counted.reduce((sum, r) => sum + r.count, 0);
  const missing = (records.data ?? []).filter((r) => r.count === null);
  const stale = members.lastError ?? invites.lastError ?? records.lastError;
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
          loading={records.loading || members.loading || invites.loading}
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
        {stale && <RefreshFailed quiet what="usage counts" error={stale} onRetry={reload} />}
        {invites.error && !invites.data && (
          <LoadFailed
            bare
            title="Invitations could not load"
            error={invites.error}
            onRetry={invites.reload}
          />
        )}
        <KpiRow
          label="Usage at a glance"
          className="xl:grid-cols-5"
          busy={members.loading || invites.loading || records.loading}
        >
          {canUsers &&
            (members.data !== undefined || members.error ? (
              <StatTile
                label="Team members"
                to={erpModulePath('access', 'people')}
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
                to={can('companies:view') ? erpModulePath('access', 'directory') : undefined}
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
              to={canUsers ? erpModulePath('access', 'people') : undefined}
              value={formatCount(pendingInvites)}
              hint="For this company"
              tone={pendingInvites > 0 ? 'warn' : 'neutral'}
            />
          )}
          {types.length > 0 &&
            (records.data || records.error ? (
              <StatTile
                label={missing.length ? 'Counted records' : 'Records'}
                value={counted.length ? formatCount(totalRecords) : '—'}
                hint={
                  counted.length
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
              <>
                {counted.length > 1 && (
                  <select
                    aria-label="Sort record types"
                    className={cn(INPUT_CLS, 'erp-select max-w-full')}
                    value={byName ? 'name' : 'count'}
                    onChange={(event) => setByName(event.target.value === 'name')}
                  >
                    <option value="count">Most records</option>
                    <option value="name">Name</option>
                  </select>
                )}
                {emptyTypes > 0 && (
                  <ErpSwitch checked={showEmpty} onChange={setShowEmpty} label="Show empty types" />
                )}
                {can('access_control:manage') && (
                  <ReportCsvButton
                    title="Records by type"
                    header={['Company', 'Record type', 'Records']}
                    rows={() => recordRows.map((row) => [openCompany?.name, row.name, row.count])}
                    disabled={
                      !recordRows.length ||
                      records.loading ||
                      Boolean(records.lastError) ||
                      missing.length > 0
                    }
                  />
                )}
              </>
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
                {recordRows.length > 0 && (
                  <>
                    <p className={cn(chromeText.xs, 'mb-2 text-ink3')}>Share of counted records</p>
                    <BreakdownList label="Records per type" rows={recordRows} />
                  </>
                )}
                {missing.length > 0 && (
                  <div className="mt-2 flex flex-wrap items-center gap-2" role="status">
                    <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                      {missing.map((row) => row.label).join(', ')} could not be counted.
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
            ) : members.error && members.data === undefined ? (
              <LoadFailed
                bare
                title="Counts could not load"
                error={members.error}
                onRetry={members.reload}
              />
            ) : companies.length <= 1 ? (
              <EmptyState
                icon={<UsersIcon />}
                title={members.data !== undefined ? countOf(members.data, 'member') : 'One company'}
                hint="You can open only this company, so these are its members."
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
