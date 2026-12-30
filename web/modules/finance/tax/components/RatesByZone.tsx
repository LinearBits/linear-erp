import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { CalculatorIcon, MapPinIcon } from 'lucide-react';
import {
  Chip,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  Skeleton,
} from '@linearbits/sdk/ui';
import './taxZones.css';
import { humanize } from '@erp/kit/entity';
import { showingOf } from '@erp/kit/format';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { formatPercent, rateNote, taxRecordPath } from '../lib/format';
import { filterZones, type TaxRuleRow, type ZoneCoverage } from '../lib/taxCoverage';

interface CalculatorLink {
  readonly onQuote?: ((id: string) => void) | undefined;
  readonly onCompare?: ((id: string) => void) | undefined;
  readonly selectedZoneId?: string | undefined;
  readonly comparisonId?: string | undefined;
  readonly quotedZoneId?: string | undefined;
  readonly canOpenZone?: boolean | undefined;
}

const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';

/**
 * Every zone with its rates in the order they apply and what a sale pays
 * there, with and without a tax category, found by zone, place, or rate.
 * Inactive rates and the per-category rates can be hidden; both choices are
 * remembered for the screen.
 */
export function RatesByZone({
  zones,
  loading,
  createTo,
  ...calculator
}: CalculatorLink & {
  readonly zones: readonly ZoneCoverage[];
  readonly loading: boolean;
  /** Where a new zone is added, when the viewer may add one. */
  readonly createTo?: string | undefined;
}) {
  const [showInactive, setShowInactive] = useScreenPref<boolean>('rates:inactive', true);
  const [showCategories, setShowCategories] = useScreenPref<boolean>('rates:categories', true);
  const [query, setQuery] = useQueryText('q');
  const [rawCoverage, setCoverage] = useQueryParam('coverage', '');
  const coverage = rawCoverage === 'empty' || rawCoverage === 'category' ? rawCoverage : '';
  const hasInactive = zones.some((z) => z.rates.some((r) => !r.active));
  const hasCategories = zones.some((z) => z.categories.length > 0);
  const shown = useMemo(() => {
    const results = filterZones(zones, query);
    if (coverage === 'empty') return results.filter((z) => !z.rates.some((rate) => rate.active));
    if (coverage === 'category')
      return results.filter(
        (z) => z.categories.length > 0 && !z.rates.some((rate) => rate.active && !rate.category),
      );
    return results;
  }, [zones, query, coverage]);

  return (
    <ErpSection
      id="rates-by-zone"
      title="Rates by zone"
      icon={MapPinIcon}
      count={zones.length > 0 ? shown.length : undefined}
      landmark
      resetKeys={[query, coverage]}
    >
      {loading && zones.length === 0 ? (
        <ErpStack
          tight
          role="status"
          aria-label="Loading the zones"
          className="p-[var(--erp-panel-pad,0.75rem)]"
        >
          {Array.from({ length: 3 }, (_, i) => (
            <Skeleton key={i} className="h-8 w-full" />
          ))}
        </ErpStack>
      ) : zones.length === 0 ? (
        <EmptyState
          className="py-8"
          icon={<MapPinIcon />}
          title="No tax zones yet"
          hint="Add the zone the company sells in, mark it as the default, then add its rates."
          action={createTo ? <NewButton noun="zone" to={createTo} shortcut={false} /> : undefined}
        />
      ) : (
        <>
          <ErpToolbar
            label="Zone filters"
            sticky
            print="params"
            className="m-[var(--erp-gap,0.5rem)]"
            start={
              <>
                <SearchField
                  value={query}
                  onChange={setQuery}
                  label="Find a zone or rate"
                  printLabel="Search"
                  slashFocus
                  className="w-full max-w-xs"
                />
                <select
                  aria-label="Zone coverage"
                  className={cn(INPUT_CLS, 'w-auto')}
                  value={coverage}
                  onChange={(event) => setCoverage(event.target.value || null)}
                >
                  <option value="">All zones</option>
                  <option value="empty">Zones without active rates</option>
                  <option value="category">Category rates only</option>
                </select>
                <span role="status" className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                  {(query.trim() || coverage) && shown.length > 0
                    ? showingOf(shown.length, zones.length, 'zone')
                    : ''}
                </span>
              </>
            }
            end={
              hasInactive || hasCategories ? (
                <>
                  {hasInactive && (
                    <ErpSwitch
                      label="Inactive rates"
                      checked={showInactive}
                      onChange={setShowInactive}
                    />
                  )}
                  {hasCategories && (
                    <ErpSwitch
                      label="Category rates"
                      checked={showCategories}
                      onChange={setShowCategories}
                    />
                  )}
                </>
              ) : undefined
            }
          />
          {shown.length === 0 ? (
            <NoMatches
              query={query}
              title="No zone matches"
              hint={
                coverage
                  ? 'Try another coverage filter or search.'
                  : `Nothing in a zone’s name, place, or rates contains “${query.trim()}”.`
              }
              onClear={() => {
                setQuery('');
                setCoverage(null);
              }}
              clearLabel={coverage ? 'Clear filters' : 'Clear search'}
              bare
            />
          ) : (
            <ZoneTable
              {...calculator}
              zones={shown}
              showInactive={showInactive}
              showCategories={showCategories}
            />
          )}
        </>
      )}
      <p
        className={cn(
          chromeText.xs,
          'border-t border-edge px-[var(--erp-cell-x,0.625rem)] py-1.5 text-ink3',
        )}
      >
        Prices are before tax. The default zone taxes the company’s own sales; ↻ marks a compound
        rate, levied on the net plus the tax before it.
      </p>
    </ErpSection>
  );
}

function ZoneTable({
  zones,
  showInactive,
  showCategories,
  onQuote,
  onCompare,
  selectedZoneId,
  comparisonId,
  quotedZoneId,
  canOpenZone = true,
}: CalculatorLink & {
  readonly zones: readonly ZoneCoverage[];
  readonly showInactive: boolean;
  readonly showCategories: boolean;
}) {
  return (
    <div className="erp-tax-zones overflow-x-auto">
      <table className="w-full">
        <caption className="sr-only">
          Each zone’s rates in the order they apply, and what a sale there pays.
        </caption>
        <thead>
          <tr className={cn(chromeText.xs, 'border-y border-edge text-start text-ink3')}>
            <th scope="col" className={cn(CELL, 'text-start font-medium')}>
              Zone
            </th>
            <th scope="col" className={cn(CELL, 'text-start font-medium')}>
              Rates, in the order they apply
            </th>
            <th scope="col" className={cn(CELL, 'text-end font-medium')}>
              A sale pays
            </th>
          </tr>
        </thead>
        <tbody>
          {zones.map(({ zone, rates, generalRate, categories }) => {
            const listed = showInactive ? rates : rates.filter((r) => r.active);
            return (
              <tr
                key={zone.id}
                data-quoted={zone.id === quotedZoneId || undefined}
                className={cn(chromeText.sm, 'border-b border-edge align-top last:border-0')}
              >
                <th scope="row" className={cn(CELL, 'text-start font-normal')}>
                  {canOpenZone ? (
                    <Link
                      to={taxRecordPath('zones', zone.id)}
                      className={cn(focusRing, 'rounded font-medium text-ink hover:underline')}
                    >
                      {zone.name}
                    </Link>
                  ) : (
                    <span className="font-medium text-ink">{zone.name}</span>
                  )}
                  {zone.isDefault && (
                    <Chip tone="accent" className="ms-1.5">
                      Default
                    </Chip>
                  )}
                  {zone.place && (
                    <span className={cn(chromeText.xs, 'block text-ink3')}>{zone.place}</span>
                  )}
                </th>
                <td className={CELL}>
                  {listed.length === 0 ? (
                    <span className="text-ink3">
                      {rates.length === 0 ? 'No rates' : 'No active rates'}
                    </span>
                  ) : (
                    <span className="flex flex-wrap gap-1">
                      {listed.map((rate) => (
                        <RateChip key={rate.id} rate={rate} />
                      ))}
                    </span>
                  )}
                </td>
                <td className={cn(CELL, 'erp-num')}>
                  <span className="font-semibold text-ink">{formatPercent(generalRate)}</span>
                  {onQuote && (
                    <button
                      tabIndex={0}
                      type="button"
                      data-print="hide"
                      aria-label={`Quote tax in ${zone.name}`}
                      aria-pressed={zone.id === quotedZoneId}
                      className={cn(
                        focusRing,
                        chromeText.xs,
                        'ms-1 inline-flex min-h-8 cursor-pointer items-center gap-1 rounded-[var(--radius)] border border-edge bg-panel px-2 font-medium text-ink2 hover:text-ink print:hidden',
                      )}
                      onClick={() => onQuote(zone.id)}
                    >
                      <CalculatorIcon aria-hidden="true" className="size-3.5" />
                      Quote
                    </button>
                  )}
                  {onCompare && selectedZoneId && zone.id !== selectedZoneId && (
                    <button
                      tabIndex={0}
                      type="button"
                      data-print="hide"
                      aria-label={`Compare tax in ${zone.name}`}
                      aria-pressed={zone.id === comparisonId}
                      className={cn(
                        focusRing,
                        chromeText.xs,
                        'ms-1 min-h-8 cursor-pointer rounded-[var(--radius)] border border-edge bg-panel px-2 font-medium text-ink2 hover:text-ink print:hidden',
                      )}
                      onClick={() => onCompare(zone.id)}
                    >
                      Compare
                    </button>
                  )}
                  {showCategories &&
                    categories.map((c) => (
                      <span key={c.category} className={cn(chromeText.xs, 'block text-ink3')}>
                        {humanize(c.category)}: {formatPercent(c.rate)}
                      </span>
                    ))}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function RateChip({ rate }: { readonly rate: TaxRuleRow }) {
  return (
    <Link
      to={taxRecordPath('rates', rate.id)}
      title={rateNote(rate)}
      className={cn(
        focusRing,
        chromeText.xs,
        'inline-flex max-w-full flex-wrap items-center gap-1 rounded-full border px-2 py-0.5 [overflow-wrap:anywhere]',
        rate.active
          ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
          : 'border-edge text-ink3 line-through',
      )}
    >
      {rate.name} · <span className="tabular-nums">{formatPercent(rate.rate)}</span>
      {rate.compound && (
        <>
          <span aria-hidden="true">↻</span>
          <span className="sr-only">compound</span>
        </>
      )}
      {rate.category && <span className="text-ink3">({rate.category})</span>}
      {!rate.active && <span className="sr-only">inactive</span>}
    </Link>
  );
}
