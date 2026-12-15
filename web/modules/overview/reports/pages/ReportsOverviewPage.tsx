import { Link } from 'react-router-dom';
import {
  BarChart3,
  Grid3x3,
  Landmark,
  Lock,
  PackageX,
  Receipt,
  ScrollText,
  ShieldCheck,
  Wallet,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { hueForCategory } from '@linearbits/sdk';
import { ErpPage } from '@erp/components/ErpPage';
import {
  ErpColumns,
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import {
  DEFAULT_HUB_RANGE,
  HUB_RANGES,
  isHubRange,
  REPORT_LIBRARY,
  type HubRange,
} from '../lib/reportsHub';
import { PIVOTS_PREF } from '../ui/OverviewArea';
import { useModuleOn } from '../useModuleOn';
import { useQueryPatch } from '../useReportParams';
import { FinanceArea, InventoryArea, PeopleArea, SalesArea, useHubReads } from './OverviewAreas';

const LIBRARY_ICONS: Readonly<Record<string, LucideIcon>> = {
  sales: BarChart3,
  pivot: Grid3x3,
  audit: ScrollText,
  advisors: ShieldCheck,
  'trial-balance': Landmark,
  'low-stock': PackageX,
  'end-of-day': Receipt,
  'payroll-runs': Wallet,
};

/** `/erp/reports`: headline reports across sales, money owed, stock and payroll, and every report screen. */
export default function ReportsOverviewPage() {
  const [params, update] = useQueryPatch();
  const raw = params.get('range');
  const range: HubRange = isHubRange(raw) ? raw : DEFAULT_HUB_RANGE;
  const can = useErpCan();
  const on = useModuleOn();
  const [showPivots, setShowPivots] = useScreenPref<boolean>(PIVOTS_PREF, true);
  const areas = {
    sales: on(['sales', 'pos']) && can('reports:view') && can('sales:view'),
    finance: on(['accounting']) && can('reports:view'),
    inventory: on(['inventory']) && can('stocklevel:view'),
    people: on(['payroll']) && can('payroll_runs:view'),
  };
  const areaCount = Object.values(areas).filter(Boolean).length;
  const reads = useHubReads(range, areas);
  const reading = [reads.sales, reads.finance, reads.inventory, reads.payroll].some(
    (read) => read.loading,
  );
  const library = REPORT_LIBRARY.filter(
    (r) => on(r.backendModules) && can(r.permission) && (r.needs ?? []).every(can),
  );
  const areaList = (
    <>
      {areas.sales && <SalesArea range={range} reads={reads} />}
      {areas.finance && <FinanceArea resource={reads.finance} />}
      {areas.inventory && <InventoryArea resource={reads.inventory} />}
      {areas.people && <PeopleArea resource={reads.payroll} year={reads.year} />}
    </>
  );

  return (
    <ErpPage
      icon={BarChart3}
      eyebrow="Reports"
      title="Reports overview"
      description="Headline reports across sales, money owed, stock and payroll. Every figure opens the report behind it."
      actions={
        <RefreshButton loading={reading} onClick={() => invalidateErpResources('reports:hub:')} />
      }
    >
      <ErpStack>
        {areaCount > 0 ? (
          <>
            <ErpToolbar
              label="Overview options"
              start={
                areas.sales && (
                  <Segments
                    label="Sales window"
                    options={HUB_RANGES}
                    value={range}
                    onChange={(next) => update({ range: next === DEFAULT_HUB_RANGE ? null : next })}
                  />
                )
              }
              end={
                <ErpSwitch checked={showPivots} onChange={setShowPivots} label="Pivot shortcuts" />
              }
            />
            {areaCount > 1 ? <ErpColumns cols={2}>{areaList}</ErpColumns> : areaList}
          </>
        ) : (
          <EmptyState
            className="py-10"
            icon={<Lock />}
            title="No headline reports for your role"
            hint="Sales, money owed, stock and payroll figures need report, stock or payroll access."
          />
        )}

        {library.length > 0 && (
          <ErpSection
            title="All reports"
            description="Every report screen your role can open"
            count={library.length}
            landmark
            padded
          >
            <ErpGrid as="ul" min="15rem">
              {library.map((report) => {
                const Icon = LIBRARY_ICONS[report.id] ?? BarChart3;
                return (
                  <li key={report.id} data-erp-hue={hueForCategory(report.category)}>
                    <Link
                      to={report.to}
                      className={cn(
                        focusRing,
                        'erp-card flex h-full min-w-0 items-start gap-2.5 rounded-[var(--radius)] border p-3',
                      )}
                    >
                      <span aria-hidden="true" className="erp-chip size-8">
                        <Icon className="size-4" />
                      </span>
                      <span className="min-w-0">
                        <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>
                          {report.title}
                        </span>
                        <span className={cn(chromeText.xs, 'block text-ink3')}>
                          {report.description}
                        </span>
                      </span>
                    </Link>
                  </li>
                );
              })}
            </ErpGrid>
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
