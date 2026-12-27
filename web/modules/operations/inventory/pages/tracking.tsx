import {
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Skeleton,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatDate, showingOf } from '@erp/kit/format';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpGrid } from '@erp/components/PageKit';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

/** A string field of a record as stored (untrimmed), or '' for anything else. */
export function text(record: ErpRecord, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value : '';
}

/** Serial numbers of `productId` available in `warehouseId`, ticked one per unit leaving it. */
export function SerialSelect({
  productId,
  variantId = '',
  warehouseId,
  selected,
  onChange,
}: {
  readonly productId: string;
  /** The size or colour moved: only its serials are offered. */
  readonly variantId?: string;
  readonly warehouseId: string;
  readonly selected: readonly string[];
  readonly onChange: (serials: readonly string[]) => void;
}) {
  const serials = useErpResource(
    `entity:SerialNumber:pick:${productId}:${variantId}:${warehouseId}`,
    (signal) =>
      collectPages((page, size) =>
        listEntities('SerialNumber', {
          page,
          size,
          filter: {
            product_id: productId,
            ...(variantId ? { product_variant_id: variantId } : {}),
            warehouse_id: warehouseId,
            status: 'available',
          },
          signal,
        }),
      ),
  );
  const rows = serials.data?.items ?? [];
  const toggle = (serial: string, on: boolean) =>
    onChange(on ? [...selected, serial] : selected.filter((s) => s !== serial));

  return (
    <fieldset className="flex flex-col gap-1">
      <legend className={cn(chromeText.xs, 'mb-1 text-ink3')}>
        {`Serial numbers (${formatCount(selected.length)} chosen; one per unit)`}
      </legend>
      {serials.loading && !serials.data && (
        <Skeleton className="h-8" ariaLabel="Loading serial numbers" />
      )}
      {serials.error && !serials.data && (
        <LoadFailed
          what="serial numbers"
          error={serials.error}
          onRetry={serials.reload}
          retryLabel="Retry"
        />
      )}
      {serials.data && rows.length === 0 && (
        <p className={cn(chromeText.xs, 'text-warn')}>
          No serial number of this item is available in this warehouse.
        </p>
      )}
      {serials.data?.truncated && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {`${showingOf(rows.length, serials.data.total, 'serial number')} of this warehouse.`}
        </p>
      )}
      <div className="flex max-h-40 flex-wrap gap-x-4 gap-y-1 overflow-y-auto">
        {rows.map((row) => {
          const serial = text(row, 'serial');
          return (
            <label
              key={String(row.id)}
              className={cn(chromeText.sm, 'flex items-center gap-1.5 font-mono text-ink2')}
            >
              <input
                type="checkbox"
                className="size-4 accent-[var(--accent)]"
                checked={selected.includes(serial)}
                onChange={(e) => toggle(serial, e.target.checked)}
              />
              {serial}
            </label>
          );
        })}
      </div>
    </fieldset>
  );
}

/** New serial numbers coming into stock, one per line. */
export function SerialEntry({
  value,
  error,
  onChange,
}: {
  readonly value: string;
  readonly error?: string | undefined;
  readonly onChange: (value: string) => void;
}) {
  return (
    <Field label="Serial numbers" required hint="One per line, one per unit." error={error}>
      <TextArea
        rows={3}
        className="font-mono"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}

export function parseSerials(value: string): readonly string[] {
  return value
    .split(/[\n,]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

/**
 * The batch a quantity moves in or out of. Leaving stock it must be an
 * existing batch; coming in it may be new, with an optional expiry date.
 */
export function BatchInput({
  productId,
  incoming,
  value,
  expiry,
  error,
  onChange,
  onExpiryChange,
}: {
  readonly productId: string;
  readonly incoming: boolean;
  readonly value: string;
  readonly expiry?: string | undefined;
  readonly error?: string | undefined;
  readonly onChange: (batch: string) => void;
  readonly onExpiryChange?: ((expiry: string) => void) | undefined;
}) {
  // Soonest expiry first, the batch to send or write off first.
  const batches = useErpResource(`entity:Batch:pick:${productId}`, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('Batch', {
          page,
          size,
          sort: 'expiry_date',
          filter: { product_id: productId },
          signal,
        }),
      { maxPages: 10 },
    ),
  );
  const rows = (batches.data?.items ?? []).filter(
    (row) => incoming || text(row, 'status') !== 'depleted',
  );
  const cutOff = batches.data?.truncated && (
    <p className={cn(chromeText.xs, 'text-warn')}>
      {`Only the first ${formatCount(batches.data.items.length)} batches by expiry are listed.`}
    </p>
  );
  const listId = `batches-${productId}`;

  const failed = batches.error && !batches.data && (
    <LoadFailed
      what="batches"
      error={batches.error}
      onRetry={batches.reload}
      retryLabel="Retry"
      className="col-span-full"
    />
  );

  if (!incoming) {
    return (
      <>
        <Field label="Batch" required error={error}>
          <select
            className={INPUT_CLS}
            value={value}
            required
            onChange={(e) => onChange(e.target.value)}
          >
            <option value="">Choose…</option>
            {rows.map((row) => {
              const number = text(row, 'batch_number');
              const expires = formatDate(text(row, 'expiry_date').slice(0, 10));
              return (
                <option key={String(row.id)} value={number}>
                  {[number, expires && `expires ${expires}`].filter(Boolean).join(' · ')}
                </option>
              );
            })}
          </select>
        </Field>
        {cutOff}
        {failed}
      </>
    );
  }
  return (
    <ErpGrid min="14rem" fit>
      <Field label="Batch" required hint="An existing batch, or a new number." error={error}>
        <TextInput
          placeholder="LOT-2406"
          list={listId}
          value={value}
          required
          autoComplete="off"
          onChange={(e) => onChange(e.target.value)}
        />
      </Field>
      <datalist id={listId}>
        {rows.map((row) => (
          <option key={String(row.id)} value={text(row, 'batch_number')} />
        ))}
      </datalist>
      {onExpiryChange && (
        <Field label="Expires">
          <TextInput
            type="date"
            value={expiry ?? ''}
            onChange={(e) => onExpiryChange(e.target.value)}
          />
        </Field>
      )}
      {cutOff}
      {failed}
    </ErpGrid>
  );
}
