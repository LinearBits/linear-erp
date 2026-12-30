import { useMemo, useRef } from 'react';
import { Link } from 'react-router-dom';
import { Building2Icon, LayersIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, INPUT_CLS, Meter } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import { countOf, currencyMinorUnits, formatCount, formatPercent } from '@erp/kit/format';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { NoMatches } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { ErpSection, ErpSwitch } from '@erp/components/PageKit';
import type { RegisterSummary } from '../lib/depreciation';
import { ASSET_CATEGORIES } from '@erp/kit/assetCategories';
import { CELL, HEAD_ROW, RowsSkeleton } from './ListParts';

const CATEGORY_LABELS = new Map(ASSET_CATEGORIES.map((o) => [o.value, o.label]));
const SORTS = ['bookValue', 'cost', 'inUse', 'remainingShare'] as const;
const labelFor = (category: string) => CATEGORY_LABELS.get(category) ?? humanize(category);

/**
 * The register by asset type at cost and book value, with how much of each
 * type's cost is left. Types with nothing in use (only drafts or disposed
 * assets) can be hidden; the choice is remembered for the screen.
 */
export function RegisterByType({
  summary,
  countedFrom,
  loading = false,
  createTo,
  currency,
  money,
}: {
  readonly summary: RegisterSummary;
  /** How many assets the figures were counted from when the register was cut short. */
  readonly countedFrom: number | null;
  /** The register is being read for the first time. */
  readonly loading?: boolean | undefined;
  /** Where a new asset is added, when the viewer may add one. */
  readonly createTo?: string | undefined;
  readonly currency?: string | undefined;
  readonly money: (value: number) => string;
}) {
  const [showIdle, setShowIdle] = useScreenPref<boolean>('register:idle-types', true);
  const [sort, setSort] = useViewMode(SORTS, 'bookValue', 'register:sort');
  const digits = currencyMinorUnits(currency);
  const hasIdle = summary.categories.some((c) => c.inUse === 0);
  const rows = useMemo(
    () =>
      summary.categories.filter((c) => showIdle || c.inUse > 0).sort((a, b) => b[sort] - a[sort]),
    [showIdle, sort, summary.categories],
  );
  const total = summary.inUse + summary.drafts + summary.disposed;
  const idleSwitch = useRef<HTMLButtonElement>(null);

  return (
    <ErpSection
      id="register-by-type"
      title="Register by type"
      icon={LayersIcon}
      landmark
      resetKeys={[showIdle]}
      count={summary.categories.length > 0 ? rows.length : undefined}
      description={
        summary.categories.length > 0
          ? 'Cost and book value count the assets in use; “/ n” adds drafts and disposed assets.'
          : undefined
      }
      actions={
        summary.categories.length > 0 ? (
          <>
            {hasIdle && (
              <ErpSwitch
                ref={idleSwitch}
                label="Types not in use"
                checked={showIdle}
                onChange={setShowIdle}
              />
            )}
            {rows.length > 1 && (
              <select
                aria-label="Sort asset types"
                className={cn(INPUT_CLS, 'erp-select w-auto')}
                value={sort}
                onChange={(e) => {
                  const chosen = SORTS.find((key) => key === e.target.value);
                  if (chosen) setSort(chosen);
                }}
              >
                <option value="bookValue">Highest book value</option>
                <option value="cost">Highest cost</option>
                <option value="inUse">Most in use</option>
                <option value="remainingShare">Most value left</option>
              </select>
            )}
            <ReportCsvButton
              title={
                countedFrom === null
                  ? 'Register by type'
                  : `Register by type - latest ${countedFrom} assets`
              }
              header={[
                'Type',
                'In use',
                'Total assets',
                'Currency',
                'Cost',
                'Book value',
                'Value left (%)',
              ]}
              disabled={!rows.length}
              rows={() =>
                rows.map((row) => [
                  labelFor(row.category),
                  row.inUse,
                  row.count,
                  currency,
                  row.cost.toFixed(digits),
                  row.bookValue.toFixed(digits),
                  row.cost > 0 ? (row.remainingShare * 100).toFixed(2) : '',
                ])
              }
            />
          </>
        ) : undefined
      }
    >
      {loading && summary.categories.length === 0 ? (
        <RowsSkeleton
          count={4}
          label="Loading the register"
          className="p-[var(--erp-panel-pad,0.75rem)]"
        />
      ) : summary.categories.length === 0 ? (
        <EmptyState
          className="py-8"
          icon={<Building2Icon />}
          title="No assets yet"
          hint="Add what the company owns for the long term, then capitalize it to start depreciating."
          action={createTo ? <NewButton noun="asset" to={createTo} shortcut={false} /> : undefined}
        />
      ) : rows.length === 0 ? (
        <NoMatches
          bare
          icon={<LayersIcon />}
          title="No type has an asset in use"
          hint="Every type holds only drafts or disposed assets, which are hidden."
          clearLabel="Show types not in use"
          onClear={() => setShowIdle(true)}
          focusAfterClear={idleSwitch}
        />
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[34rem]">
            <caption className="sr-only">
              Assets by type: in use, cost, book value, and the share of cost left.
            </caption>
            <thead>
              <tr className={HEAD_ROW}>
                <th scope="col" className={cn(CELL, 'text-start font-medium')}>
                  Type
                </th>
                <th scope="col" className={cn(CELL, 'text-end font-medium')}>
                  In use
                </th>
                <th scope="col" className={cn(CELL, 'text-end font-medium')}>
                  Cost
                </th>
                <th scope="col" className={cn(CELL, 'text-end font-medium')}>
                  Book value
                </th>
                <th scope="col" className={cn(CELL, 'w-40 text-start font-medium')}>
                  Value left
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((c) => {
                const label = labelFor(c.category);
                return (
                  <tr
                    key={c.category}
                    className={cn(chromeText.sm, 'border-b border-edge last:border-0')}
                  >
                    <th scope="row" className={cn(CELL, 'text-start font-medium text-ink')}>
                      {CATEGORY_LABELS.has(c.category) ? (
                        <Link
                          to={`${erpModulePath('assets', 'register')}?f.category=${encodeURIComponent(c.category)}&status=all`}
                          className={cn(focusRing, 'rounded hover:underline')}
                        >
                          {label}
                        </Link>
                      ) : (
                        label
                      )}
                    </th>
                    <td className={cn(CELL, 'erp-num text-ink2')}>
                      {formatCount(c.inUse)}
                      {c.count > c.inUse && (
                        <span className="text-ink3"> / {formatCount(c.count)}</span>
                      )}
                    </td>
                    <td className={cn(CELL, 'erp-num text-ink2')}>{money(c.cost)}</td>
                    <td className={cn(CELL, 'erp-num font-medium text-ink')}>
                      {money(c.bookValue)}
                    </td>
                    <td className={CELL}>
                      {c.inUse > 0 ? (
                        <ValueLeft label={label} share={c.remainingShare} />
                      ) : (
                        <span className="text-ink3">—</span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
            {rows.length > 1 && (
              <tfoot>
                <tr className={cn(chromeText.sm, 'border-t border-edge2 font-semibold')}>
                  <th scope="row" className={cn(CELL, 'text-start text-ink')}>
                    All types
                  </th>
                  <td className={cn(CELL, 'erp-num text-ink')}>
                    {formatCount(summary.inUse)}
                    {total > summary.inUse && (
                      <span className="font-normal text-ink3"> / {formatCount(total)}</span>
                    )}
                  </td>
                  <td className={cn(CELL, 'erp-num text-ink')}>{money(summary.cost)}</td>
                  <td className={cn(CELL, 'erp-num text-ink')}>{money(summary.bookValue)}</td>
                  <td className={cn(CELL, 'font-normal')}>
                    {summary.cost > 0 ? (
                      <ValueLeft label="All types" share={summary.bookValue / summary.cost} />
                    ) : (
                      <span className="text-ink3">—</span>
                    )}
                  </td>
                </tr>
              </tfoot>
            )}
          </table>
        </div>
      )}
      {countedFrom !== null && (
        <p
          className={cn(
            chromeText.xs,
            'border-t border-edge px-[var(--erp-cell-x,0.625rem)] py-1.5 text-warn',
          )}
        >
          Counted from the latest {countOf(countedFrom, 'asset')}.
        </p>
      )}
    </ErpSection>
  );
}

/** How much of the cost is left as book value: a bar, with the percent beside it. */
function ValueLeft({ label, share }: { readonly label: string; readonly share: number }) {
  const bounded = Math.max(0, Math.min(1, share));
  const left = formatPercent(bounded * 100, 0);
  return (
    <div className="flex items-center gap-2">
      <Meter
        value={bounded}
        max={1}
        tone={bounded < 0.2 ? 'warn' : 'accent'}
        height={5}
        label={`${label}: ${left} of cost left`}
        className="min-w-0 flex-1"
      />
      <span aria-hidden="true" className={cn(chromeText.xs, 'erp-num w-10 text-ink3')}>
        {left}
      </span>
    </div>
  );
}
