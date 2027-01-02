import { useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertTriangleIcon,
  CalendarCheckIcon,
  CompassIcon,
  FileSpreadsheetIcon,
  LayersIcon,
  MapPinIcon,
  PercentIcon,
  StarIcon,
} from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { currencyMinorUnits, formatCount, formatMoney } from '@erp/kit/format';
import { collectPages } from '@erp/kit/collectPages';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { HubLink, LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { OverviewLinks } from '@erp/components/OverviewLinks';
import { ErpSection, ErpStack, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StudioStatBar } from '@erp/components/StudioStatBar';
import { RatesByZone } from '../components/RatesByZone';
import { TaxCalculator } from '../components/TaxCalculator';
import { useTaxCalculatorInputs } from '../hooks/useTaxCalculatorInputs';
import { formatPercent } from '../lib/format';
import { readRules, readZones, taxCoverage } from '../lib/taxCoverage';

/**
 * Tax at a glance: every zone with the rates it levies in the order they
 * apply, what a sale pays there with and without a tax category, setup
 * problems (no default zone, a default zone without rates), and a quick
 * calculator for the tax on an amount.
 */
export default function TaxHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const calculatorInputs = useTaxCalculatorInputs();
  const [calculatorOpen, setCalculatorOpen] = useScreenPref<boolean>('calculator', true);
  const [quoteRequest, setQuoteRequest] = useState(0);
  const amountRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (quoteRequest) amountRef.current?.focus();
  }, [quoteRequest]);
  const selectZone = (id: string) => {
    calculatorInputs.setZoneId(id);
    setCalculatorOpen(true);
    setQuoteRequest((n) => n + 1);
  };

  const canViewZones = can('taxzones:view');
  const zonesRes = useReviewResource(
    canViewZones ? 'entity:TaxZone:tax-hub' : null,
    (signal) =>
      collectPages((page, size) =>
        listEntities('TaxZone', {
          sort: 'name',
          page,
          size,
          fields: [
            'id',
            'name',
            'country_code',
            'state_code',
            'city',
            'postal_code',
            'is_default',
            'status',
          ],
          signal,
        }),
      ),
  );
  const rulesRes = useReviewResource(
    can('taxrule:view') ? 'entity:TaxRule:tax-hub' : null,
    (signal) =>
      collectPages((page, size) =>
        listEntities('TaxRule', {
          sort: 'name',
          page,
          size,
          fields: [
            'id',
            'name',
            'code',
            'rate',
            'tax_zone_id',
            'priority',
            'is_compound',
            'is_active',
            'product_category',
          ],
          signal,
        }),
      ),
  );
  const rules = useMemo(() => readRules(rulesRes.data?.items), [rulesRes.data]);
  const zones = useMemo(() => {
    if (canViewZones) return readZones(zonesRes.data?.items);
    const seen = new Set<string>();
    const derived: ReturnType<typeof readZones> = [];
    for (const rule of rules) {
      if (!rule.zoneId || seen.has(rule.zoneId)) continue;
      seen.add(rule.zoneId);
      derived.push({ id: rule.zoneId, name: rule.zoneId, place: '', isDefault: false });
    }
    return derived;
  }, [canViewZones, zonesRes.data, rules]);
  const rawCoverage = useMemo(() => taxCoverage(zones, rules), [zones, rules]);
  const coverage = useMemo(
    () => (canViewZones ? rawCoverage : { ...rawCoverage, problems: [] }),
    [canViewZones, rawCoverage],
  );
  const defaultZone = coverage.zones.find((z) => z.zone.isDefault);
  const categories = useMemo(
    () => [...new Set(rules.filter((r) => r.category).map((r) => r.category))].sort(),
    [rules],
  );

  const loading =
    (canViewZones && zonesRes.loading && !zonesRes.data) || (rulesRes.loading && !rulesRes.data);
  const partial = zonesRes.data?.truncated || rulesRes.data?.truncated;
  const zoneError = zonesRes.lastError || zonesRes.error;
  const ruleError = rulesRes.lastError || rulesRes.error;
  const loadFailed = Boolean(
    partial ||
    !can('taxrule:view') ||
    (canViewZones && zoneError && !zonesRes.data) ||
    (ruleError && !rulesRes.data),
  );
  const newZoneTo = can('taxzones:create') ? `${erpModulePath('tax', 'zones')}?new=1` : undefined;
  const zonesWithoutRates = coverage.zones.filter(
    (z) => !z.rates.some((rate) => rate.active),
  ).length;
  const reloadAll = () => {
    if (canViewZones) zonesRes.reload();
    rulesRes.reload();
  };
  const refreshFailed = [canViewZones ? zonesRes : null, rulesRes].filter(
    (read): read is typeof rulesRes => read !== null && Boolean((read.lastError || read.error) && read.data),
  );
  const canQuote = !loading && (!canViewZones || !zoneError) && !ruleError;
  const selectedZone = zones.some((zone) => zone.id === calculatorInputs.zoneId)
    ? calculatorInputs.zoneId
    : (defaultZone?.zone.id ?? zones[0]?.id);

  return (
    <ErpPage
      size="large"
      icon={PercentIcon}
      eyebrow="Tax"
      title="Tax"
      description="Where each rate applies, what a sale pays in every zone, and what needs fixing before tax is charged right."
      actions={
        <>
          <RefreshButton
            loading={zonesRes.loading || rulesRes.loading}
            updatedAt={[zonesRes.updatedAt, rulesRes.updatedAt]}
            onClick={reloadAll}
          />
          {newZoneTo && (
            <ButtonLink
              size="sm"
              variant="quiet"
              to={newZoneTo}
              icon={<MapPinIcon className="size-3.5" />}
            >
              New zone
            </ButtonLink>
          )}
          {can('taxrule:create') && (
            <NewButton noun="rate" to={`${erpModulePath('tax', 'rates')}?new=1`} />
          )}
        </>
      }
    >
      <ErpStack>
        {loadFailed ? null : loading ? (
          <KpiStripSkeleton count={4} />
        ) : (
          <StudioStatBar
            label="Tax setup"
            items={[
              {
                id: 'default',
                icon: StarIcon,
                label: 'Default zone',
                value: canViewZones
                  ? defaultZone
                    ? formatPercent(defaultZone.generalRate)
                    : 'None'
                  : 'Restricted',
                hint: canViewZones
                  ? defaultZone
                    ? defaultZone.zone.name
                    : 'Set default'
                  : 'Zone permission needed',
                tone: !canViewZones ? 'neutral' : defaultZone ? 'good' : 'bad',
              },
              {
                id: 'zones',
                icon: MapPinIcon,
                label: 'Zones',
                value: formatCount(zones.length),
                hint:
                  zonesWithoutRates > 0
                    ? `${formatCount(zonesWithoutRates)} empty`
                    : zones.length
                      ? 'Covered'
                      : 'None',
                tone: zonesWithoutRates > 0 ? 'warn' : 'neutral',
                to: can('taxzones:view') ? erpModulePath('tax', 'zones') : undefined,
              },
              {
                id: 'rates',
                icon: PercentIcon,
                label: 'Active rates',
                value: formatCount(coverage.activeRates),
                hint: `${formatCount(rules.length - coverage.activeRates)} off`,
                to: erpModulePath('tax', 'rates'),
              },
              {
                id: 'categories',
                icon: LayersIcon,
                label: 'Tax categories',
                value: formatCount(categories.length),
                hint: 'Custom',
              },
            ]}
          />
        )}

        {!loadFailed && refreshFailed.length > 0 && (
          <RefreshFailed
            quiet
            what="the latest tax setup"
            error={zoneError || ruleError}
            onRetry={() => {
              for (const read of refreshFailed) read.reload();
            }}
          />
        )}

        {loadFailed ? (
          <>
            <LoadFailed
              title={partial ? 'The tax setup is incomplete' : 'Could not load the tax setup'}
              error={
                partial
                  ? 'The calculator needs every zone and rate. Review the full lists or retry loading the setup.'
                  : zoneError || ruleError || 'Rate access is required to calculate tax.'
              }
              onRetry={reloadAll}
            />
            <div className="flex flex-wrap gap-2">
              {can('taxrule:view') && (
                <ButtonLink size="sm" variant="quiet" to={erpModulePath('tax', 'rates')}>
                  All rates
                </ButtonLink>
              )}
              {can('taxzones:view') && (
                <ButtonLink size="sm" variant="quiet" to={erpModulePath('tax', 'zones')}>
                  All zones
                </ButtonLink>
              )}
            </div>
          </>
        ) : (
          <SplitView
            inspectorTitle="Tax on an amount"
            prefKey="calculator"
            open={calculatorOpen}
            onOpenChange={setCalculatorOpen}
            width="22rem"
            inspector={
              !canQuote && !loading ? (
                <p className={cn(chromeText.sm, 'p-3 text-ink2')} role="status">
                  Refresh the tax setup before calculating a quote.
                </p>
              ) : (
                <TaxCalculator
                  inputs={calculatorInputs}
                  amountRef={amountRef}
                  zones={coverage.zones}
                  rules={rules}
                  categories={categories}
                  defaultZoneId={defaultZone?.zone.id ?? ''}
                  loading={loading}
                  decimals={currencyMinorUnits(currency)}
                  money={money}
                />
              )
            }
          >
            <ErpStack>
              {coverage.problems.length > 0 && (
                <ErpSection
                  id="needs-fixing"
                  title="Needs fixing"
                  icon={AlertTriangleIcon}
                  count={coverage.problems.length}
                  landmark
                  padded
                >
                  <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
                    {coverage.problems.map((problem) => (
                      <li
                        key={problem}
                        className={cn(chromeText.sm, 'flex items-start gap-2 text-ink2')}
                      >
                        <AlertTriangleIcon
                          aria-hidden="true"
                          className="mt-0.5 size-3.5 shrink-0 text-warn"
                        />
                        {problem}
                      </li>
                    ))}
                  </ul>
                </ErpSection>
              )}

              <RatesByZone
                zones={coverage.zones}
                loading={loading}
                createTo={newZoneTo}
                onQuote={canQuote ? selectZone : undefined}
                onCompare={
                  canQuote
                    ? (id) => {
                        calculatorInputs.setComparison(id);
                        setCalculatorOpen(true);
                        setQuoteRequest((n) => n + 1);
                      }
                    : undefined
                }
                selectedZoneId={selectedZone}
                comparisonId={calculatorOpen ? calculatorInputs.comparison : undefined}
                canOpenZone={can('taxzones:view')}
                quotedZoneId={calculatorOpen ? selectedZone : undefined}
              />

              <ErpSection id="go-to" title="Go to" icon={CompassIcon} padded>
                <OverviewLinks label="Tax screens" compact>
                  {can('taxrule:view') && (
                    <HubLink
                      to={erpModulePath('tax', 'rates')}
                      icon={PercentIcon}
                      title="Tax rates"
                      hint="Add, change, and retire rates"
                      meta={loading ? undefined : formatCount(rules.length)}
                    />
                  )}
                  {can('taxzones:view') && (
                    <HubLink
                      to={erpModulePath('tax', 'zones')}
                      icon={MapPinIcon}
                      title="Tax zones"
                      hint="Where each set of rates applies"
                      meta={loading ? undefined : formatCount(zones.length)}
                    />
                  )}
                  {can('taxreport:view') && (
                    <HubLink
                      to={erpModulePath('finance', 'tax-compliance')}
                      icon={CalendarCheckIcon}
                      title="Tax compliance"
                      hint="Returns due, filed, and accepted"
                    />
                  )}
                  {can('taxreport:create') && (
                    <HubLink
                      to={erpModulePath('finance', 'generate-tax-return')}
                      icon={FileSpreadsheetIcon}
                      title="Generate a tax return"
                      hint="Preview a period, then save it as a draft"
                    />
                  )}
                </OverviewLinks>
              </ErpSection>
            </ErpStack>
          </SplitView>
        )}
      </ErpStack>
    </ErpPage>
  );
}
