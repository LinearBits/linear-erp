import { useMemo, useRef, useState, type FormEvent } from 'react';
import { PlusIcon } from 'lucide-react';
import { announce, Btn, chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { actionLabel, permissionAreas } from '../lib/permissionAreas';
import { NEVER_ACTIONS, neverLabel, type NeverRule, type RoleSettings } from '../lib/roleRules';
import { RemovableList } from './RemovableList';

const keyOf = (rule: NeverRule) => `${rule.resource}:${rule.action}`;

/** What a role never allows, whatever its permissions say. */
export function RoleNeverTab({
  settings,
  disabled,
  onChange,
}: {
  readonly settings: RoleSettings;
  readonly disabled: boolean;
  readonly onChange: (next: RoleSettings) => void;
}) {
  const actionRef = useRef<HTMLSelectElement>(null);
  const areas = useMemo(() => permissionAreas(), []);
  const [action, setAction] = useState<string>(NEVER_ACTIONS[0]);
  const [area, setArea] = useState('*');

  const add = (event: FormEvent) => {
    event.preventDefault();
    const rule = { resource: area, action };
    if (settings.never.some((n) => keyOf(n) === keyOf(rule))) {
      announce(`${neverLabel(rule)} is already in the list`);
      return;
    }
    onChange({ ...settings, never: [...settings.never, rule] });
    announce(`Added ${neverLabel(rule)}`);
  };

  return (
    <div className="flex flex-col gap-3">
      <p className={cn(chromeText.xs, 'text-ink3')}>
        This wins over the role’s permissions, and over every other role a person holds beside it. A
        workspace administrator is not held to it.
      </p>
      <form onSubmit={add} className="grid gap-2 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
        <Field label="Never">
          <select
            ref={actionRef}
            className={cn(INPUT_CLS, 'erp-select')}
            value={action}
            disabled={disabled}
            onChange={(e) => setAction(e.target.value)}
          >
            {NEVER_ACTIONS.map((a) => (
              <option key={a} value={a}>
                {actionLabel(a)}
              </option>
            ))}
          </select>
        </Field>
        <Field label="In">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={area}
            disabled={disabled}
            onChange={(e) => setArea(e.target.value)}
          >
            <option value="*">Every area</option>
            {areas.map((a) => (
              <option key={a.value} value={a.value}>
                {a.label}
              </option>
            ))}
          </select>
        </Field>
        <Btn
          type="submit"
          variant="quiet"
          size="sm"
          disabled={disabled}
          icon={<PlusIcon className="size-3.5" />}
        >
          Add
        </Btn>
      </form>
      <RemovableList
        label="Never allowed"
        empty="Nothing is ruled out."
        items={settings.never.map((rule) => ({ key: keyOf(rule), label: neverLabel(rule) }))}
        disabled={disabled}
        fallback={actionRef}
        onRemove={(key) =>
          onChange({ ...settings, never: settings.never.filter((n) => keyOf(n) !== key) })
        }
      />
    </div>
  );
}
