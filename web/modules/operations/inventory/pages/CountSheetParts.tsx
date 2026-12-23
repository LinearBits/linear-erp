import type { KeyboardEvent, ReactNode } from 'react';
import { Equal, ScanLine } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, INPUT_CLS, Meter } from '@linearbits/sdk/ui';
import { countOf, formatCount, formatQuantity } from '@erp/kit/format';
import { BinNote } from '@erp/components/BinNote';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { CELL } from '../components/links';
import {
  canMatchBooks,
  parseCounted,
  variance,
  type CountLine,
  type CountSummary,
  type CountView,
  type Entries,
} from '../lib/countSheet';
import type { PackCount, PackCounts } from '../lib/countPacks';
import type { LineInfo } from '../lib/countSheetLoad';
import { CountCell } from './CountCell';

const HEAD = cn(chromeText.xs, CELL, 'font-medium text-ink3');

/** Lines rendered at a time; the rest load on request. */
export const SHOWN_STEP = 150;

function DiffCell({
  expected,
  raw,
}: {
  readonly expected: number;
  readonly raw: string | undefined;
}) {
  const value = parseCounted(raw);
  if (value === undefined) return <span className="text-ink3">—</span>;
  if (value === null) return <span className="text-bad">Not a quantity</span>;
  const diff = variance(expected, value);
  if (diff === 0) return <span className="text-good">Matches</span>;
  return (
    <span className={cn('font-semibold', diff > 0 ? 'text-warn' : 'text-bad')}>
      {`${diff > 0 ? '+' : '−'}${formatQuantity(Math.abs(diff))}`}
    </span>
  );
}

/**
 * The count sheet's lines: what the books expect, the counted entry, and the
 * difference. A blind sheet hides the books (and what gives them away) so the
 * counter counts the shelf, not the screen.
 */
export function CountSheetTable({
  lines,
  shown,
  view,
  entries,
  flash,
  blind,
  query,
  infoOf,
  registerInput,
  packCounts,
  onEntry,
  onPacks,
  onKeyDown,
  onSame,
  onShowMore,
  onShowAll,
  actions,
}: {
  /** The lines the view and search leave. */
  readonly lines: readonly CountLine[];
  /** How many of them are rendered. */
  readonly shown: number;
  readonly view: CountView;
  /** The search narrowing the lines. */
  readonly query: string;
  readonly entries: Entries;
  readonly flash: string | null;
  readonly blind: boolean;
  readonly infoOf: (line: CountLine) => LineInfo;
  readonly registerInput: (key: string, el: HTMLInputElement | null) => void;
  /** The lines counted in packs. */
  readonly packCounts: PackCounts;
  readonly onEntry: (key: string, value: string) => void;
  readonly onPacks: (key: string, packs: PackCount) => void;
  readonly onKeyDown: (event: KeyboardEvent<HTMLInputElement>, key: string) => void;
  readonly onSame: (line: CountLine) => void;
  readonly onShowMore: () => void;
  /** Clears the search and the view, when either narrows the lines. */
  readonly onShowAll?: (() => void) | undefined;
  readonly actions?: ReactNode;
}) {
  const more = lines.length - shown;
  return (
    <ErpSection title="Lines" count={lines.length} collapsible={false} actions={actions} landmark>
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
            {lines.slice(0, shown).map((line) => {
              const item = infoOf(line);
              const raw = entries[line.key];
              return (
                <tr
                  key={line.key}
                  className={cn(
                    'border-b border-edge transition-colors last:border-b-0 motion-reduce:transition-none',
                    flash === line.key && 'bg-[var(--eh-soft,var(--surface-2))]',
                  )}
                >
                  <th scope="row" className={cn(CELL, 'text-start font-normal')}>
                    <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                      {item.name}
                      {item.variant && <span className="text-ink3">{` · ${item.variant}`}</span>}
                    </span>
                    {item.sku && (
                      <span className={cn(chromeText.xs, 'block font-mono text-ink3')}>
                        {item.sku}
                      </span>
                    )}
                    <BinNote bin={item.bin} className="block" />
                  </th>
                  {!blind && (
                    <td className={cn(chromeText.sm, CELL, 'erp-num text-ink2')}>
                      {formatQuantity(line.expected)}
                      {line.unit && <span className="text-ink3">{` ${line.unit}`}</span>}
                    </td>
                  )}
                  <td className="px-[var(--erp-cell-x,0.625rem)] py-1 text-end">
                    <CountCell
                      label={`${item.name}${item.variant ? ` ${item.variant}` : ''}`}
                      own={line.unit}
                      raw={raw ?? ''}
                      units={item.packs}
                      packs={packCounts[line.key]}
                      inputRef={(el) => registerInput(line.key, el)}
                      onEntry={(value) => onEntry(line.key, value)}
                      onPacks={(packs) => onPacks(line.key, packs)}
                      onKeyDown={(e) => onKeyDown(e, line.key)}
                    />
                  </td>
                  {!blind && (
                    <>
                      <td className={cn(chromeText.sm, CELL, 'erp-num')}>
                        <DiffCell expected={line.expected} raw={raw} />
                      </td>
                      <td className="px-2 py-1 text-center">
                        <Btn
                          variant="quiet"
                          size="xs"
                          aria-label={`${item.name}: same as the books`}
                          title="Same as the books"
                          icon={<Equal className="size-3.5" />}
                          disabled={!canMatchBooks(line)}
                          onClick={() => onSame(line)}
                        />
                      </td>
                    </>
                  )}
                </tr>
              );
            })}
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
            title={view === 'differences' ? 'No differences so far' : 'Every line is counted'}
            hint={
              view === 'differences'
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
 * Scan to add one, find a line, pick which lines show, and fill the blanks. A
 * blind sheet offers neither the differences view nor filling blanks from the
 * books, since both would show the book quantities.
 */
export function CountSheetToolbar({
  scan,
  onScanChange,
  onScan,
  canScan,
  query,
  onQueryChange,
  summary,
  view,
  blind,
  onViewChange,
  onFillBlanks,
}: {
  readonly scan: string;
  readonly onScanChange: (value: string) => void;
  readonly onScan: () => void;
  readonly canScan: boolean;
  readonly query: string;
  readonly onQueryChange: (value: string) => void;
  readonly summary: CountSummary;
  readonly view: CountView;
  readonly blind: boolean;
  readonly onViewChange: (view: CountView) => void;
  readonly onFillBlanks: () => void;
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
            <ScanLine
              aria-hidden="true"
              className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
            />
            <input
              className={cn(INPUT_CLS, 'ps-8')}
              aria-label="Scan a barcode to add one"
              placeholder="Scan a barcode: +1"
              value={scan}
              onChange={(e) => onScanChange(e.target.value)}
              disabled={!canScan}
            />
          </form>
          <SearchField
            value={query}
            onChange={onQueryChange}
            label="Find a line"
            placeholder="Name or SKU"
            className="min-w-0 flex-1 basis-48 sm:max-w-64"
            slashFocus
          />
          <Segments label="Show" options={views} value={view} onChange={onViewChange} />
        </>
      }
      end={
        blind ? undefined : (
          <Btn
            variant="ghost"
            size="sm"
            icon={<Equal className="size-3.5" />}
            disabled={summary.counted + summary.invalid === summary.lines}
            onClick={onFillBlanks}
          >
            Blanks match the books
          </Btn>
        )
      }
    />
  );
}
