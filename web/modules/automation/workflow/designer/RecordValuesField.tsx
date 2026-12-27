import { useMemo } from 'react';
import { Hint } from '@linearbits/sdk/ui';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { useEntityFields } from '@erp/components/registryContext';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun } from '@erp/kit/entity';
import type { FieldGroups } from '../lib/fieldGroups';
import { writableFields } from '../lib/recordFields';
import { useRecordFields } from '../lib/useRecordFields';
import { record } from '../lib/value';
import { ObjectField } from './ObjectField';

/** The fields a step fills in, changes or searches by, chosen from those of its kind of record. */
export function RecordValuesField({
  label,
  value,
  onValue,
  entityType,
  use,
  groups,
  required,
  placeholder,
}: {
  readonly label: string;
  readonly value: unknown;
  readonly onValue: (value: unknown) => void;
  /** Empty until a kind of record is chosen. */
  readonly entityType: string;
  readonly use: 'create' | 'update' | 'find';
  readonly groups?: FieldGroups | undefined;
  readonly required?: boolean | undefined;
  readonly placeholder?: string | undefined;
}) {
  const fields = useRecordFields(entityType);
  const described = useEntityFields(entityType);
  const offered = useMemo(() => {
    // Nobody types a list or a document into a field: that stays with “Write it as text”.
    const plain = (fields.data ?? []).filter(({ kind }) => kind !== 'data');
    return use === 'find' ? plain : writableFields(plain);
  }, [fields.data, use]);
  const needed = useMemo(() => {
    if (use !== 'create') return [];
    const required = new Set(
      described
        .filter(
          (field) => field.required && field.form !== false && field.defaultValue === undefined,
        )
        .map((field) => field.key),
    );
    return writableFields(fields.data ?? []).filter((field) => required.has(field.name));
  }, [described, fields.data, use]);
  if (!entityType) return <Hint>Choose the kind of record to see its fields.</Hint>;
  const records = pluralNoun(entityNoun(entityType));
  return (
    <ObjectField
      label={label}
      value={value}
      onValue={onValue}
      fields={offered}
      known={fields.data}
      groups={groups}
      needed={needed}
      clears={use === 'update'}
      required={required}
      placeholder={placeholder}
      emptyHint={
        use === 'find'
          ? `Without one, all ${records} are found, up to the number below (100 while it is empty).`
          : undefined
      }
      addLabel={use === 'find' ? 'Add what to search by' : 'Add a field'}
      notice={
        fields.data ? (
          use === 'find' && Object.keys(record(value)).length > 0 ? (
            <Hint>
              A search does not take every field. When it refuses one, a test run says so.
            </Hint>
          ) : undefined
        ) : fields.error ? (
          <LoadFailed quiet what={`the fields of ${records}`} onRetry={fields.reload} />
        ) : (
          <Hint>Loading the fields…</Hint>
        )
      }
    />
  );
}
