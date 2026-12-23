import { useMemo, useRef, useState, type FormEvent } from 'react';
import { PlusIcon } from 'lucide-react';
import { announce, Btn, chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { useRegisteredModules } from '@erp/components/registryContext';
import { useErpBootstrap } from '@erp/hooks/useErpSession';
import { withCustomFields } from '@erp/kit/customFields';
import { FIELD_GROUPS, type FieldAccess } from '../lib/fieldGroups';
import { canonicalArea, resourceLabel } from '../lib/permissionAreas';
import {
  fieldRuleLabel,
  groupAccess,
  looseFieldRules,
  setFieldAccess,
  type FieldRule,
  type RoleSettings,
} from '../lib/roleRules';
import { RemovableList } from './RemovableList';

const ACCESS: readonly { readonly value: FieldAccess; readonly label: string }[] = [
  { value: 'shown', label: 'Shown' },
  { value: 'read_only', label: 'Shown, cannot change' },
  { value: 'hidden', label: 'Hidden' },
];

/** Fields that hold a record together; the server refuses to keep them from a role. */
const FIXED = new Set([
  'id',
  'status',
  'tenant_id',
  'company_id',
  'created_at',
  'updated_at',
  'created_by',
  'created_by_id',
  'metadata',
]);

const keyOf = (rule: { readonly resource: string; readonly field: string }) =>
  `${rule.resource}.${rule.field}`;

interface RecordFields {
  readonly label: string;
  readonly fields: ReadonlyMap<string, string>;
}

/** Every field the screens of the workspace's apps show, by record type. */
function useRecordFields(): ReadonlyMap<string, RecordFields> {
  const modules = useRegisteredModules();
  const own = useErpBootstrap().data?.customFields;
  return useMemo(() => {
    const byType = new Map<string, { label: string; fields: Map<string, string> }>();
    for (const surface of modules.flatMap((m) => m.entities ?? [])) {
      const type = canonicalArea(surface.entity);
      let entry = byType.get(type);
      if (!entry) byType.set(type, (entry = { label: resourceLabel(type), fields: new Map() }));
      for (const field of withCustomFields(surface, own).fields) {
        if (!FIXED.has(field.key) && !entry.fields.has(field.key)) {
          entry.fields.set(field.key, field.label);
        }
      }
    }
    return new Map([...byType].sort(([, a], [, b]) => a.label.localeCompare(b.label)));
  }, [modules, own]);
}

/** Which fields a role does not see, or sees and cannot change. */
export function RoleFieldsTab({
  settings,
  disabled,
  onChange,
}: {
  readonly settings: RoleSettings;
  readonly disabled: boolean;
  readonly onChange: (next: RoleSettings) => void;
}) {
  const records = useRecordFields();
  const typeRef = useRef<HTMLSelectElement>(null);
  const [type, setType] = useState('');
  const [field, setField] = useState('');
  const [access, setAccess] = useState<FieldRule['access']>('hidden');
  const fields = [...(records.get(type)?.fields ?? [])].sort(([, a], [, b]) => a.localeCompare(b));
  const loose = looseFieldRules(settings.fields);
  const labelOf = (rule: FieldRule) => {
    const named = records.get(rule.resource)?.fields.get(rule.field);
    return named
      ? `${named} on ${resourceLabel(rule.resource).toLowerCase()}`
      : fieldRuleLabel(rule);
  };

  const add = (event: FormEvent) => {
    event.preventDefault();
    if (!type || !field) return;
    const rule = { resource: type, field, access };
    onChange({ ...settings, fields: setFieldAccess(settings.fields, [rule], access) });
    announce(`Added ${labelOf(rule)}`);
    setField('');
  };

  return (
    <div className="flex flex-col gap-3">
      <p className={cn(chromeText.xs, 'text-ink3')}>
        A hidden field leaves this role’s screens, lists and exports. Somebody who also holds a role
        that shows it still sees it.
      </p>
      <ul className="m-0 flex list-none flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge p-0">
        {FIELD_GROUPS.map((group) => {
          const current = groupAccess(settings.fields, group);
          return (
            <li
              key={group.id}
              className="grid gap-2 px-3 py-2 sm:grid-cols-[minmax(0,1fr)_12rem] sm:items-center"
            >
              <span className="min-w-0">
                <span className={cn(chromeText.sm, 'block font-medium text-ink')}>
                  {group.label}
                </span>
                <span
                  id={`role-field-${group.id}`}
                  className={cn(chromeText.xs, 'block text-ink3')}
                >
                  {group.hint}
                </span>
              </span>
              <select
                aria-label={group.label}
                aria-describedby={`role-field-${group.id}`}
                className={cn(INPUT_CLS, 'erp-select')}
                value={current}
                disabled={disabled}
                onChange={(e) =>
                  onChange({
                    ...settings,
                    fields: setFieldAccess(
                      settings.fields,
                      group.fields,
                      e.target.value as FieldAccess,
                    ),
                  })
                }
              >
                {current === 'mixed' && (
                  <option value="mixed" disabled>
                    Some of them
                  </option>
                )}
                {ACCESS.map((a) => (
                  <option key={a.value} value={a.value}>
                    {a.label}
                  </option>
                ))}
              </select>
            </li>
          );
        })}
      </ul>
      <h4 className={cn(chromeText.xs, 'font-semibold text-ink2')}>Another field</h4>
      <form onSubmit={add} className="grid gap-2 sm:grid-cols-2">
        <Field label="Record">
          <select
            ref={typeRef}
            className={cn(INPUT_CLS, 'erp-select')}
            value={type}
            disabled={disabled}
            onChange={(e) => {
              setType(e.target.value);
              setField('');
            }}
          >
            <option value="">Choose a record</option>
            {[...records].map(([value, r]) => (
              <option key={value} value={value}>
                {r.label}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Field">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={field}
            disabled={disabled || !type}
            onChange={(e) => setField(e.target.value)}
          >
            <option value="">Choose a field</option>
            {fields.map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </Field>
        <Field label="For this role it is">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={access}
            disabled={disabled}
            onChange={(e) => setAccess(e.target.value === 'read_only' ? 'read_only' : 'hidden')}
          >
            {ACCESS.slice(1).map((a) => (
              <option key={a.value} value={a.value}>
                {a.label}
              </option>
            ))}
          </select>
        </Field>
        <span className="flex items-end">
          <Btn
            type="submit"
            variant="quiet"
            size="sm"
            disabled={disabled || !type || !field}
            icon={<PlusIcon className="size-3.5" />}
          >
            Add
          </Btn>
        </span>
      </form>
      <RemovableList
        label="Other fields"
        empty="No other field is set."
        items={loose.map((rule) => ({
          key: keyOf(rule),
          label: labelOf(rule),
          detail: rule.access === 'hidden' ? 'Hidden' : 'Shown, cannot change',
        }))}
        disabled={disabled}
        fallback={typeRef}
        onRemove={(key) =>
          onChange({ ...settings, fields: settings.fields.filter((f) => keyOf(f) !== key) })
        }
      />
    </div>
  );
}
