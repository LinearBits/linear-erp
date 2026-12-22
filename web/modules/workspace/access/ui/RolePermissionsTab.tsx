import { useMemo, useRef, useState } from 'react';
import { chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import {
  actionLabel,
  EDITABLE_ACTIONS,
  permissionAreas,
  resourceLabel,
} from '../lib/permissionAreas';
import {
  areaChanges,
  baseAllows,
  clearArea,
  roleAllows,
  setAllowed,
  type RoleSettings,
} from '../lib/roleRules';
import { RemovableList } from './RemovableList';

const words = (actions: readonly string[]) =>
  actions.map((a) => actionLabel(a).toLowerCase()).join(', ');

/** What a role allows in each area, over the built-in role it is based on. */
export function RolePermissionsTab({
  settings,
  baseLabel,
  disabled,
  onChange,
}: {
  readonly settings: RoleSettings;
  readonly baseLabel: string;
  readonly disabled: boolean;
  readonly onChange: (next: RoleSettings) => void;
}) {
  const areaRef = useRef<HTMLSelectElement>(null);
  const named = useMemo(
    () => [...Object.keys(settings.base), ...settings.permissions.map((p) => p.resource)],
    [settings.base, settings.permissions],
  );
  const areas = useMemo(() => permissionAreas(named), [named]);
  const [area, setArea] = useState('');
  const changes = areaChanges(settings);
  // Actions the area already has a word on stay changeable, whatever they are.
  const actions = [
    ...new Set([
      ...EDITABLE_ACTIONS,
      ...settings.permissions.filter((p) => p.resource === area).map((p) => p.action),
    ]),
  ];
  return (
    <div className="flex flex-col gap-3">
      <p className={cn(chromeText.xs, 'text-ink3')}>
        {`This role starts from ${baseLabel}. Pick an area to allow more, or less, than that.`}
      </p>
      <Field label="Area">
        <select
          ref={areaRef}
          className={cn(INPUT_CLS, 'erp-select')}
          value={area}
          disabled={disabled}
          onChange={(e) => setArea(e.target.value)}
        >
          <option value="">Choose an area</option>
          {areas.map((a) => (
            <option key={a.value} value={a.value}>
              {a.label}
            </option>
          ))}
        </select>
      </Field>
      {area && (
        <fieldset
          disabled={disabled}
          className="rounded-[var(--radius)] border border-edge bg-panel2 p-3"
        >
          <legend className={cn(chromeText.xs, 'px-1 font-medium text-ink2')}>
            {`${resourceLabel(area)}: this role may`}
          </legend>
          <div className="grid gap-1.5 sm:grid-cols-2">
            {actions.map((action) => {
              const allowed = roleAllows(settings, area, action);
              const differs = allowed !== baseAllows(settings, area, action);
              return (
                <label
                  key={action}
                  className={cn(
                    chromeText.sm,
                    'flex min-h-11 items-center gap-2 text-ink sm:min-h-8',
                  )}
                >
                  <input
                    type="checkbox"
                    checked={allowed}
                    onChange={(e) => onChange(setAllowed(settings, area, action, e.target.checked))}
                  />
                  <span>{actionLabel(action)}</span>
                  {differs && (
                    <span className={cn(chromeText.xs, 'text-ink3')}>
                      {allowed ? `more than ${baseLabel}` : `less than ${baseLabel}`}
                    </span>
                  )}
                </label>
              );
            })}
          </div>
        </fieldset>
      )}
      <div className="flex flex-col gap-1.5">
        <h4 className={cn(chromeText.xs, 'font-semibold text-ink2')}>Set for this role</h4>
        <RemovableList
          label="Set for this role"
          empty={`Nothing yet. It allows what ${baseLabel} allows.`}
          items={changes.map((c) => ({
            key: c.resource,
            label: c.label,
            detail: [
              c.allows.length > 0 ? `Allows ${words(c.allows)}` : '',
              c.refuses.length > 0 ? `Does not allow ${words(c.refuses)}` : '',
            ]
              .filter(Boolean)
              .join('. '),
          }))}
          disabled={disabled}
          fallback={areaRef}
          onRemove={(resource) => onChange(clearArea(settings, resource))}
        />
      </div>
    </div>
  );
}
