import { useState } from 'react';
import { Field } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import { roleCode } from '../lib/ruleRoles';
import { hasTemplate } from '../lib/actions';
import { SELECT_CLS } from './fieldKit';

const OWN = '__own';
const OWN_ROLES = { is_system_role: false } as const;

/** A role: one of those every company has, or one the company made itself. */
export function RoleField({
  label,
  value,
  options,
  required = false,
  hint,
  onValue,
}: {
  readonly label: string;
  readonly value: string;
  readonly options: readonly { readonly value: string; readonly label: string }[];
  readonly required?: boolean | undefined;
  readonly hint?: string | undefined;
  readonly onValue: (value: string) => void;
}) {
  const [choosingOwn, setChoosingOwn] = useState(false);
  const known = options.find((option) => roleCode(option.value) === roleCode(value));
  const own = choosingOwn || (value !== '' && !known);
  return (
    <>
      <Field label={label} required={required} hint={hint}>
        <select
          className={SELECT_CLS}
          value={own ? OWN : (known?.value ?? '')}
          onChange={({ target: { value: next } }) => {
            setChoosingOwn(next === OWN);
            onValue(next === OWN ? '' : next);
          }}
        >
          <option value="">{required ? 'Choose a role' : 'No role'}</option>
          {options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
          <option value={OWN}>A role your company made</option>
        </select>
      </Field>
      {own && !hasTemplate(value) && (
        <Field label="Role your company made" dense required>
          <RefPicker
            entity="Role"
            filter={OWN_ROLES}
            name="own-role"
            label="Role your company made"
            value={value}
            allowCreate={false}
            onChange={onValue}
          />
        </Field>
      )}
    </>
  );
}
