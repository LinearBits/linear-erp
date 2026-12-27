import { useState, type ReactNode } from 'react';
import { ListPlusIcon, PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, Hint, RADIUS_CTRL, TextArea } from '@linearbits/sdk/ui';
import { formatList } from '@erp/kit/format';
import { hasTemplate } from '../lib/actions';
import type { FieldGroups } from '../lib/fieldGroups';
import { objectText, readValueLines, writeValueLines, type ValueLine } from '../lib/objectValues';
import { fieldText, findField, type FieldChoice } from '../lib/recordFields';
import { ChoicePicker } from '../components/ChoicePicker';
import { MONO_CLS } from './fieldKit';
import { RemoveLine } from './RemoveLine';
import { useSettingsFocus } from './useSettingsFocus';
import { ValueField } from './ValueField';

function textProblem(text: string, object: boolean): string | undefined {
  if (!text.trim() || hasTemplate(text)) return undefined;
  try {
    const parsed = JSON.parse(text) as unknown;
    return object && (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed))
      ? 'Enter names with values between { and }'
      : undefined;
  } catch {
    return object ? 'This is not valid JSON yet' : undefined;
  }
}

interface ObjectFieldProps {
  readonly label: string;
  readonly value: unknown;
  readonly onValue: (value: unknown) => void;
  /** The names that can be chosen. */
  readonly fields: readonly FieldChoice[];
  /** Every name there is, when only some of them can be chosen. */
  readonly known?: readonly FieldChoice[] | undefined;
  /** Names that are stored inside a group. */
  readonly groups?: FieldGroups | undefined;
  /** A name that is not on the list may be right too. */
  readonly loose?: boolean | undefined;
  /** Names a new record needs before it can be made. */
  readonly needed?: readonly FieldChoice[] | undefined;
  /** A line can also empty a field of the record. */
  readonly clears?: boolean | undefined;
  readonly required?: boolean | undefined;
  /** What the step does while nothing is listed. */
  readonly emptyHint?: string | undefined;
  readonly addLabel?: string | undefined;
  readonly placeholder?: string | undefined;
  /** Must be an object; other inputs also take plain text. */
  readonly object?: boolean | undefined;
  /** Why the names are not listed. */
  readonly notice?: ReactNode;
}

function ValueRow({
  line,
  position,
  choice,
  fields,
  loose,
  clears,
  onChange,
  onRemove,
}: {
  readonly line: ValueLine;
  readonly position: number;
  readonly choice: FieldChoice | undefined;
  /** The names no other line has. */
  readonly fields: readonly FieldChoice[];
  readonly loose: boolean;
  readonly clears: boolean;
  readonly onChange: (line: ValueLine) => void;
  readonly onRemove: () => void;
}) {
  const label = choice?.label ?? (loose ? line.field : fieldText(line.field));
  const rename = (field: string) => {
    const kind = fields.find((other) => other.name === field)?.kind;
    onChange({ field, value: kind === choice?.kind ? line.value : undefined });
  };
  return (
    <li
      data-row-key={position}
      className={cn(RADIUS_CTRL, 'flex flex-col gap-1.5 border border-edge bg-panel2 p-2')}
    >
      <div className="flex items-start gap-1">
        <div className="min-w-0 flex-1">
          <ChoicePicker
            label={`Field ${position}`}
            placeholder={fields.length > 0 ? 'Choose a field' : 'Type a name'}
            value={line.field}
            // A line without a name was just added.
            openAtOnce={line.field === ''}
            unknownLabel={label}
            choices={fields.map(({ name, label: text }) => ({ value: name, label: text }))}
            onChange={rename}
            onType={loose || fields.length === 0 ? rename : undefined}
            typeLabel={(text) => `Use the name “${text}”`}
            empty={fields.length === 0 ? 'Type a name' : undefined}
          />
        </div>
        <RemoveLine
          label={line.field ? `Remove ${label}` : `Remove field ${position}`}
          className="mt-1"
          onRemove={onRemove}
        />
      </div>
      {line.raw !== undefined ? (
        <Hint>Set to a list or a group of values. Use “Write it as text” below to change it.</Hint>
      ) : (
        line.field && (
          <ValueField
            key={line.field}
            inLine
            name={`value-${line.field}`}
            target={{
              label,
              kind: choice?.kind,
              record: choice?.record,
              options: choice?.options,
            }}
            value={line.value}
            clears={clears}
            onChange={(value) => onChange({ field: line.field, value })}
          />
        )
      )}
      {line.field && !choice && !loose && fields.length > 0 && (
        <p role="alert" className={cn(chromeText.xs, 'text-warn')}>
          This kind of record has no field “{line.field}”. Choose another one, or remove it.
        </p>
      )}
    </li>
  );
}

/** Names with values: the fields a step writes or searches by, or what it sends to something else. */
export function ObjectField({
  label,
  value,
  onValue,
  fields,
  known = fields,
  groups,
  loose = false,
  needed = [],
  clears = false,
  required = false,
  emptyHint,
  addLabel = 'Add a field',
  placeholder,
  object = true,
  notice,
}: ObjectFieldProps) {
  const [asText, setAsText] = useState(false);
  const settings = useSettingsFocus();
  const lines = readValueLines(value, groups);
  if (asText || !lines) {
    const text = objectText(value, groups);
    return (
      <div ref={settings} className="flex min-w-0 flex-col gap-2">
        <Field
          label={label}
          required={required}
          error={textProblem(text, object)}
          hint="As JSON, with the stored names. Templates such as {{entity.id}} are filled in when the step runs."
        >
          <TextArea
            rows={6}
            spellCheck={false}
            className={MONO_CLS}
            value={text}
            placeholder={placeholder}
            onChange={(event) => onValue(event.target.value)}
          />
        </Field>
        {lines ? (
          <Btn variant="quiet" size="xs" className="self-start" onClick={() => setAsText(false)}>
            Show as a list
          </Btn>
        ) : (
          <Hint>This says more than a list of fields can show, so it stays text.</Hint>
        )}
      </div>
    );
  }
  const write = (next: readonly ValueLine[]) => onValue(writeValueLines(next));
  const named = new Set(lines.map((line) => line.field));
  const missing = needed.filter((field) => !named.has(field.name));
  return (
    <div ref={settings} className="flex min-w-0 flex-col gap-2">
      <h4 className={cn(chromeText.sm, 'm-0 text-ink2')}>
        {label}
        {required && (
          <span aria-hidden="true" className="text-bad">
            {' *'}
          </span>
        )}
      </h4>
      {notice}
      {lines.length === 0 && emptyHint && <Hint>{emptyHint}</Hint>}
      {lines.length > 0 && (
        <ul className="flex flex-col gap-2" aria-label={label}>
          {lines.map((line, index) => (
            <ValueRow
              key={index}
              line={line}
              position={index + 1}
              choice={findField(known, line.field)}
              fields={fields.filter(({ name }) => name === line.field || !named.has(name))}
              loose={loose}
              clears={clears}
              onChange={(next) => write(lines.map((old, at) => (at === index ? next : old)))}
              onRemove={() => write(lines.filter((_, at) => at !== index))}
            />
          ))}
        </ul>
      )}
      {missing.length > 0 && (
        <div className="flex flex-col items-start gap-1">
          <p className={cn(chromeText.xs, 'text-warn')}>
            Also needs {formatList(missing.map((field) => field.label))}.
          </p>
          <Btn
            variant="ghost"
            size="xs"
            icon={<ListPlusIcon aria-hidden="true" className="size-3.5" />}
            onClick={() =>
              write([...lines, ...missing.map(({ name }) => ({ field: name, value: undefined }))])
            }
          >
            Add {missing.length === 1 ? 'it' : 'them'}
          </Btn>
        </div>
      )}
      <Btn
        variant="ghost"
        icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
        // One line without a name at a time: the names are what tells them apart.
        disabled={named.has('')}
        onClick={() => write([...lines, { field: '', value: undefined }])}
      >
        {addLabel}
      </Btn>
      <Btn variant="quiet" size="xs" className="self-start" onClick={() => setAsText(true)}>
        Write it as text
      </Btn>
    </div>
  );
}
