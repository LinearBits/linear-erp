import { useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { SearchIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, currencyMinorUnits, formatQuantity } from '@erp/kit/format';
import { minorInput, toMinor } from '../lib/creditNote';
import { documentLines, pricesIncludeTax } from '../lib/documents';
import './documentPreview.css';

type PreviewMode = 'fit' | 'actual' | 'items';

function usePaperScale() {
  const viewport = useRef<HTMLDivElement>(null);
  const page = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(1);
  useLayoutEffect(() => {
    const frame = viewport.current;
    const paper = page.current;
    if (!frame || !paper) return;
    const resize = () => {
      if (frame.clientWidth && paper.offsetWidth)
        setScale(Math.min(1, frame.clientWidth / paper.offsetWidth));
    };
    resize();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(resize);
    observer.observe(frame);
    return () => observer.disconnect();
  }, []);
  return { viewport, page, scale };
}

/** A printed sheet on screen, scaled to the space it has or at its own size. */
export function PaperFrame({
  actualSize = false,
  children,
}: {
  readonly actualSize?: boolean | undefined;
  readonly children: ReactNode;
}) {
  const { viewport, page, scale } = usePaperScale();
  return (
    <div
      role="region"
      aria-label="Print preview"
      ref={viewport}
      className={cn('min-w-0 overflow-x-auto overscroll-x-contain', focusRing)}
      tabIndex={actualSize ? 0 : undefined}
    >
      <div
        ref={page}
        className="erp-document-preview__page"
        style={{ zoom: actualSize ? 1 : scale }}
      >
        {children}
      </div>
    </div>
  );
}

export function DocumentPreview({
  record,
  title,
  currency,
  total,
  money,
  children,
}: {
  record: ErpRecord;
  title: string;
  currency: string | undefined;
  total: number;
  money: (amount: number) => string;
  children: ReactNode;
}) {
  const [mode, setMode] = useState<PreviewMode>('fit');
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState('all');
  const [sort, setSort] = useState('document');
  const searchRef = useRef<HTMLInputElement>(null);
  const lines = useMemo(() => documentLines(record), [record]);
  const digits = currencyMinorUnits(currency);
  const visible = useMemo(() => {
    const query = search.trim().toLowerCase();
    const matches = lines
      .map((line, index) => ({ ...line, number: index + 1 }))
      .filter((line) => {
        if (filter === 'discounted' && line.discount <= 0) return false;
        if (filter === 'taxed' && line.tax <= 0) return false;
        if (filter === 'free' && line.net !== 0) return false;
        return !query || `${line.name} ${line.detail}`.toLowerCase().includes(query);
      });
    if (sort === 'amount') matches.sort((a, b) => b.net - a.net);
    if (sort === 'quantity') matches.sort((a, b) => b.quantity - a.quantity);
    if (sort === 'name') matches.sort((a, b) => a.name.localeCompare(b.name));
    return matches;
  }, [filter, lines, search, sort]);
  const subtotal = visible.reduce((sum, line) => sum + toMinor(line.net, digits), 0);
  const reset = () => {
    setSearch('');
    setFilter('all');
    searchRef.current?.focus();
  };
  return (
    <div className="erp-document-preview">
      <div className="erp-document-preview__bar">
        <Segments<PreviewMode>
          label="Document view"
          value={mode}
          onChange={setMode}
          options={[
            { value: 'fit', label: 'Fit' },
            { value: 'actual', label: 'Actual size' },
            { value: 'items', label: 'Line items', count: lines.length },
          ]}
        />
        <span className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>
          Document total <strong className="font-semibold text-ink">{money(total)}</strong>
        </span>
      </div>
      <div hidden={mode === 'items'} className="erp-document-preview__paper">
        <PaperFrame actualSize={mode === 'actual'}>{children}</PaperFrame>
      </div>
      {mode === 'items' && (
        <div className={cn(chromeText.sm, 'min-w-0')}>
          {lines.length > 0 && (
            <div className="flex flex-wrap items-center gap-2 border-b border-edge px-3 py-2">
              <div className="relative min-w-0 flex-1 basis-44">
                <SearchIcon
                  aria-hidden="true"
                  className="absolute start-2 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
                />
                <TextInput
                  ref={searchRef}
                  type="search"
                  aria-label="Search line items"
                  placeholder="Search line items"
                  value={search}
                  onChange={(event) => setSearch(event.target.value)}
                  className="ps-7"
                />
              </div>
              <select
                aria-label="Filter line items"
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
                className={cn(INPUT_CLS, 'erp-select w-auto')}
              >
                <option value="all">All items</option>
                <option value="discounted">Discounted</option>
                <option value="taxed">Taxed</option>
                <option value="free">No charge</option>
              </select>
              <select
                aria-label="Sort line items"
                value={sort}
                onChange={(e) => setSort(e.target.value)}
                className={cn(INPUT_CLS, 'erp-select w-auto')}
              >
                <option value="document">Document order</option>
                <option value="amount">Highest amount</option>
                <option value="quantity">Largest quantity</option>
                <option value="name">Item name</option>
              </select>
              <ReportCsvButton
                title={`${title} line items`}
                accessibleLabel="Download visible line items as CSV"
                disabled={visible.length === 0}
                header={[
                  'Line',
                  'Item',
                  'Details',
                  'Quantity',
                  'Unit',
                  'Currency',
                  pricesIncludeTax(lines, currency) ? 'Unit price incl. tax' : 'Unit price',
                  'Line discount',
                  'Before tax',
                  'Tax',
                ]}
                rows={() =>
                  visible.map((line) => [
                    line.number,
                    line.name,
                    line.detail,
                    line.quantity,
                    line.unit,
                    currency,
                    minorInput(toMinor(line.unitPrice, digits), digits),
                    minorInput(toMinor(line.discount, digits), digits),
                    minorInput(toMinor(line.net, digits), digits),
                    minorInput(toMinor(line.tax, digits), digits),
                  ])
                }
              />
              <span role="status" className={cn(chromeText.xs, 'w-full text-ink3 tabular-nums')}>
                {countOf(visible.length, 'item')} · {money(subtotal / 10 ** digits)} before tax
              </span>
            </div>
          )}
          {visible.length > 0 ? (
            <ol aria-label="Document line items" className="divide-y divide-edge">
              {visible.map((line) => (
                <li
                  key={line.number}
                  className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-3 py-3"
                >
                  <div className="min-w-0 flex-1 basis-44">
                    <p className="font-medium text-ink">{line.name}</p>
                    {line.detail && <p className={cn(chromeText.xs, 'text-ink3')}>{line.detail}</p>}
                    <p className={cn(chromeText.xs, 'mt-1 text-ink2 tabular-nums')}>
                      {formatQuantity(line.quantity)}
                      {line.unit ? ` ${line.unit}` : ''} × {money(line.unitPrice)}
                      {line.discount > 0 && ` − ${money(line.discount)} discount`}
                    </p>
                  </div>
                  <span className="font-semibold text-ink tabular-nums">{money(line.net)}</span>
                </li>
              ))}
            </ol>
          ) : (
            <div className="flex flex-wrap items-center justify-center gap-2 px-3 py-8 text-ink2">
              {lines.length ? 'No matching line items.' : 'No lines on this document.'}
              {lines.length > 0 && (
                <Btn variant="ghost" size="sm" onClick={reset}>
                  {filter === 'all' ? 'Clear search' : 'Clear filters'}
                </Btn>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
