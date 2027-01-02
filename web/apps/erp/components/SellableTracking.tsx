import { useEffect, useEffectEvent, useMemo, useRef, useState } from 'react';
import { chromeText, cn, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { formatCount, formatQuantity } from '@erp/kit/format';
import {
  batchLabel,
  type LinePicks,
  type ResolvedPicks,
  type TrackingOptions,
} from '@erp/kit/trackingPicks';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

export interface SellableLine {
  readonly productId: string;
  readonly variantId: string;
  readonly warehouseId: string;
}

interface SellableTrackingResponse {
  readonly tracks_serials: boolean;
  readonly tracks_batches: boolean;
  readonly serials: readonly { readonly serial_number: string }[] | null;
  readonly serial_count: number;
  readonly batches:
    | readonly {
        readonly batch_number: string;
        readonly expiry_date: string;
        readonly quantity: number;
      }[]
    | null;
}

export function sellableLineKey(line: SellableLine): string {
  return `${line.productId}|${line.variantId}|${line.warehouseId}`;
}

async function loadSellable(
  line: SellableLine,
  search: string,
  signal: AbortSignal,
): Promise<TrackingOptions> {
  const found = await callErpFunction<SellableTrackingResponse>(
    'getSellableTracking',
    {
      product_id: line.productId,
      variant_id: line.variantId,
      warehouse_id: line.warehouseId,
      search,
    },
    signal,
  );
  return {
    serials: found.tracks_serials ? (found.serials ?? []).map((s) => s.serial_number) : null,
    serialCount: found.serial_count,
    batches: found.tracks_batches
      ? (found.batches ?? []).map((b) => ({
          batchNumber: b.batch_number,
          expiryDate: b.expiry_date,
          quantity: b.quantity,
        }))
      : null,
  };
}

const TRACKING_IN_FLIGHT = 4;

/** The serial numbers and batches each line can be sold with now, by `sellableLineKey`. */
export function useSellableTracking(lines: readonly SellableLine[]) {
  const byKey = new Map(
    lines
      .filter((line) => line.productId && line.warehouseId)
      .map((line) => [sellableLineKey(line), line]),
  );
  return useErpResource(
    byKey.size ? `inventory:sellable:${[...byKey.keys()].sort().join(',')}` : null,
    async (signal): Promise<ReadonlyMap<string, TrackingOptions>> => {
      const entries = [...byKey];
      const result = new Map<string, TrackingOptions>();
      for (let i = 0; i < entries.length; i += TRACKING_IN_FLIGHT) {
        signal.throwIfAborted();
        const batch = entries.slice(i, i + TRACKING_IN_FLIGHT);
        const answers = await Promise.all(batch.map(([, line]) => loadSellable(line, '', signal)));
        batch.forEach(([key], index) => result.set(key, answers[index]!));
      }
      return result;
    },
  );
}

/**
 * The units of one line to choose: a tick per serial number, a quantity per
 * batch. `line` lets it search serial numbers past those listed.
 */
export function TrackingPicker({
  name,
  options,
  quantity,
  picks,
  chosen,
  error,
  line,
  onChange,
}: {
  /** The product, naming the fields. */
  readonly name: string;
  readonly options: TrackingOptions;
  readonly quantity: number;
  readonly picks: LinePicks;
  readonly chosen: ResolvedPicks;
  readonly error?: string | null | undefined;
  readonly line?: SellableLine | undefined;
  readonly onChange: (picks: LinePicks) => void;
}) {
  const batchValues =
    picks.batches ??
    Object.fromEntries(chosen.batches.map((batch) => [batch.batch_number, String(batch.quantity)]));
  return (
    <div className="mt-2 flex flex-col gap-2">
      {options.serials && (
        <SerialPicks
          key={line ? sellableLineKey(line) : name}
          name={name}
          listed={options.serials}
          count={options.serialCount}
          quantity={quantity}
          chosen={chosen.serials}
          line={line}
          onChange={(serials) => onChange({ ...picks, serials })}
        />
      )}
      {options.batches && (
        <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
          <legend
            className={cn(chromeText.xs, 'mb-1 p-0 text-ink3')}
          >{`Batches of ${name}`}</legend>
          {options.batches.length === 0 && (
            <p className={cn(chromeText.xs, 'text-warn')}>No batch of this item can be taken.</p>
          )}
          {options.batches.map((batch) => (
            <label
              key={batch.batchNumber}
              className={cn(chromeText.sm, 'flex items-center justify-between gap-3 text-ink2')}
            >
              <span className="min-w-0">
                {batchLabel(batch)}
                <span className={cn(chromeText.xs, 'ms-2 text-ink3 tabular-nums')}>
                  {`up to ${formatQuantity(batch.quantity)}`}
                </span>
              </span>
              <TextInput
                className="w-24 shrink-0 text-end tabular-nums"
                inputMode="decimal"
                autoComplete="off"
                aria-label={`Quantity from batch ${batch.batchNumber}, ${name}`}
                value={
                  Object.hasOwn(batchValues, batch.batchNumber)
                    ? batchValues[batch.batchNumber]
                    : ''
                }
                onChange={(e) =>
                  onChange({
                    ...picks,
                    batches: {
                      ...batchValues,
                      [batch.batchNumber]: e.target.value,
                    },
                  })
                }
              />
            </label>
          ))}
        </fieldset>
      )}
      {error && (
        <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
          {error}
        </p>
      )}
    </div>
  );
}

function SerialPicks({
  name,
  listed,
  count,
  quantity,
  chosen,
  line,
  onChange,
}: {
  readonly name: string;
  readonly listed: readonly string[];
  readonly count: number;
  readonly quantity: number;
  readonly chosen: readonly string[];
  readonly line: SellableLine | undefined;
  readonly onChange: (serials: readonly string[]) => void;
}) {
  const [search, setSearch] = useState('');
  const query = search.trim();
  const more = line !== undefined && count > listed.length;
  const [submitted, setSubmitted] = useState('');
  const pendingScan = useRef(false);
  const remote = more && query !== '';
  useEffect(() => {
    if (!remote || query === submitted) return;
    const timer = window.setTimeout(() => setSubmitted(query), 200);
    return () => window.clearTimeout(timer);
  }, [query, remote, submitted]);
  const waiting = remote && query !== submitted;
  const found = useErpResource(
    remote && !waiting ? `inventory:sellable-serials:${sellableLineKey(line)}:${query}` : null,
    (signal) => (line ? loadSellable(line, query, signal) : Promise.resolve(null)),
  );
  const needle = query.toLowerCase();
  const matches = remote
    ? (found.data?.serials ?? [])
    : needle
      ? listed.filter((serial) => serial.toLowerCase().includes(needle))
      : listed;
  const selected = useMemo(() => new Set(chosen), [chosen]);
  // What is ticked stays in reach whatever the search shows.
  const shown = [...chosen, ...matches.filter((serial) => !selected.has(serial))];
  const changeSearch = (next: string) => {
    pendingScan.current = false;
    setSearch(next);
    if (!next.trim()) setSubmitted('');
  };
  const tickMatch = () => {
    const hit = matches.find((serial) => serial.toLowerCase() === needle);
    if (!hit) return;
    if (!selected.has(hit)) onChange([...chosen, hit]);
    changeSearch('');
  };
  const finishScan = useEffectEvent(tickMatch);
  useEffect(() => {
    if (!pendingScan.current || waiting) return;
    if (found.error || !remote) pendingScan.current = false;
    if (pendingScan.current && found.data) {
      pendingScan.current = false;
      finishScan();
    }
  }, [waiting, remote, found.data, found.error]);
  return (
    <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
      <legend className={cn(chromeText.xs, 'mb-1 p-0 text-ink3')}>
        {`Serial numbers of ${name}: ${formatCount(chosen.length)} of ${formatQuantity(quantity)} chosen`}
      </legend>
      {(listed.length > 12 || more) && (
        <div
          onKeyDown={(event) => {
            // A scanner types the number and presses Enter: that ticks it.
            if (event.key !== 'Enter' || !query) return;
            event.preventDefault();
            if (remote && !found.data) {
              pendingScan.current = true;
              setSubmitted(query);
              if (found.error) found.reload();
            } else tickMatch();
          }}
        >
          <SearchField
            label={`Find a serial number of ${name}`}
            placeholder="Find or scan a serial number"
            value={search}
            onChange={changeSearch}
          />
        </div>
      )}
      {listed.length === 0 && !more && (
        <p className={cn(chromeText.xs, 'text-warn')}>
          No serial number of this item can be taken.
        </p>
      )}
      {(waiting || (found.loading && !found.data)) && (
        <Skeleton className="h-8" ariaLabel="Loading serial numbers" />
      )}
      {found.error && (
        <LoadFailed
          title="Could not load serial numbers."
          error={found.error}
          onRetry={found.reload}
        />
      )}
      {query && !waiting && !found.loading && !found.error && matches.length === 0 && (
        <p className={cn(chromeText.xs, 'text-ink3')}>{`No serial number matches ${query}.`}</p>
      )}
      <div className="flex max-h-40 flex-wrap gap-x-4 gap-y-1 overflow-y-auto">
        {shown.map((serial) => (
          <label
            key={serial}
            className={cn(chromeText.sm, 'flex items-center gap-1.5 font-mono text-ink2')}
          >
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              checked={selected.has(serial)}
              onChange={(e) =>
                onChange(
                  e.target.checked ? [...chosen, serial] : chosen.filter((s) => s !== serial),
                )
              }
            />
            {serial}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
