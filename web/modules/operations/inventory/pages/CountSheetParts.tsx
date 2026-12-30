import type { ReactNode } from 'react';
import { ArrowDownIcon, EqualIcon, PackagePlusIcon, ScanLineIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, INPUT_CLS, Meter } from '@linearbits/sdk/ui';
import { countOf, formatCount, formatQuantity } from '@erp/kit/format';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { CELL } from '../components/links';
import { SHOWN_STEP } from '../hooks/useLineFocus';
import type { Drafts, SheetLine } from '../lib/countSession';
import type { CountSummary, CountView, Entries } from '../lib/countSheet';
import type { PackCounts } from '../lib/countPacks';
import type { LineInfo } from '../lib/countSheetLoad';
import { CountLineRow, type LineActions } from './CountLineRow';

const HEAD = cn(chromeText.xs, CELL, 'font-medium text-ink3');

/**
 * The count sheet's lines: what the books expect, the counted entry, and the
 * difference. A blind sheet hides the books (and what gives them away) so the
 * counter counts the shelf, not the screen.
 */
export function CountSheetTable({
  lines,
  start,
  shown,
  view,
  query,
  entries,
  packCounts,
  drafts,
  people,
  self,
  flash,
  blind,
  closed,
  infoOf,
  lineActions,
  onShowMore,
  onShowEarlier,
  onShowAll,
  actions,
}: {
  /** The lines the view and search leave. */
  readonly lines: readonly SheetLine[];
  readonly start: number;
  /** How many of them are rendered. */
  readonly shown: number;
  readonly view: CountView;
  /** The search narrowing the lines. */
  readonly query: string;
  readonly entries: Entries;
  /** The lines counted in packs. */
  readonly packCounts: PackCounts;
  readonly drafts: Drafts;
  /** Who counted, by user id. */
  readonly people: Readonly<Record<string, string>>;
  /** The viewer's user id. */
  readonly self: string;
  readonly flash: string | null;
  readonly blind: boolean;
  readonly closed: boolean;
  readonly infoOf: (line: SheetLine) => LineInfo;
  readonly lineActions: LineActions;
  readonly onShowMore: () => void;
  readonly onShowEarlier: () => void;
  /** Clears the search and the view, when either narrows the lines. */
  readonly onShowAll?: (() => void) | undefined;
  readonly actions?: ReactNode;
}) {
  const more = lines.length - start - shown;
  return (
    <ErpSection title="Lines" count={lines.length} collapsible={false} actions={actions} landmark>
      {start > 0 && (
        <Btn variant="ghost" size="sm" onClick={onShowEarlier}>
          Show earlier lines
        </Btn>
      )}
      <div className="overflow-x-auto">
        <table className="w-full border-collapse">
          <caption className="sr-only">Count sheet</caption>
          <thead>
            <tr className="border-b border-edge bg-panel2">
              <th scope="col" className={cn(HEAD, 'text-start')}>
                Item
              </th>
              {!blind && (
                <th scope="col" className={cn(HEAD, 'text-end')}>
                  Books
                </th>
              )}
              <th scope="col" className={cn(HEAD, 'w-32 text-end')}>
                Counted
              </th>
              {!blind && (
                <>
                  <th scope="col" className={cn(HEAD, 'text-end')}>
                    Difference
                  </th>
                  <th scope="col" className="w-10 px-2 py-2">
                    <span className="sr-only">Same as the books</span>
                  </th>
                </>
              )}
            </tr>
          </thead>
          <tbody>
            {lines.slice(start, start + shown).map((line) => (
              <CountLineRow
                key={line.key}
                line={line}
                item={infoOf(line)}
                raw={entries[line.key] ?? ''}
                packs={packCounts[line.key]}
                draft={drafts.get(line.key)}
                by={people[line.stored?.by ?? ''] ?? ''}
                mine={Boolean(self) && line.stored?.by === self}
                flash={flash === line.key}
                blind={blind}
                closed={closed}
                actions={lineActions}
              />
            ))}
          </tbody>
        </table>
      </div>
      {lines.length === 0 &&
        (query.trim() && onShowAll ? (
          <NoMatches
            query={query}
            onClear={onShowAll}
            clearLabel="Show every line"
            title={`No line matches “${query.trim()}”`}
            hint="Clear the search or show every line."
            bare
          />
        ) : (
          <EmptyState
            title={
              view === 'issues'
                ? 'No issues to resolve'
                : view === 'differences'
                  ? 'No differences so far'
                  : 'Every line is counted'
            }
            hint={
              view === 'issues'
                ? 'Invalid quantities and counts that need a decision show here.'
                : view === 'differences'
                  ? 'Counted lines that differ from the books show here.'
                  : 'Nothing is left to count.'
            }
            action={
              onShowAll ? (
                <Btn variant="quiet" onClick={onShowAll}>
                  Show every line
                </Btn>
              ) : undefined
            }
          />
        ))}
      {more > 0 && (
        <div className="border-t border-edge px-3 py-2 text-center">
          <Btn variant="ghost" size="sm" onClick={onShowMore}>
            {`Show ${formatCount(Math.min(more, SHOWN_STEP))} more of ${formatCount(more)}`}
          </Btn>
        </div>
      )}
    </ErpSection>
  );
}

/** How far the count has got; a blind sheet keeps the differences to itself. */
export function CountProgress({
  summary,
  blind,
}: {
  readonly summary: CountSummary;
  readonly blind: boolean;
}) {
  return (
    <KpiRow label="Count progress">
      <StatTile
        label="Counted"
        value={`${formatCount(summary.counted)} / ${formatCount(summary.lines)}`}
        hint={summary.invalid > 0 ? `${formatCount(summary.invalid)} not a quantity` : 'Lines'}
        tone={summary.invalid > 0 ? 'bad' : 'neutral'}
        footer={
          <Meter
            value={summary.counted}
            max={Math.max(1, summary.lines)}
            tone="accent"
            height={4}
            label={`${formatCount(summary.counted)} of ${countOf(summary.lines, 'line')} counted`}
          />
        }
      />
      <StatTile
        label="Differences"
        value={blind ? '—' : formatCount(summary.differences)}
        hint={blind ? 'Hidden with the book quantities' : 'Counted lines that do not match'}
        tone={blind ? 'neutral' : summary.differences > 0 ? 'warn' : 'good'}
      />
      <StatTile
        label="Found more"
        value={blind ? '—' : `+${formatQuantity(summary.unitsOver)}`}
        hint="Units over the books"
        tone={!blind && summary.unitsOver > 0 ? 'warn' : 'neutral'}
      />
      <StatTile
        label="Missing"
        value={blind ? '—' : `−${formatQuantity(summary.unitsShort)}`}
        hint="Units short of the books"
        tone={!blind && summary.unitsShort > 0 ? 'bad' : 'neutral'}
      />
    </KpiRow>
  );
}

/**
 * Scan to add one, find a line, pick which lines show, fill the blanks, and add
 * an item the books do not expect. A
 * blind sheet offers neither the differences view nor filling blanks from the
 * books, since both would show the book quantities.
 */
export function CountSheetToolbar({
  scan,
  onScanChange,
  onScan,
  canScan,
  locateOnly,
  onLocateOnly,
  issues,
  onNextBlank,
  query,
  onQueryChange,
  summary,
  view,
  blind,
  onViewChange,
  onFillBlanks,
  onAddItem,
}: {
  readonly scan: string;
  readonly onScanChange: (value: string) => void;
  readonly onScan: () => void;
  readonly canScan: boolean;
  readonly locateOnly: boolean;
  readonly onLocateOnly: (value: boolean) => void;
  readonly issues: number;
  readonly onNextBlank: () => void;
  readonly query: string;
  readonly onQueryChange: (value: string) => void;
  readonly summary: CountSummary;
  readonly view: CountView;
  readonly blind: boolean;
  readonly onViewChange: (view: CountView) => void;
  readonly onFillBlanks: () => void;
  readonly onAddItem: () => void;
}) {
  const views: { value: CountView; label: string; count: number; tone?: 'warn' }[] = [
    { value: '', label: 'All', count: summary.lines },
    {
      value: 'uncounted',
      label: 'Not counted',
      count: summary.lines - summary.counted - summary.invalid,
    },
  ];
  if (!blind) {
    views.push({
      value: 'differences',
      label: 'Differences',
      count: summary.differences,
      tone: 'warn',
    });
  }
  if (issues > 0 || view === 'issues') {
    views.push({ value: 'issues', label: 'Issues', count: issues, tone: 'warn' });
  }
  return (
    <ErpToolbar
      label="Count sheet tools"
      sticky
      start={
        <>
          <form
            className="relative min-w-0 flex-1 basis-56 sm:max-w-72"
            onSubmit={(e) => {
              e.preventDefault();
              onScan();
            }}
          >
            <ScanLineIcon
              aria-hidden="true"
              className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
            />
            <input
              className={cn(INPUT_CLS, 'ps-8')}
              aria-label={
                locateOnly ? 'Scan a barcode to locate a line' : 'Scan a barcode to add one'
              }
              placeholder={locateOnly ? 'Scan to locate' : 'Scan a barcode: +1'}
              value={scan}
              onChange={(e) => onScanChange(e.target.value)}
              disabled={!canScan}
            />
          </form>
          <ErpSwitch label="Locate only" checked={locateOnly} onChange={onLocateOnly} />
          <SearchField
            value={query}
            onChange={onQueryChange}
            label="Find a line"
            placeholder="Name, SKU, bin or barcode"
            onClear={() => onQueryChange('')}
            clearLabel="Clear line search"
            className="min-w-0 flex-1 basis-48 sm:max-w-64"
            slashFocus
          />
          <Segments label="Show" options={views} value={view} onChange={onViewChange} />
        </>
      }
      end={
        <>
          <Btn
            variant="ghost"
            size="sm"
            icon={<ArrowDownIcon className="size-3.5" />}
            disabled={summary.counted + summary.invalid === summary.lines}
            onClick={onNextBlank}
          >
            Next blank
          </Btn>
          {!blind && (
            <Btn
              variant="ghost"
              size="sm"
              icon={<EqualIcon className="size-3.5" />}
              disabled={summary.counted + summary.invalid === summary.lines}
              onClick={onFillBlanks}
            >
              Blanks match the books
            </Btn>
          )}
          <Btn
            variant="ghost"
            size="sm"
            icon={<PackagePlusIcon className="size-3.5" />}
            onClick={onAddItem}
          >
            Add a found item
          </Btn>
        </>
      }
    />
  );
}
