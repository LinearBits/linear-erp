import { Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { pinDigits, posPinProblem } from '@erp/kit/posPin';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import type { TillRole } from '../lib/tillStaff';
import { useRegisters } from '../lib/usePos';

export interface PinDraft {
  readonly pin: string;
  readonly again: string;
}

export const NO_PIN: PinDraft = { pin: '', again: '' };

/** A new PIN, typed twice; the mismatch shows once both are filled in. */
export function PinFields({
  draft,
  onChange,
}: {
  readonly draft: PinDraft;
  readonly onChange: (draft: PinDraft) => void;
}) {
  const problem = draft.pin && draft.again ? posPinProblem(draft.pin, draft.again) : '';
  return (
    <div className="grid gap-3 sm:grid-cols-2">
      <Field label="PIN" hint="4 to 8 digits." error={problem || undefined} required>
        <TextInput
          type="password"
          inputMode="numeric"
          autoComplete="new-password"
          value={draft.pin}
          onChange={(e) => onChange({ ...draft, pin: pinDigits(e.target.value) })}
          required
        />
      </Field>
      <Field label="Repeat the PIN" required>
        <TextInput
          type="password"
          inputMode="numeric"
          autoComplete="new-password"
          value={draft.again}
          onChange={(e) => onChange({ ...draft, again: pinDigits(e.target.value) })}
          required
        />
      </Field>
    </div>
  );
}

export function TillRoleField({
  roles,
  value,
  onChange,
}: {
  readonly roles: readonly TillRole[];
  readonly value: string;
  readonly onChange: (role: string) => void;
}) {
  return (
    <Field label="Role at the till" hint={roles.find((r) => r.value === value)?.hint}>
      <select className={INPUT_CLS} value={value} onChange={(e) => onChange(e.target.value)}>
        {roles.map((role) => (
          <option key={role.value} value={role.value}>
            {role.label}
          </option>
        ))}
      </select>
    </Field>
  );
}

export interface Place {
  readonly id: string;
  readonly name: string;
}

/** The registers and locations a person may be limited to. */
export function useTillPlaces(): {
  readonly registers: readonly Place[];
  readonly locations: readonly Place[];
} {
  const registers = useRegisters();
  const warehouses = useErpResource('entity:Warehouse:pos-staff-scope', (signal) =>
    listEntities('Warehouse', { size: 100, sort: 'name', fields: ['id', 'name', 'code'], signal }),
  );
  const places = (items: readonly { readonly id?: unknown }[] | undefined) =>
    (items ?? []).map((row) => ({ id: String(row.id), name: pickRecordLabel(row) }));
  return { registers: places(registers.data?.items), locations: places(warehouses.data?.items) };
}

export interface PlaceDraft {
  readonly registerIds: readonly string[];
  readonly warehouseIds: readonly string[];
}

function PlaceList({
  legend,
  everywhere,
  places,
  picked,
  onChange,
}: {
  readonly legend: string;
  readonly everywhere: string;
  readonly places: readonly Place[];
  readonly picked: readonly string[];
  readonly onChange: (ids: readonly string[]) => void;
}) {
  // With a single place there is nothing to choose, unless a limit is already set.
  if (places.length < 2 && picked.length === 0) return null;
  return (
    <fieldset className="space-y-2">
      <legend className="text-xs font-medium text-ink2">{legend}</legend>
      <p className="text-xs text-ink3">
        {picked.length === 0 ? everywhere : 'Only the ones ticked.'}
      </p>
      <div className="grid gap-1.5 sm:grid-cols-2">
        {places.map(({ id, name }) => (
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
        ))}
      </div>
    </fieldset>
  );
}

/** Where a person may work; nothing ticked is everywhere. */
export function PlaceFields({
  draft,
  onChange,
}: {
  readonly draft: PlaceDraft;
  readonly onChange: (draft: PlaceDraft) => void;
}) {
  const { registers, locations } = useTillPlaces();
  return (
    <>
      <PlaceList
        legend="Registers"
        everywhere="Any register. Tick some to limit them."
        places={registers}
        picked={draft.registerIds}
        onChange={(registerIds) => onChange({ ...draft, registerIds })}
      />
      <PlaceList
        legend="Locations"
        everywhere="Any location. Tick some to limit them."
        places={locations}
        picked={draft.warehouseIds}
        onChange={(warehouseIds) => onChange({ ...draft, warehouseIds })}
      />
    </>
  );
}
