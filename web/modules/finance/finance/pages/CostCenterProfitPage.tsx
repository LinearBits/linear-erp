import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import {
  HelpCircleIcon,
  NetworkIcon,
  PlusIcon,
  SlidersHorizontalIcon,
  TrendingUpIcon,
  WalletIcon,
} from 'lucide-react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { chromeText, cn, EmptyStatePresentational, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { currencyMinorUnits, formatList, formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import {
  busyColumns,
  costCenterTree,
  figuresOf,
  linesWithActivity,
  splitStatement,
  type ProfitLossByCostCenter,
} from '../lib/costCenters';
import { financePath } from '../lib/links';
import { rangeTitle } from '../lib/periods';
import { CostCenterTable, StatementColumns } from '../components/CostCenterTables';
import { PeriodControls } from '../components/PeriodControls';
import { PanelSkeleton } from '../components/ReportParts';
import { usePeriodRange } from '../components/usePeriodRange';
import { statementPayload } from '../components/useStatement';

const NONE: readonly ErpRecord[] = [];

/**
 * The profit and loss split by branch, department and project over a period
 * (`getProfitLossByCostCenter`). Whatever was posted with no cost center is
 * shown as unassigned, so the split adds up to the company's profit and loss.
 */
export default function CostCenterProfitPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const money = (value: number) => formatMoney(value, currency);
  const period = usePeriodRange('ytd', 'off');
  const { from, to } = period.range;
  const [activeOnly, setActiveOnly] = useScreenPref<boolean>('activeOnly', false);

  const report = useErpResource<ProfitLossByCostCenter>(
    period.problem ? null : `fn:getProfitLossByCostCenter:${from}:${to}`,
    (signal) => callErpFunction('getProfitLossByCostCenter', statementPayload(from, to), signal),
  );
  const hrOn = areBackendCodesEnabled(['hr'], useErpBootstrap().data?.enabledModules);
  const departments = useErpResource<EntityPage>(
    hrOn && can('department:view') ? 'entity:Department:finance-cost-centers' : null,
    (signal) =>
      listEntities('Department', {
        sort: 'name',
        size: 500,
        fields: ['name', 'cost_center', 'budget'],
        signal,
      }),
  );

  const data = report.data;
  const tree = useMemo(
    () => costCenterTree(data?.columns ?? [], departments.data?.items ?? NONE),
    [data, departments.data],
  );
  const lines = activeOnly ? linesWithActivity(tree.lines) : tree.lines;
  const columns = useMemo(() => (data ? busyColumns(data) : []), [data]);
  const statement = useMemo(() => (data ? splitStatement(data, columns) : []), [data, columns]);
  const loading = report.loading && !data;
  const total = data ? figuresOf(data.total) : null;
  const unassigned = data ? figuresOf(data.unassigned) : null;
  const headers = [...columns.map((c) => c.name || c.code), 'Unassigned', 'Company'];
  const mayCreate = can('costcenter:create');
  const newCenter = mayCreate && (
    <ButtonLink
      size="sm"
      variant="quiet"
      to={financePath('cost-centers', { new: '1' })}
      icon={<PlusIcon className="size-3.5" />}
    >
      New cost center
    </ButtonLink>
  );

  return (
    <ErpPage
      icon={NetworkIcon}
      eyebrow="Finance"
      title="Profit by cost center"
      description="What each branch, department and project earned and cost over a period, from posted journals."
      actions={
        <>
          <ReportCsvButton
            title={`Profit by cost center ${from} ${to}`}
            header={['Line', ...headers]}
            rows={() =>
              statement.map((line) => [
                line.kind === 'heading' ? line.label.toUpperCase() : line.label,
                ...line.amounts.map((a) => (a === null ? '' : a.toFixed(decimals))),
              ])
            }
            disabled={statement.length === 0}
          />
          {can('costcenter:view') && (
            <ButtonLink
              size="sm"
              variant="quiet"
              to={financePath('cost-center-defaults')}
              icon={<SlidersHorizontalIcon className="size-3.5" />}
            >
              Where sales are booked
            </ButtonLink>
          )}
          {newCenter}
          <RefreshButton
            updatedAt={[report.updatedAt]}
            loading={report.loading || departments.loading}
            onClick={() => {
              report.reload();
              departments.reload();
            }}
          />
        </>
      }
    >
      <ErpStack>
        <PeriodControls period={period} withCompare={false} />

        {report.data && report.lastError && (
          <RefreshFailed
            quiet
            what="the profit by cost center"
            error={report.lastError}
            onRetry={report.reload}
          />
        )}
        {loading ? (
          <KpiStripSkeleton count={3} />
        ) : total && unassigned ? (
          <KpiRow label="Profit by cost center" busy={report.loading}>
            <StatTile
              icon={WalletIcon}
              label="Net profit"
              value={money(total.profit)}
              hint={rangeTitle(from, to)}
              tone={total.profit < 0 ? 'bad' : 'good'}
              to={financePath('profit-loss', { from, to })}
            />
            <StatTile
              icon={TrendingUpIcon}
              label="In a cost center"
              value={money(total.profit - unassigned.profit)}
              hint="Profit of every cost center together"
            />
            <StatTile
              icon={HelpCircleIcon}
              label="Unassigned"
              value={money(unassigned.profit)}
              hint={`${money(unassigned.revenue)} income, ${money(unassigned.costOfSales + unassigned.expenses)} costs`}
            />
          </KpiRow>
        ) : null}

        {report.error && !data ? (
          <LoadFailed
            title="Could not load the profit by cost center"
            error={report.error}
            onRetry={report.reload}
          />
        ) : (
          <>
            <ErpSection
              title="Cost centers"
              count={data ? lines.length : undefined}
              landmark
              resetKeys={[from, to]}
              actions={
                <ErpSwitch
                  checked={activeOnly}
                  onChange={setActiveOnly}
                  label="Only with postings or a budget"
                />
              }
            >
              {loading ? (
                <PanelSkeleton label="Loading the cost centers" lines={5} />
              ) : lines.length === 0 && tree.lines.length > 0 ? (
                <NoMatches
                  bare
                  title="No cost center has postings or a budget"
                  hint="Turn off “Only with postings or a budget” to see every cost center."
                  onClear={() => setActiveOnly(false)}
                  clearLabel="Show every cost center"
                />
              ) : lines.length === 0 ? (
                <div className="p-[var(--erp-panel-pad,0.75rem)]">
                  <EmptyStatePresentational
                    icon={NetworkIcon}
                    title={mayCreate ? 'Add a cost center' : 'No cost centers yet'}
                    description={
                      mayCreate
                        ? 'Add one for each branch, department or project, then choose which warehouses and tills are booked to it.'
                        : 'Each branch, department or project shows here with what it earned and cost once it is added.'
                    }
                  >
                    {mayCreate && (
                      <NewButton
                        noun="cost center"
                        to={financePath('cost-centers', { new: '1' })}
                        shortcut={false}
                      />
                    )}
                  </EmptyStatePresentational>
                </div>
              ) : (
                total &&
                unassigned && (
                  <CostCenterTable
                    lines={lines}
                    unassigned={unassigned}
                    total={total}
                    money={money}
                  />
                )
              )}
              {data && tree.lines.length > 0 && (
                <p className={cn(chromeText.xs, 'm-0 border-t border-edge px-3 py-1.5 text-ink3')}>
                  A cost center’s figures include the ones under it. What was posted before a cost
                  center was chosen stays unassigned; a journal entry can move it.
                  {tree.unmappedDepartments.length > 0 && (
                    <>
                      {' '}
                      {`${formatList(tree.unmappedDepartments)} ${tree.unmappedDepartments.length === 1 ? 'names a cost center that does' : 'name cost centers that do'} not exist.`}{' '}
                      <Link
                        to={erpModulePath('hr', 'departments')}
                        className={cn(focusRing, 'rounded font-medium text-[var(--eh-ink)]')}
                      >
                        Departments
                      </Link>
                    </>
                  )}
                </p>
              )}
            </ErpSection>
            {data && columns.length > 0 && (
              <StatementColumns
                label="Statement by cost center"
                description="Every column adds up to the company’s profit and loss."
                headers={headers}
                lines={statement}
                money={money}
              />
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
