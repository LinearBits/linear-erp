import { XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, Hint, TextArea } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { ChoicePicker } from '../components/ChoicePicker';
import { splitList, listText, unquoted } from '../decision-table/cells';
import { DayValueInput, ManyChoices, ValueInput } from '../decision-table/CellInputs';
import type { TypedValues } from '../decision-table/trialValues';
import type { RuleField, RuleOption } from '../lib/ruleFields';

/** One value the rule is told, by what the field holds. */
function TryInput({
  field,
  roles,
  value,
  onChange,
}: {
  readonly field: RuleField;
  readonly roles: readonly RuleOption[];
  readonly value: string;
  readonly onChange: (text: string) => void;
}) {
  if (field.kind === 'data') {
    return (
      <TextArea
        aria-label={field.label}
        rows={4}
        spellCheck={false}
        className="font-mono text-xs"
        value={value}
        onChange={(event) => onChange(event.target.value)}
      />
    );
  }
  if (field.kind === 'date') {
    return (
      <DayValueInput
        name={field.label}
        parts={{ mode: 'date', date: unquoted(value), days: '' }}
        onChange={(parts) => onChange(parts.date)}
      />
    );
  }
  const options = field.kind === 'roles' ? roles : field.options;
  if ((field.kind === 'list' || field.kind === 'roles') && options) {
    return (
      <ManyChoices
        name={field.label}
        values={splitList(value).map(unquoted)}
        options={options}
        onChange={(values) => onChange(listText(values))}
      />
    );
  }
  return (
    <ValueInput name={field.label} field={field} roles={roles} value={value} onChange={onChange} />
  );
}

/** What a rule is told, field by field; one that is not on the form is added by its name. */
export function LogicTryFields({
  fields,
  shown,
  values,
  roles,
  add,
  blankHint,
  onType,
  onAdd,
}: {
  readonly fields: readonly RuleField[];
  readonly shown: ReadonlySet<string>;
  readonly values: TypedValues;
  readonly roles: readonly RuleOption[];
  /** "Change another field" */
  readonly add: string;
  /** What an empty field means. */
  readonly blankHint?: string | undefined;
  readonly onType: (path: string, text: string) => void;
  readonly onAdd: (path: string) => void;
}) {
  const listed = fields.filter((field) => shown.has(field.path));
  const more = fields.filter((field) => !shown.has(field.path));
  return (
    <ErpStack tight>
      {listed.length > 0 && (
        <div className="grid gap-3 sm:grid-cols-2">
          {listed.map((field) => {
            const value = values[field.path] ?? '';
            const hint =
              field.kind === 'data' ? 'A list or a document, as JSON.' : field.description;
            return (
              <div
                key={field.path}
                data-row-key={field.path}
                className="flex min-w-0 flex-col gap-1"
              >
                <span aria-hidden="true" className={cn(chromeText.xs, 'font-medium text-ink2')}>
                  {field.label}
                </span>
                <div className="flex items-start gap-1 [&>*:first-child]:min-w-0 [&>*:first-child]:flex-1">
                  <TryInput
                    field={field}
                    roles={roles}
                    value={value}
                    onChange={(text) => onType(field.path, text)}
                  />
                  {value !== '' && (
                    <Btn
                      size="xs"
                      variant="quiet"
                      aria-label={`Leave ${field.label} out`}
                      title="Leave it out"
                      icon={<XIcon aria-hidden="true" className="size-3" />}
                      onClick={() => onType(field.path, '')}
                    />
                  )}
                </div>
                {hint && <Hint>{hint}</Hint>}
              </div>
            );
          })}
        </div>
      )}
      {listed.length > 0 && blankHint && <p className="m-0 text-xs text-ink3">{blankHint}</p>}
      {more.length > 0 && (
        <Field label={add} dense className="max-w-sm">
          <ChoicePicker
            label={add}
            value=""
            placeholder="Search the fields"
            choices={more.map((field) => ({ value: field.path, label: field.label }))}
            onChange={onAdd}
          />
        </Field>
      )}
    </ErpStack>
  );
}
