import { useState } from 'react';
import { ClockIcon, FileQuestionIcon, PlusIcon, ScaleIcon, TrophyIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { ErpSection, ErpSwitch, useExpandSection } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { chipTone, optionOf, QUOTE_STATUSES } from '../lib/options';
import type { Comparison, QuoteColumn, RfqLine } from '../lib/quoteCompare';
import { LOG_QUOTE_ANCHOR, LOG_QUOTE_SECTION } from './LogQuote';
import { PanelFailed, PanelLink, PanelSkeleton } from './parts';
import './quoteComparison.css';

const CELL = 'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.4rem)]';
const BEST_BG = 'bg-[var(--eh-soft,var(--surface-2))]';

function quoteStatus(quote: ErpRecord) {
  return optionOf(QUOTE_STATUSES, str(quote['status'])) ?? QUOTE_STATUSES[0];
}

/**
 * An RFQ's quotations side by side: unit price (and, unless the viewer hides
 * them, line totals) per RFQ line, the cheapest offer per line and overall,
 * lead times, validity, and an award button per received quote.
 */
export function QuoteCompareTable({
  ready,
  error,
  onRetry,
  comparison,
  invitedCount,
  currency,
  lineName,
  supplierName,
  canAward,
  busy,
  onAward,
  canLogQuote,
  recordPath,
}: {
  /** The RFQ and its quotes have loaded. */
  readonly ready: boolean;
  /** The quotes did not load. */
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly comparison: Comparison;
  readonly invitedCount: number;
  readonly currency: string | undefined;
  readonly lineName: (line: RfqLine) => string;
  readonly supplierName: (quote: ErpRecord) => string;
  readonly canAward: boolean;
  readonly busy: boolean;
  readonly onAward: (column: QuoteColumn) => void;
  /** The quote form is on the page, below. */
  readonly canLogQuote: boolean;
  /** The RFQ record, where its lines and suppliers are set; undefined when the viewer cannot edit it. */
  readonly recordPath: string | undefined;
}) {
  const [lineTotals, setLineTotals] = useScreenPref<boolean>('line-totals', true);
  const expandSection = useExpandSection();
  const { lines, columns: offers, cheapestId, fastestId, bestPrice } = comparison;
  const [quoteId, setQuoteId] = useState('');
  const [order, setOrder] = useState('received');
  const [currentOnly, setCurrentOnly] = useState(false);
  const eligible = (offer: QuoteColumn) => offer.current && offer.priced === lines.length;
  const visible = currentOnly ? offers.filter(eligible) : [...offers];
  if (order !== 'received') {
    const rank = (offer: QuoteColumn) =>
      eligible(offer) ? (order === 'total' ? offer.total : (offer.leadTime ?? Infinity)) : Infinity;
    visible.sort((a, b) => rank(a) - rank(b));
  }
  const several = offers.length > 1;
  const focused = several ? visible.find((offer) => offer.id === quoteId) : undefined;
  const columns = focused ? [focused] : visible;
  const lowest = offers.find((offer) => offer.id === cheapestId);
  const bestColumn = (column: QuoteColumn) => column.id === cheapestId && BEST_BG;
  const recordLink = recordPath ? (
    <PanelLink to={recordPath}>Open the RFQ record</PanelLink>
  ) : undefined;

  return (
    <ErpSection
      id="side-by-side"
      title="Side by side"
      icon={ScaleIcon}
      count={ready ? offers.length : undefined}
      description="The lowest complete quote is shaded. Rankings exclude expired and rejected offers."
      landmark
      actions={
        ready && offers.length > 0 && lines.length > 0 ? (
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            {several && (
              <select
                aria-label="Show supplier quote"
                className={cn(INPUT_CLS, 'erp-quote-filter')}
                value={focused?.id ?? ''}
                onChange={(event) => setQuoteId(event.target.value)}
                data-print="hide"
              >
                <option value="">All supplier quotes</option>
                {visible.map((offer) => (
                  <option key={offer.id} value={offer.id}>
                    {[supplierName(offer.quote), str(offer.quote['quote_number'])]
                      .filter(Boolean)
                      .join(' · ')}
                  </option>
                ))}
              </select>
            )}
            {several && (
              <select
                aria-label="Sort supplier quotes"
                className={cn(INPUT_CLS, 'erp-quote-filter')}
                value={order}
                onChange={(event) => setOrder(event.target.value)}
                data-print="hide"
              >
                <option value="received">Newest first</option>
                <option value="total">Lowest total first</option>
                <option value="lead">Shortest lead time first</option>
              </select>
            )}
            <ErpSwitch
              label="Current, complete only"
              checked={currentOnly}
              onChange={(checked) => {
                setCurrentOnly(checked);
                setQuoteId('');
              }}
            />
            <ErpSwitch label="Line totals" checked={lineTotals} onChange={setLineTotals} />
          </div>
        ) : undefined
      }
    >
      {error ? (
        <PanelFailed what="the quotes" error={error} onRetry={onRetry} />
      ) : !ready ? (
        <PanelSkeleton className="h-48" />
      ) : lines.length === 0 ? (
        <EmptyState
          icon={<FileQuestionIcon />}
          title="This RFQ asks for nothing yet"
          hint="Add its lines on the RFQ record."
          action={recordLink}
        />
      ) : columns.length === 0 && offers.length > 0 ? (
        <EmptyState
          icon={<FileQuestionIcon />}
          title="No current, complete quotes"
          action={<Btn onClick={() => setCurrentOnly(false)}>Show all quotes</Btn>}
        />
      ) : columns.length === 0 ? (
        <EmptyState
          icon={<FileQuestionIcon />}
          title="No quotes yet"
          hint={
            invitedCount
              ? 'Log the quotes suppliers send back below; they line up here to compare.'
              : 'Name the suppliers to ask on the RFQ record first.'
          }
          action={
            !invitedCount ? (
              recordLink
            ) : canLogQuote ? (
              <Btn
                size="xs"
                icon={<PlusIcon className="size-3" />}
                onClick={() => expandSection(LOG_QUOTE_SECTION, LOG_QUOTE_ANCHOR)}
              >
                Log a quote
              </Btn>
            ) : undefined
          }
        />
      ) : (
        <div
          className={cn(focusRing, 'erp-quote-comparison')}
          role="region"
          aria-label="Supplier quote comparison"
          tabIndex={0}
        >
          <table className="w-full border-separate border-spacing-0">
            <caption className="sr-only">
              {lineTotals ? 'Unit prices and line totals per supplier' : 'Unit prices per supplier'}
            </caption>
            <thead>
              <tr className="border-b border-edge align-top">
                <th scope="col" className={cn(chromeText.xs, CELL, 'text-start text-ink3')}>
                  Line
                </th>
                {columns.map((col) => {
                  const qs = quoteStatus(col.quote);
                  return (
                    <th
                      key={col.id}
                      scope="col"
                      className={cn(CELL, 'text-end font-normal', bestColumn(col))}
                    >
                      <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>
                        {supplierName(col.quote)}
                      </span>
                      <span className={cn(chromeText.xs, 'block text-ink3')}>
                        {str(col.quote['quote_number']) || 'Quote'}
                      </span>
                      <span className="mt-1 flex flex-wrap justify-end gap-1">
                        <Chip tone={chipTone(qs?.tone)} icon={null}>
                          {qs?.label ?? 'Received'}
                        </Chip>
                        {col.id === cheapestId && several && (
                          <Chip tone="good" icon={null}>
                            Lowest
                          </Chip>
                        )}
                        {col.id === fastestId && (
                          <Chip tone="accent" icon={<ClockIcon className="size-3" />}>
                            Fastest
                          </Chip>
                        )}
                      </span>
                    </th>
                  );
                })}
              </tr>
            </thead>
            <tbody>
              {lines.map((line) => (
                <tr key={line.key} className="border-b border-edge">
                  <th scope="row" className={cn(CELL, 'text-start font-normal')}>
                    <span className={cn(chromeText.sm, 'block text-ink')}>{lineName(line)}</span>
                    <span className={cn(chromeText.xs, 'block text-ink3')}>
                      {`× ${formatQuantity(line.quantity)}`}
                    </span>
                  </th>
                  {columns.map((col) => {
                    const price = col.prices.get(line.key);
                    const best =
                      col.current && price !== undefined && price === bestPrice.get(line.key);
                    return (
                      <td key={col.id} className={cn(CELL, 'erp-num', bestColumn(col))}>
                        {price === undefined ? (
                          <span className={cn(chromeText.xs, 'text-ink3')}>Not quoted</span>
                        ) : (
                          <>
                            <span
                              className={cn(
                                chromeText.sm,
                                'block font-medium',
                                best && several ? 'text-good' : 'text-ink',
                              )}
                            >
                              {formatMoney(price, currency)}
                            </span>
                            {lineTotals && (
                              <span className={cn(chromeText.xs, 'block text-ink3')}>
                                {formatMoney(price * line.quantity, currency)}
                              </span>
                            )}
                          </>
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
            <tfoot>
              <tr className="border-b border-edge">
                <th
                  scope="row"
                  className={cn(chromeText.sm, CELL, 'text-start font-semibold text-ink')}
                >
                  Total
                </th>
                {columns.map((col) => (
                  <td
                    key={col.id}
                    className={cn(
                      chromeText.sm,
                      CELL,
                      'erp-num font-semibold text-ink',
                      bestColumn(col),
                    )}
                  >
                    {formatMoney(col.total, currency)}
                    {lowest && eligible(col) && col.total > lowest.total && (
                      <span className={cn(chromeText.xs, 'block font-normal text-ink2')}>
                        {formatMoney(col.total - lowest.total, currency)} above lowest
                      </span>
                    )}
                    {col.priced < lines.length && (
                      <span className={cn(chromeText.xs, 'block font-normal text-warn')}>
                        {`${formatCount(col.priced)} of ${countOf(lines.length, 'line')}`}
                      </span>
                    )}
                  </td>
                ))}
              </tr>
              <tr className="border-b border-edge">
                <th scope="row" className={cn(chromeText.xs, CELL, 'text-start text-ink3')}>
                  Lead time
                </th>
                {columns.map((col) => (
                  <td key={col.id} className={cn(chromeText.sm, CELL, 'erp-num text-ink2')}>
                    {col.leadTime === null ? '—' : countOf(col.leadTime, 'day')}
                  </td>
                ))}
              </tr>
              <tr className="border-b border-edge">
                <th scope="row" className={cn(chromeText.xs, CELL, 'text-start text-ink3')}>
                  Valid until
                </th>
                {columns.map((col) => (
                  <td
                    key={col.id}
                    className={cn(
                      chromeText.sm,
                      CELL,
                      'erp-num',
                      col.expired ? 'text-bad' : 'text-ink2',
                    )}
                  >
                    {isoDayOf(col.quote['valid_until']) ? (
                      <Timestamp value={col.quote['valid_until']} show="day" />
                    ) : (
                      '—'
                    )}
                    {col.expired && <span className={cn(chromeText.xs, 'block')}>Expired</span>}
                  </td>
                ))}
              </tr>
              {columns.some((col) => str(col.quote['notes'])) && (
                <tr className="border-b border-edge">
                  <th scope="row" className={cn(chromeText.xs, CELL, 'text-start text-ink3')}>
                    Supplier notes
                  </th>
                  {columns.map((col) => (
                    <td
                      key={col.id}
                      className={cn(
                        chromeText.sm,
                        CELL,
                        'whitespace-pre-wrap break-words text-ink2',
                      )}
                    >
                      {str(col.quote['notes']) || '—'}
                    </td>
                  ))}
                </tr>
              )}
              {canAward && (
                <tr data-print="hide">
                  <th scope="row" className={CELL}>
                    <span className="sr-only">Award</span>
                  </th>
                  {columns.map((col) => (
                    <td key={col.id} className={cn(CELL, 'text-end')}>
                      {str(col.quote['status']) === 'received' && col.priced === lines.length && (
                        <Btn
                          variant={col.id === cheapestId ? 'primary' : 'ghost'}
                          className="min-h-10"
                          disabled={busy}
                          aria-label={`Award to ${supplierName(col.quote)}`}
                          icon={<TrophyIcon className="size-3.5" />}
                          onClick={() => onAward(col)}
                        >
                          Award
                        </Btn>
                      )}
                    </td>
                  ))}
                </tr>
              )}
            </tfoot>
          </table>
        </div>
      )}
    </ErpSection>
  );
}
