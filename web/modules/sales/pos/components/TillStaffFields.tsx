import { Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { pinDigits, posPinProblem } from '@erp/kit/posPin';
import { PlaceList, placesOf, useCompanyLocations, type Place } from '@erp/components/PlaceList';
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

/** The registers and locations a person may be limited to. */
export function useTillPlaces(): {
  readonly registers: readonly Place[];
  readonly locations: readonly Place[];
} {
  const registers = useRegisters();
  return {
    registers: placesOf(registers.data?.items),
    locations: useCompanyLocations().locations,
  };
}

export interface PlaceDraft {
  readonly registerIds: readonly string[];
  readonly warehouseIds: readonly string[];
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
