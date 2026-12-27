import { Field, TextArea } from '@linearbits/sdk/ui';

/** The text as a JSON object, or null while it is not one. */
export function scenarioInput(raw: string): Record<string, unknown> | null {
  try {
    const parsed: unknown = JSON.parse(raw);
    return parsed !== null && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : null;
  } catch {
    return null;
  }
}

/** What a rule is told, typed as the document it receives. */
export function ScenarioRequest({
  label = 'What the rule is told, as JSON',
  hint,
  value,
  rows = 8,
  onChange,
}: {
  readonly label?: string | undefined;
  readonly hint?: string | undefined;
  readonly value: string;
  readonly rows?: number | undefined;
  readonly onChange: (next: string) => void;
}) {
  return (
    <Field
      label={label}
      hint={hint}
      error={scenarioInput(value) ? null : 'This is not a JSON object yet.'}
    >
      <TextArea
        rows={rows}
        spellCheck={false}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        className="font-mono text-xs"
      />
    </Field>
  );
}
