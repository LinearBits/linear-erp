import { useMemo, useState } from 'react';
import { PlusIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { countOf, formatDate, formatQuantity } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import type { CountedBatch } from '../lib/countSession';
import { parseCounted } from '../lib/countSheet';
import { readCountUnits, type CountUnits } from '../lib/countUnits';

export interface CountedUnits {
  readonly raw: string;
  readonly serials?: readonly string[];
  readonly batches?: readonly CountedBatch[];
}

interface UnitsProps {
  readonly units: CountUnits;
  readonly formId: string;
  readonly onSave: (counted: CountedUnits) => void;
  readonly onDirty: () => void;
}

/** The serial numbers found on the shelf: ticked off the books' list, scanned, or typed. */
function SerialsFound({
  units,
  formId,
  start,
  onSave,
  onDirty,
}: UnitsProps & { readonly start: readonly string[] }) {
  const [found, setFound] = useState<readonly string[]>(start);
  const [typed, setTyped] = useState('');
  const [note, setNote] = useState('');
  const expected = units.serial_numbers;
  const expectedSet = useMemo(() => new Set(expected), [expected]);
  const counted = useMemo(() => new Set(found), [found]);
  const extra = useMemo(
    () => found.filter((serial) => !expectedSet.has(serial)),
    [found, expectedSet],
  );

  const change = (next: readonly string[]) => {
    onDirty();
    setFound(next);
  };
  const add = () => {
    const serials = typed
      .split(/[\n,]/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (serials.length === 0) return;
    const fresh = [...new Set(serials)].filter((s) => !counted.has(s));
    change([...found, ...fresh]);
    setNote(
      fresh.length === 0
        ? `${serials.join(', ')} is already counted.`
        : `${fresh.join(', ')} counted.`,
    );
    setTyped('');
  };

  return (
    <ErpStack
      as="form"
      id={formId}
      onSubmit={(e) => {
        e.preventDefault();
        if (typed.trim()) add();
        else onSave({ raw: String(found.length), serials: found });
      }}
    >
      <Field label="Serial number" hint="Scan or type one, then press Enter.">
        <TextInput
          placeholder="SN-000418"
          autoFocus
          autoComplete="off"
          className="font-mono"
          value={typed}
          onChange={(e) => {
            onDirty();
            setTyped(e.target.value);
          }}
        />
      </Field>
      <p role="status" className={cn(chromeText.xs, 'text-ink2')}>
        {[note, `${countOf(found.length, 'unit')} counted.`].filter(Boolean).join(' ')}
      </p>
      {expected.length > 0 && (
        <fieldset className="flex flex-col gap-1">
          <legend className={cn(chromeText.xs, 'mb-1 text-ink3')}>
            In the books. Tick what is on the shelf.
          </legend>
          <div className="flex max-h-72 flex-wrap gap-x-4 gap-y-1 overflow-y-auto">
            {expected.map((serial) => (
              <label
                key={serial}
                className={cn(chromeText.sm, 'flex items-center gap-1.5 font-mono text-ink2')}
              >
                <input
                  type="checkbox"
                  className="size-4 accent-[var(--accent)]"
                  checked={counted.has(serial)}
                  onChange={(e) =>
                    change(
                      e.target.checked ? [...found, serial] : found.filter((s) => s !== serial),
                    )
                  }
                />
                {serial}
              </label>
            ))}
          </div>
        </fieldset>
      )}
      {extra.length > 0 && (
        <div className="flex flex-col gap-1">
          <p className={cn(chromeText.xs, 'text-ink3')}>
            {units.blind ? 'Counted' : 'Found, not in the books here'}
          </p>
          <ul className="flex flex-wrap gap-1.5">
            {extra.map((serial) => (
              <li
                key={serial}
                className={cn(
                  chromeText.sm,
                  'inline-flex items-center gap-1 rounded border border-edge ps-2 font-mono text-ink',
                )}
              >
                {serial}
                <Btn
                  variant="quiet"
                  size="xs"
                  aria-label={`Remove ${serial}`}
                  icon={<XIcon className="size-3" />}
                  onClick={() => change(found.filter((s) => s !== serial))}
                />
              </li>
            ))}
          </ul>
        </div>
      )}
    </ErpStack>
  );
}

interface BatchRow {
  readonly key: string;
  readonly number: string;
  readonly expiry: string;
  readonly counted: string;
  readonly held: number | null;
}

/** How much of each batch is on the shelf, with batches the books do not have here. */
function BatchesFound({
  units,
  formId,
  start,
  onSave,
  onDirty,
}: UnitsProps & { readonly start: readonly CountedBatch[] | null }) {
  const [rows, setRows] = useState<readonly BatchRow[]>(() => {
    const counted = new Map((start ?? []).map((b) => [b.batch_number, b]));
    const listed = units.batches.map((b) => ({
      key: b.batch_number,
      number: b.batch_number,
      expiry: b.expiry_date ?? '',
      counted: counted.has(b.batch_number) ? String(counted.get(b.batch_number)?.quantity) : '',
      held: units.blind ? null : b.quantity,
    }));
    const known = new Set(units.batches.map((b) => b.batch_number));
    const found = (start ?? [])
      .filter((b) => !known.has(b.batch_number))
      .map((b) => ({
        key: b.batch_number,
        number: b.batch_number,
        expiry: b.expiry_date ?? '',
        counted: String(b.quantity),
        held: null,
      }));
    return [...listed, ...found];
  });
  const [added, setAdded] = useState<readonly BatchRow[]>([]);
  const [error, setError] = useState<string | null>(null);

  const edit = (list: 'rows' | 'added', key: string, patch: Partial<BatchRow>) => {
    onDirty();
    const set = list === 'rows' ? setRows : setAdded;
    set((all) => all.map((row) => (row.key === key ? { ...row, ...patch } : row)));
  };
  const save = () => {
    const batches: CountedBatch[] = [];
    let total = 0;
    for (const row of [...rows, ...added]) {
      const quantity = parseCounted(row.counted);
      if (quantity === null) {
        setError(`${row.number || 'The new batch'}: count zero or more, with at most 4 decimals.`);
        return;
      }
      if (quantity === undefined) continue;
      if (!row.number.trim()) {
        setError('Every batch needs its batch number.');
        return;
      }
      total += quantity;
      batches.push({
        batch_number: row.number.trim(),
        quantity,
        ...(row.expiry ? { expiry_date: row.expiry } : {}),
      });
    }
    onSave({ raw: String(Math.round(total * 10_000) / 10_000), batches });
  };

  return (
    <ErpStack
      as="form"
      id={formId}
      onSubmit={(e) => {
        e.preventDefault();
        save();
      }}
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      <p className={cn(chromeText.xs, 'text-ink3')}>A batch left blank counts as not found.</p>
      {rows.length > 0 && (
        <table className={cn(chromeText.sm, 'w-full border-collapse')}>
          <caption className="sr-only">Batches of this item</caption>
          <thead>
            <tr className={cn(chromeText.xs, 'text-ink3')}>
              <th scope="col" className="py-1 pe-2 text-start font-medium">
                Batch
              </th>
              {!units.blind && (
                <th scope="col" className="py-1 pe-2 text-end font-medium">
                  Books
                </th>
              )}
              <th scope="col" className="w-28 py-1 text-end font-medium">
                Counted
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row, index) => (
              <tr key={row.key} className="border-t border-edge">
                <th scope="row" className="py-1.5 pe-2 text-start font-normal">
                  <span className="block font-mono text-ink">{row.number}</span>
                  {row.expiry && (
                    <span className={cn(chromeText.xs, 'text-ink3')}>
                      {`Expires ${formatDate(row.expiry)}`}
                    </span>
                  )}
                </th>
                {!units.blind && (
                  <td className="erp-num pe-2 text-ink2">{formatQuantity(row.held ?? 0)}</td>
                )}
                <td className="py-1 text-end">
                  <input
                    className={cn(INPUT_CLS, 'w-24 text-end tabular-nums')}
                    inputMode="decimal"
                    autoComplete="off"
                    autoFocus={index === 0}
                    aria-label={`Counted of batch ${row.number}`}
                    aria-invalid={parseCounted(row.counted) === null || undefined}
                    placeholder="—"
                    value={row.counted}
                    onChange={(e) => edit('rows', row.key, { counted: e.target.value })}
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {added.map((row, index) => (
        <ErpGrid key={row.key} min="8rem" fit>
          <Field label={`New batch ${index + 1}`} required>
            <TextInput
              autoFocus
              autoComplete="off"
              value={row.number}
              onChange={(e) => edit('added', row.key, { number: e.target.value })}
            />
          </Field>
          <Field label="Expires">
            <TextInput
              type="date"
              value={row.expiry}
              onChange={(e) => edit('added', row.key, { expiry: e.target.value })}
            />
          </Field>
          <Field label="Counted" required>
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              value={row.counted}
              onChange={(e) => edit('added', row.key, { counted: e.target.value })}
            />
          </Field>
        </ErpGrid>
      ))}
      <Btn
        variant="ghost"
        size="sm"
        className="w-fit"
        icon={<PlusIcon className="size-3.5" />}
        onClick={() =>
          setAdded((all) => [
            ...all,
            { key: crypto.randomUUID(), number: '', expiry: '', counted: '', held: null },
          ])
        }
      >
        A batch that is not listed
      </Btn>
    </ErpStack>
  );
}

/** What was found of an item kept by serial number or batch. */
export function CountUnitsSheet({
  countId,
  productId,
  variantId,
  name,
  serials,
  batches,
  onSave,
  onClose,
}: {
  readonly countId: string;
  readonly productId: string;
  readonly variantId: string;
  readonly name: string;
  /** What was counted before. */
  readonly serials: readonly string[];
  /** Null while nothing was counted. */
  readonly batches: readonly CountedBatch[] | null;
  readonly onSave: (counted: CountedUnits) => void;
  readonly onClose: () => void;
}) {
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const units = useErpResource(
    `entity:SerialNumber:count-units:${countId}:${productId}:${variantId}`,
    (signal) => readCountUnits(countId, productId, variantId, signal),
  );
  const formId = `count-units-${productId}-${variantId}`;
  const shared = { formId, onSave, onDirty: () => setDirty(true) };
  return (
    <Sheet
      size="lg"
      open
      onClose={() => guard(onClose)}
      title={name}
      subtitle="Name what is on the shelf"
      footer={
        <>
          <Btn variant="ghost" onClick={() => guard(onClose)}>
            Cancel
          </Btn>
          <Btn variant="primary" type="submit" form={formId} disabled={!units.data}>
            Save the count
          </Btn>
        </>
      }
    >
      {units.error && !units.data ? (
        <LoadFailed
          what="what the books have of this item"
          error={units.error}
          onRetry={units.reload}
          retryLabel="Retry"
        />
      ) : !units.data ? (
        <Skeleton className="h-40" ariaLabel="Loading what the books have" />
      ) : units.data.tracks_serials ? (
        <SerialsFound {...shared} units={units.data} start={serials} />
      ) : (
        <BatchesFound {...shared} units={units.data} start={batches} />
      )}
      {prompt}
    </Sheet>
  );
}
