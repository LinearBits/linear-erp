import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

export interface Place {
  readonly id: string;
  readonly name: string;
}

export function placesOf(items: readonly ErpRecord[] | undefined): readonly Place[] {
  return (items ?? []).map((row) => ({ id: String(row.id), name: pickRecordLabel(row) }));
}

/** The company's locations, for limiting somebody to some of them. */
export function useCompanyLocations(enabled = true): {
  readonly locations: readonly Place[];
  readonly error: string | null;
  readonly reload: () => void;
} {
  const warehouses = useErpResource(enabled ? 'entity:Warehouse:limit-to' : null, (signal) =>
    listEntities('Warehouse', { size: 100, sort: 'name', fields: ['id', 'name', 'code'], signal }),
  );
  return {
    locations: placesOf(warehouses.data?.items),
    error: warehouses.error ?? null,
    reload: warehouses.reload,
  };
}

/** A checklist of places; nothing ticked is every one of them. */
export function PlaceList({
  legend,
  everywhere,
  places,
  picked,
  disabled = false,
  required = false,
  onChange,
}: {
  readonly legend: string;
  readonly everywhere: string;
  readonly places: readonly Place[];
  readonly picked: readonly string[];
  readonly disabled?: boolean;
  /** Something has to be ticked, so the list shows even with one place in it. */
  readonly required?: boolean;
  readonly onChange: (ids: readonly string[]) => void;
}) {
  // With a single place there is nothing to choose, unless a limit is already set.
  if (!required && places.length < 2 && picked.length === 0) return null;
  // A place that was closed since stays listed, so the limit on it can be lifted.
  const gone = picked.filter((id) => !places.some((p) => p.id === id));
  return (
    <fieldset className="space-y-2" disabled={disabled}>
      <legend className="text-xs font-medium text-ink2">{legend}</legend>
      <p className="text-xs text-ink3">
        {picked.length === 0 || required ? everywhere : 'Only the ones ticked.'}
      </p>
      <div className="grid gap-1.5 sm:grid-cols-2">
        {[...places, ...gone.map((id) => ({ id, name: 'A closed location' }))].map(
          ({ id, name }) => (
            <label
              key={id}
              className="flex min-h-11 items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-2 text-xs text-ink sm:min-h-0"
            >
              <input
                type="checkbox"
                checked={picked.includes(id)}
                onChange={() =>
                  onChange(picked.includes(id) ? picked.filter((p) => p !== id) : [...picked, id])
                }
              />
              <span className="truncate">{name}</span>
            </label>
          ),
        )}
      </div>
    </fieldset>
  );
}
