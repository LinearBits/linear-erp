import { useState } from 'react';
import { Code2Icon, PlayIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing, TextArea } from '@linearbits/sdk/ui';
import { stepVerdict } from '../decision-graph/TraceSteps';
import { readExplanation } from '../decision-graph/trace';

/**
 * A server answer as the box shows it: the decision's result, and under it
 * what each table and switch decided, when the answer carries its trace.
 */
function answerText(raw: unknown): string {
  const answer = readExplanation(raw);
  if (answer.trace.length === 0) return JSON.stringify(raw, null, 2);
  const verdicts = answer.trace
    .map((step) => {
      const verdict = stepVerdict(step);
      return verdict ? `// ${step.name}: ${verdict}` : null;
    })
    .filter((line): line is string => line !== null);
  return [JSON.stringify(answer.result, null, 2), ...verdicts].join('\n');
}

/** The scenario as a JSON object, or null while the text is not one. */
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

/**
 * A scenario to try a decision table with: the input as JSON and a result
 * box, which shows `preview` until the saved table is evaluated on the server
 * for that input.
 */
export function ScenarioTest({
  value,
  onChange,
  summary,
  preview,
  onServerEvaluate,
}: {
  readonly value: string;
  readonly onChange: (next: string) => void;
  readonly summary: string;
  readonly preview: string;
  readonly onServerEvaluate?: ((input: Record<string, unknown>) => Promise<unknown>) | undefined;
}) {
  const [server, setServer] = useState<{ readonly input: string; readonly text: string } | null>(
    null,
  );
  const [testing, setTesting] = useState(false);
  const input = scenarioInput(value);

  const evaluate = async () => {
    if (!onServerEvaluate || !input) return;
    setTesting(true);
    try {
      setServer({ input: value, text: answerText(await onServerEvaluate(input)) });
    } catch (err) {
      const error = err instanceof Error ? err.message : 'Failed';
      setServer({ input: value, text: JSON.stringify({ error }, null, 2) });
    } finally {
      setTesting(false);
    }
  };

  return (
    <div className="grid gap-[var(--erp-gap,0.5rem)] rounded-[var(--radius)] border border-edge bg-panel2 p-[var(--erp-panel-pad,0.75rem)] md:grid-cols-2">
      <Field
        label="Live scenario test JSON"
        dense
        error={input ? null : 'Enter a JSON object to preview the matched rows.'}
      >
        <TextArea
          rows={4}
          spellCheck={false}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          className="font-mono text-xs"
        />
      </Field>
      <div className="flex flex-col gap-2">
        <div className="flex items-center justify-between gap-2">
          <span className={cn(chromeText.xs, 'flex items-center gap-1 font-medium text-ink2')}>
            <Code2Icon className="size-3" aria-hidden="true" />
            {summary}
          </span>
          {onServerEvaluate && (
            <Btn
              size="xs"
              variant="ghost"
              icon={<PlayIcon aria-hidden="true" className="size-3" />}
              disabled={!input}
              loading={testing}
              onClick={() => void evaluate()}
            >
              {testing ? 'Evaluating…' : 'Evaluate on server'}
            </Btn>
          )}
        </div>
        <pre
          tabIndex={0}
          role="region"
          aria-label="Scenario result"
          className={cn(
            focusRing,
            'max-h-32 overflow-auto rounded-[var(--radius)] border border-edge bg-panel p-2 font-mono text-xs text-ink2',
          )}
        >
          {server?.input === value
            ? server.text
            : input
              ? preview
              : '// Fix JSON syntax to preview matched rows'}
        </pre>
      </div>
    </div>
  );
}
