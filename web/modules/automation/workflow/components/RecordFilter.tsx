import { Btn } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun } from '@erp/kit/entity';
import { useRecordPath } from '../lib/recordLink';
import { recordTitle } from '../lib/valueChoices';
import { FilterSelect } from './FilterSelect';

/** Narrows a list to one kind of record, then to one record of it. */
export function RecordFilter({
  types,
  type,
  id,
  onChange,
}: {
  /** The kinds of record in the list. */
  readonly types: readonly string[];
  readonly type: string;
  readonly id: string;
  readonly onChange: (type: string, id: string) => void;
}) {
  const mayOpen = useRecordPath()(type, 'any') !== '';
  return (
    <>
      <FilterSelect
        label="Record"
        everything="All records"
        value={type}
        current={type && recordTitle(type)}
        options={types.map((option) => [option, recordTitle(option)] as const)}
        onChange={(next) => onChange(next, '')}
      />
      {type && mayOpen && (
        <span className="w-56 min-w-0 max-w-full">
          <RefPicker
            key={type}
            entity={type}
            name="record"
            label={`Which ${entityNoun(type)}`}
            placeholder={`All ${pluralNoun(entityNoun(type))}`}
            value={id}
            allowCreate={false}
            onChange={(next) => onChange(type, next)}
          />
        </span>
      )}
      {type && id && !mayOpen && (
        <Btn variant="ghost" size="sm" onClick={() => onChange(type, '')}>
          Only one record: show all
        </Btn>
      )}
    </>
  );
}
