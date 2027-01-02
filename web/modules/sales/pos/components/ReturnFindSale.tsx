import { useEffect, useId, useRef, useState } from 'react';
import { ReceiptTextIcon, SearchIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  focusRing,
  Skeleton,
  TextInput,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatDateTime, formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { BarcodeScanButton } from '@erp/components/BarcodeScanDialog';
import { LoadFailed, StatusChip } from '@erp/components/CommerceBlocks';
import { saleStatusOption } from './ReceiptSheet';

const SALE_FIELDS = [
  'id',
  'sale_number',
  'invoice_number',
  'sale_date',
  'customer_id',
  'customer_name',
  'total',
  'status',
  'currency',
];

function receiptNumbers(sale: ErpRecord): string[] {
  return [
    ...new Set(
      [sale['sale_number'], sale['invoice_number']]
        .map((value) => String(value ?? '').trim())
        .filter(Boolean),
    ),
  ];
}

function SaleRow({
  sale,
  currency,
  onPick,
}: {
  readonly sale: ErpRecord;
  readonly currency: string;
  readonly onPick: () => void;
}) {
  const numbers = receiptNumbers(sale);
  const code = typeof sale['currency'] === 'string' ? sale['currency'].trim() : '';
  return (
    <li>
      <button
        tabIndex={0}
        type="button"
        onClick={onPick}
        className={cn(
          focusRing,
          'flex min-h-10 w-full items-center gap-3 rounded-md px-3 py-2 text-start hover:bg-panel2',
        )}
      >
        <ReceiptTextIcon aria-hidden="true" className="size-4 shrink-0 text-ink3" />
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'block truncate font-mono text-ink')}>
            {numbers.join(' · ') || 'Sale'}
          </span>
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
            {[
              formatDateTime(sale['sale_date']),
              String(sale['customer_name'] ?? '') || 'Walk-in customer',
            ]
              .filter(Boolean)
              .join(' · ')}
          </span>
        </span>
        <StatusChip option={saleStatusOption(sale['status'])} />
        <span className={cn(chromeText.sm, 'erp-num w-20 text-ink')}>
          {formatMoney(Number(sale['total']) || 0, code || currency || undefined)}
        </span>
      </button>
    </li>
  );
}

/** Finds the sale on a receipt: by its number, or among this till's latest sales. */
export function FindSale({
  session,
  currency,
  onPick,
}: {
  readonly session: ErpRecord;
  readonly currency: string;
  readonly onPick: (id: string) => void;
}) {
  const inputId = useId();
  const [text, setText] = useState('');
  const [query, setQuery] = useState('');
  const autoPickedRef = useRef('');
  const results = useErpResource(query ? `entity:Sale:pos-return-find:${query}` : null, (signal) =>
    listEntities('Sale', {
      q: query,
      searchFields: ['sale_number', 'invoice_number'],
      sort: '-sale_date',
      size: 8,
      fields: SALE_FIELDS,
      signal,
    }),
  );
  const recent = useErpResource(`entity:Sale:pos-return-recent:${String(session.id)}`, (signal) =>
    listEntities('Sale', {
      filter: { session_id: session.id },
      sort: '-sale_date',
      size: 8,
      fields: SALE_FIELDS,
      signal,
    }),
  );
  const shown = query ? results : recent;
  const matches = (sale: ErpRecord) =>
    receiptNumbers(sale).some((number) => number.toLowerCase() === query.toLowerCase());
  const items = shown.data?.items ?? [];
  const exact = query ? items.filter(matches) : [];
  const rows = query
    ? [...exact, ...items.filter((sale) => !matches(sale))]
    : items;
  useEffect(() => {
    if (!query || results.loading || autoPickedRef.current === query) return;
    if (rows.length === 1 && exact.length === 1 && typeof exact[0]?.id === 'string') {
      autoPickedRef.current = query;
      onPick(exact[0].id);
    }
  }, [exact, onPick, query, results.loading, rows.length]);
  const heading = query ? `Sales matching “${query}”` : 'Latest sales on this till';

  return (
    <div className="flex flex-col gap-3">
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          const next = text.trim();
          if (next === query) shown.reload();
          else setQuery(next);
        }}
      >
        <Field label="Receipt or invoice number" className="flex-1">
          <TextInput
            id={inputId}
            name="return_receipt_number"
            value={text}
            autoFocus
            autoComplete="off"
            spellCheck={false}
            data-pos-scan=""
            placeholder="Scan or type the number on the receipt"
            onChange={(e) => setText(e.target.value)}
          />
        </Field>
        <BarcodeScanButton
          size="sm"
          label="Scan"
          title="Scan receipt barcode"
          placeholder="Scan receipt or invoice barcode…"
          onScanned={(scanned) => {
            setText(scanned);
            setQuery(scanned);
          }}
        />
        <Btn
          variant="primary"
          type="submit"
          loading={shown.loading}
          icon={<SearchIcon className="size-3.5" />}
        >
          Find
        </Btn>
        {(query || text) && (
          <Btn
            variant="quiet"
            type="button"
            onClick={() => {
              setText('');
              setQuery('');
            }}
          >
            Clear search
          </Btn>
        )}
      </form>
      <h3 className={cn(chromeText.xs, 'm-0 font-semibold tracking-wide text-ink3 uppercase')}>
        {heading}
      </h3>
      {(shown.data ? shown.lastError : shown.error) && (
        <LoadFailed
          quiet
          what={query ? 'the matching sales' : 'this till’s sales'}
          error={shown.data ? shown.lastError : shown.error}
          onRetry={shown.reload}
        />
      )}
      {shown.error && !shown.data ? null : shown.loading && rows.length === 0 ? (
        <div className="flex flex-col gap-1.5">
          {[0, 1, 2].map((i) => (
            <Skeleton
              key={i}
              className="h-10 w-full"
              {...(i === 0 ? { ariaLabel: 'Looking for sales' } : {})}
            />
          ))}
        </div>
      ) : rows.length === 0 ? (
        <EmptyState
          className="py-6"
          icon={<ReceiptTextIcon />}
          title={query ? 'No sale has that number' : 'No sale on this till yet'}
          hint="The number is printed at the top of the receipt."
        />
      ) : (
        <ul aria-label={heading} className="flex flex-col">
          {rows.map((sale) => (
            <SaleRow
              key={String(sale.id)}
              sale={sale}
              currency={currency}
              onPick={() => typeof sale.id === 'string' && onPick(sale.id)}
            />
          ))}
        </ul>
      )}
      {query && shown.data && shown.data.total > rows.length && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          Showing {rows.length} of {shown.data.total} sales. Enter the full number to narrow the
          results.
        </p>
      )}
    </div>
  );
}
