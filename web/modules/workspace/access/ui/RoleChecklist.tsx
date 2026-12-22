import { useMemo } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { PlaceList, useCompanyLocations } from '@erp/components/PlaceList';
import type { RoleChoice, RoleChoices } from '../lib/roleChoices';

function RoleGroup({
  legend,
  roles,
  picked,
  onToggle,
}: {
  readonly legend: string;
  readonly roles: readonly RoleChoice[];
  readonly picked: readonly string[];
  readonly onToggle: (key: string) => void;
}) {
  if (roles.length === 0) return null;
  return (
    <fieldset className="flex flex-col gap-1.5">
      <legend className={cn(chromeText.xs, 'mb-1 font-medium text-ink2')}>{legend}</legend>
      {roles.map((role) => (
        <label
          key={role.key}
          className="flex min-h-11 cursor-pointer items-start gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-2 sm:min-h-0"
        >
          <input
            type="checkbox"
            className="mt-0.5"
            checked={picked.includes(role.key)}
            onChange={() => onToggle(role.key)}
          />
          <span className="min-w-0">
            <span className={cn(chromeText.sm, 'block font-medium text-ink')}>{role.label}</span>
            <span className={cn(chromeText.xs, 'block text-ink3')}>{role.hint}</span>
          </span>
        </label>
      ))}
    </fieldset>
  );
}

/** Ticks one or more roles; what they allow adds up. */
export function RoleChecklist({
  choices,
  picked,
  onChange,
}: {
  readonly choices: RoleChoices;
  readonly picked: readonly string[];
  readonly onChange: (keys: readonly string[]) => void;
}) {
  const toggle = (key: string) =>
    onChange(picked.includes(key) ? picked.filter((k) => k !== key) : [...picked, key]);
  return (
    <div className="flex flex-col gap-3">
      <p className={cn(chromeText.xs, 'text-ink3')}>
        Tick every job they do. What each role allows adds up.
      </p>
      <RoleGroup
        legend="Built-in roles"
        roles={choices.builtIn}
        picked={picked}
        onToggle={toggle}
      />
      <RoleGroup legend="Custom roles" roles={choices.custom} picked={picked} onToggle={toggle} />
      {choices.customError && (
        <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
          {`Custom roles could not load. ${choices.customError}`}
        </p>
      )}
    </div>
  );
}

/**
 * The locations the signed-in person is held to themselves: a role they give
 * has to stay within them. Empty when one of their roles covers the company.
 */
export function useOwnBranches(): readonly string[] {
  const roles = useErpBootstrap().data?.roles;
  const limited = roles?.length && roles.every((r) => r.warehouseIds.length > 0);
  const key = limited ? [...new Set(roles.flatMap((r) => r.warehouseIds))].join(' ') : '';
  // By value: a reload of the session must not clear a half-filled form.
  return useMemo(() => (key ? key.split(' ') : []), [key]);
}

/** Limits a role to some of the company's locations; hidden when there is only one. */
export function BranchesField({
  legend = 'Branches',
  picked,
  disabled = false,
  onChange,
}: {
  readonly legend?: string;
  readonly picked: readonly string[];
  readonly disabled?: boolean;
  readonly onChange: (ids: readonly string[]) => void;
}) {
  const can = useErpCan();
  const own = useOwnBranches();
  const { locations, error, reload } = useCompanyLocations(can('warehouse:view'));
  if (error) {
    return (
      <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
        {`The branches could not load. ${error} `}
        <button type="button" className="underline" onClick={reload}>
          Try again
        </button>
      </p>
    );
  }
  return (
    <PlaceList
      legend={legend}
      everywhere={
        own.length > 0
          ? 'Tick the branches this role covers. You can only give your own.'
          : 'Every branch. Tick some to limit the role to them.'
      }
      required={own.length > 0}
      places={locations}
      picked={picked}
      disabled={disabled}
      onChange={onChange}
    />
  );
}
