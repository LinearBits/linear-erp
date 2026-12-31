import { useMemo } from 'react';
import {
  Building2Icon,
  CalendarClockIcon,
  CoinsIcon,
  CompassIcon,
  FilePlus2Icon,
  LayersIcon,
  ListOrderedIcon,
  TrendingDownIcon,
  Trash2Icon,
  WalletIcon,
} from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { collectPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import {
  countOf,
  currencyMinorUnits,
  formatCount,
  formatMoney,
  formatPercent,
  readTimeOf,
} from '@erp/kit/format';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { HubLink, KpiRow, LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpGrid, ErpSection, ErpStack, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { DepreciationRunPanel } from '../components/DepreciationRunPanel';
import { LatestDepreciation } from '../components/LatestDepreciation';
import { RegisterByType } from '../components/RegisterByType';
import { SchedulePanel } from '../components/SchedulePanel';
import { useDepreciationRun } from '../hooks/useDepreciationRun';
import { registerSummary } from '../lib/depreciation';
import { entryMonth, fieldText } from '../lib/format';
import { scheduleProjection } from '../lib/scheduleProjection';

const PAGE_SIZE = 200;
const MAX_PAGES = 5;

/**
 * Fixed assets at a glance: the register by type at cost and book value, the
 * period-end depreciation run, any schedule projected month by month to
 * salvage, and the latest depreciation posted.
 */
export default function AssetsHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const [pickedSchedule, setPickedSchedule] = useQueryParam('schedule', '');
  const depreciationRun = useDepreciationRun();
  const canViewSchedules = can('depreciationschedule:view');
  const canViewEntries = can('depreciationentries:view');

  const assets = useErpResource<{ items: readonly ErpRecord[]; truncated: boolean }>(
    'entity:FixedAsset:assets-hub',
    async (signal) => {
      const items: ErpRecord[] = [];
      let total = 0;
      let more = true;
      for (let page = 1; page <= MAX_PAGES && more; page += 1) {
        const res = await listEntities('FixedAsset', {
          sort: '-purchase_date',
          page,
          size: PAGE_SIZE,
          fields: [
            'asset_code',
            'name',
            'category',
            'status',
            'purchase_cost',
            'current_value',
            'purchase_date',
          ],
          signal,
        });
        total = res.total;
        items.push(...res.items);
        more = res.items.length > 0 && (res.hasMore || items.length < res.total);
      }
      return { items, truncated: items.length < total };
    },
  );
  const schedules = useErpResource<EntityPage>(
    canViewSchedules ? 'entity:DepreciationSchedule:assets-hub' : null,
    (signal) =>
      listEntities('DepreciationSchedule', {
        sort: '-created_at',
        size: 200,
        fields: [
          'name',
          'asset_id',
          'method',
          'useful_life_months',
          'salvage_value',
          'start_date',
          'status',
        ],
        signal,
      }),
  );
  const latest = useErpResource<EntityPage>(
    canViewEntries ? 'entity:DepreciationEntry:assets-latest' : null,
    (signal) =>
      listEntities('DepreciationEntry', {
        sort: '-entry_date',
        size: 6,
        fields: ['asset_id', 'schedule_id', 'entry_date', 'period_label', 'amount'],
        signal,
      }),
  );

  const decimals = currencyMinorUnits(currency);
  const summary = useMemo(
    () => registerSummary(assets.data?.items, decimals),
    [assets.data, decimals],
  );
  const assetById = useMemo(
    () => new Map((assets.data?.items ?? []).map((a) => [String(a.id), a])),
    [assets.data],
  );
  const scheduleList = schedules.data?.items ?? [];
  const schedule =
    scheduleList.find((s) => s.id === pickedSchedule) ??
    scheduleList.find((s) => s['status'] === 'active') ??
    scheduleList[0];
  const scheduleId = typeof schedule?.id === 'string' ? schedule.id : '';
  const scheduleAssetId = fieldText(schedule, 'asset_id');
  const scheduleAsset = assetById.get(scheduleAssetId);
  // The asset's entries: what its other schedules posted is already depreciated.
  const entries = useErpResource(
    scheduleId && scheduleAssetId && canViewEntries
      ? `entity:DepreciationEntry:asset:${scheduleAssetId}`
      : null,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('DepreciationEntry', {
            filter: { asset_id: scheduleAssetId },
            sort: 'entry_date',
            page,
            size,
            fields: ['id', 'schedule_id', 'entry_date', 'period_label', 'amount'],
            signal,
          }),
        { size: PAGE_SIZE, maxPages: MAX_PAGES },
      ),
  );
  const postedReadable = Boolean(scheduleId && scheduleAssetId) && canViewEntries;
  const projection = useMemo(
    () =>
      postedReadable && entries.error
        ? null
        : scheduleProjection(
            schedule,
            scheduleAsset,
            {
              readable: postedReadable,
              entries: entries.data?.truncated ? undefined : entries.data?.items,
            },
            decimals,
          ),
    [schedule, scheduleAsset, entries.data, entries.error, postedReadable, decimals],
  );
  // The run posts every active schedule; past the schedules read, count them on the server.
  const schedulesCut = Boolean(schedules.data && schedules.data.total > scheduleList.length);
  const activeCount = useErpResource<EntityPage>(
    schedulesCut ? 'entity:DepreciationSchedule:assets-hub-active' : null,
    (signal) =>
      listEntities('DepreciationSchedule', {
        filter: { status: 'active' },
        size: 1,
        fields: ['status'],
        signal,
      }),
  );
  const listedActive = scheduleList.filter((s) => s['status'] === 'active').length;
  const activeSchedules = !schedules.data
    ? null
    : schedulesCut && activeCount.loading && !activeCount.data
      ? null
      : Math.max(listedActive, activeCount.data?.total ?? 0);
  const scheduleName = (id: string | undefined) =>
    fieldText(
      scheduleList.find((s) => s.id === id),
      'name',
    ) || 'A schedule';
  const tilesLoading = assets.loading && !assets.data;
  const loadFailed = Boolean(assets.error && !assets.data);
  const panelReads = [schedules, activeCount, latest, entries];
  const reads = [assets, ...panelReads];
  const failedReads = [
    ...(assets.error && !loadFailed ? [assets] : []),
    ...panelReads.filter((read) => read.error),
  ];
  const newAssetTo = can('fixedasset:create')
    ? `${erpModulePath('assets', 'register')}?new=1`
    : undefined;

  return (
    <ErpPage
      size="default"
      icon={Building2Icon}
      eyebrow="Fixed assets"
      title="Fixed assets"
      description="What the company owns for the long term, by type at cost and book value, and the depreciation that brings it down."
      actions={
        <>
          <RefreshButton
            loading={reads.some((read) => read.loading)}
            updatedAt={[assets.updatedAt, ...panelReads.map(readTimeOf)]}
            onClick={() => {
              for (const read of reads) read.reload();
            }}
          />
          {newAssetTo && <NewButton noun="asset" to={newAssetTo} />}
        </>
      }
    >
      <ErpStack>
        {tilesLoading ? (
          <KpiStripSkeleton count={5} />
        ) : loadFailed ? null : (
          <KpiRow label="Fixed asset figures" busy={assets.loading}>
            <StatTile
              icon={Building2Icon}
              label="In use"
              value={formatCount(summary.inUse)}
              hint={countOf(summary.categories.length, 'type')}
              to={`${erpModulePath('assets', 'register')}?status=active`}
            />
            <StatTile
              icon={CoinsIcon}
              label="Cost"
              value={money(summary.cost)}
              hint="Assets in use, at purchase cost"
            />
            <StatTile
              icon={WalletIcon}
              label="Book value"
              value={money(summary.bookValue)}
              hint="Cost less depreciation"
            />
            <StatTile
              icon={TrendingDownIcon}
              label="Depreciated"
              value={money(summary.accumulated)}
              hint={
                summary.cost > 0
                  ? `${formatPercent((summary.accumulated / summary.cost) * 100, 0)} of cost`
                  : undefined
              }
            />
            <StatTile
              icon={FilePlus2Icon}
              label="To capitalize"
              value={formatCount(summary.drafts)}
              hint={`${formatCount(summary.disposed)} disposed`}
              tone={summary.drafts > 0 ? 'warn' : 'neutral'}
              to={`${erpModulePath('assets', 'register')}?status=draft`}
            />
          </KpiRow>
        )}

        {!loadFailed && failedReads.length > 0 && (
          <RefreshFailed
            quiet
            what="the latest figures"
            error={failedReads[0]?.error}
            onRetry={() => {
              for (const read of failedReads) read.reload();
            }}
          />
        )}

        {loadFailed ? (
          <LoadFailed
            title="Could not load the asset register"
            error={assets.error}
            onRetry={assets.reload}
          />
        ) : (
          <SplitView
            inspectorTitle="Period-end depreciation"
            prefKey="run-panel"
            width="24rem"
            inspector={
              <>
                <DepreciationRunPanel
                  run={depreciationRun}
                  canRun={can('depreciationschedule:update')}
                  activeSchedules={activeSchedules}
                  lastPosted={latest.data ? entryMonth(latest.data.items[0]) : null}
                  scheduleName={scheduleName}
                  money={money}
                />
                {canViewEntries && (
                  <LatestDepreciation latest={latest} assetById={assetById} money={money} />
                )}
              </>
            }
          >
            <ErpStack>
              <RegisterByType
                summary={summary}
                currency={currency}
                countedFrom={assets.data?.truncated ? assets.data.items.length : null}
                loading={tilesLoading}
                createTo={newAssetTo}
                money={money}
              />

              {canViewSchedules && (
                <SchedulePanel
                  schedules={schedules}
                  schedule={schedule}
                  asset={scheduleAsset}
                  projection={projection}
                  assetsLoading={assets.loading}
                  postedMonths={postedReadable ? entries : undefined}
                  postedHidden={!canViewEntries}
                  createTo={
                    can('depreciationschedule:create')
                      ? `${erpModulePath('assets', 'schedules')}?new=1`
                      : undefined
                  }
                  onPick={setPickedSchedule}
                  money={money}
                  currency={currency}
                />
              )}

              <ErpSection id="go-to" title="Go to" icon={CompassIcon} padded>
                <ErpGrid as="ul" min="15rem" fit label="Fixed asset screens">
                  <li>
                    <HubLink
                      to={erpModulePath('assets', 'register')}
                      icon={ListOrderedIcon}
                      title="Asset register"
                      hint="Capitalize, edit, and write off assets"
                      meta={assets.data ? formatCount(summary.inUse + summary.drafts) : undefined}
                    />
                  </li>
                  <li>
                    <HubLink
                      to={erpModulePath('assets', 'categories')}
                      icon={LayersIcon}
                      title="Asset categories"
                      hint="Default methods and useful lives"
                    />
                  </li>
                  <li>
                    <HubLink
                      to={erpModulePath('assets', 'schedules')}
                      icon={CalendarClockIcon}
                      title="Depreciation schedules"
                      hint="Activate and post schedules"
                      meta={activeSchedules === null ? undefined : formatCount(activeSchedules)}
                    />
                  </li>
                  <li>
                    <HubLink
                      to={erpModulePath('assets', 'depreciation')}
                      icon={Trash2Icon}
                      title="Depreciation entries"
                      hint="Each month posted, with its journal"
                    />
                  </li>
                </ErpGrid>
              </ErpSection>
            </ErpStack>
          </SplitView>
        )}
      </ErpStack>
    </ErpPage>
  );
}
