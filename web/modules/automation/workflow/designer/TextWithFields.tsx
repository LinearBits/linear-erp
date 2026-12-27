import { useMemo } from 'react';
import { chromeText, cn, Field, RADIUS_CTRL, TextArea, TextInput } from '@linearbits/sdk/ui';
import { hasTemplate } from '../lib/actions';
import { textChoices, textParts } from '../lib/valueChoices';
import type { Choice } from '../components/ChoicePicker';
import { MONO_CLS } from './fieldKit';
import { useStepScope } from './stepScope';
import { TemplateHelper } from './TemplateHelper';
import { useInsertAtCursor } from './useInsertAtCursor';

interface TextProps {
  readonly label: string;
  readonly value: string;
  readonly onChange: (value: string) => void;
  readonly rows?: number | undefined;
  readonly required?: boolean | undefined;
  readonly placeholder?: string | undefined;
  readonly hint?: string | undefined;
}

/** Code or an expression, with a list of the names it can use. */
export function CodeWithFields({
  label,
  value,
  onChange,
  rows = 4,
  placeholder,
  hint,
  choices,
}: TextProps & { readonly choices: readonly Choice[] }) {
  const { ref, insert } = useInsertAtCursor(value, onChange);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <Field label={label} hint={hint}>
        <TextArea
          ref={ref}
          rows={rows}
          spellCheck={false}
          className={MONO_CLS}
          value={value}
          placeholder={placeholder}
          onChange={(event) => onChange(event.target.value)}
        />
      </Field>
      <TemplateHelper label={label} choices={choices} onInsert={insert} />
    </div>
  );
}

/**
 * A text that can hold fields of the record and answers of earlier steps. They
 * are chosen by name and stand in the text as `{{entity.total}}`; the line
 * under it reads the text with their names.
 */
export function TextWithFields({
  label,
  value,
  onChange,
  rows = 1,
  required = false,
  placeholder,
  hint,
  dense = false,
}: TextProps & { readonly dense?: boolean | undefined }) {
  const scope = useStepScope();
  const { ref, insert } = useInsertAtCursor(value, onChange);
  const choices = useMemo(() => textChoices(scope), [scope]);
  const parts = useMemo(() => textParts(value, scope), [scope, value]);
  const control = {
    ref,
    value,
    placeholder,
    onChange: (event: { readonly target: { readonly value: string } }) =>
      onChange(event.target.value),
  };
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <Field label={label} required={required} hint={hint} dense={dense}>
        {rows > 1 ? <TextArea rows={rows} {...control} /> : <TextInput {...control} />}
      </Field>
      {hasTemplate(value) && (
        <p className={cn(chromeText.xs, 'text-ink3 wrap-anywhere')}>
          Reads:{' '}
          {parts.map((part, index) => (
            <span
              key={`${index}:${part.text}`}
              className={cn(
                part.filled && [RADIUS_CTRL, 'bg-accentbg px-1 font-medium text-accent'],
              )}
            >
              {part.text}
            </span>
          ))}
        </p>
      )}
      <TemplateHelper label={label} choices={choices} onInsert={insert} />
    </div>
  );
}
