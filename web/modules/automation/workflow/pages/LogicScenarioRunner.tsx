import { useState } from 'react';
import { CheckCircle2Icon, PlayIcon, XCircleIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, TextArea } from '@linearbits/sdk/ui';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { keepScenarios, keptScenarios } from '../lib/keptScenarios';
import { evaluateRule } from '../lib/logicStudio';

export interface ScenarioCase {
  readonly name: string;
  readonly input: Record<string, unknown>;
  readonly expected?: Readonly<Record<string, unknown>> | undefined;
}

export interface ScenarioResult {
  readonly name: string;
  readonly status: 'pass' | 'fail' | 'error';
  readonly durationMs: number;
  readonly output?: unknown;
  readonly mismatches?: readonly string[];
  readonly error?: string;
}

const STATUS_WORDS: Readonly<Record<ScenarioResult['status'], string>> = {
  pass: 'As expected',
  fail: 'Something else',
  error: 'Failed',
};

function starterScenariosJson(sample: Readonly<Record<string, unknown>> | undefined): string {
  const base = sample && Object.keys(sample).length > 0 ? sample : { amount: 250, quantity: 3 };
  return JSON.stringify([{ name: 'An ordinary case', input: base, expected: {} }], null, 2);
}

/** Parses a JSON array of test scenarios for the batch runner. */
export function parseScenarioCases(raw: string): ScenarioCase[] {
  const parsed: unknown = JSON.parse(raw);
  if (!Array.isArray(parsed) || parsed.length === 0) {
    throw new Error('Write a list with at least one case.');
  }
  return parsed.map((item, idx) => {
    if (!item || typeof item !== 'object' || Array.isArray(item)) {
      throw new Error(`Case ${idx + 1} has to be an object with an "input".`);
    }
    const obj = item as Record<string, unknown>;
    const input = obj['input'];
    if (!input || typeof input !== 'object' || Array.isArray(input)) {
      throw new Error(`Case ${idx + 1} has no "input" object.`);
    }
    const expectedRaw = obj['expected'];
    const expected =
      expectedRaw && typeof expectedRaw === 'object' && !Array.isArray(expectedRaw)
        ? (expectedRaw as Record<string, unknown>)
        : undefined;
    const name =
      typeof obj['name'] === 'string' && obj['name'].trim()
        ? obj['name'].trim()
        : `Case ${idx + 1}`;
    return { name, input: input as Record<string, unknown>, expected };
  });
}

function extractOutputMap(raw: unknown): Record<string, unknown> {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {};
  const obj = raw as Record<string, unknown>;
  const nested = obj['output'] ?? obj['result'];
  if (nested && typeof nested === 'object' && !Array.isArray(nested)) {
    return nested as Record<string, unknown>;
  }
  return obj;
}

/** Compares every expected key strictly (via JSON serialization) against actual output. */
export function diffExpectedOutput(
  actual: Record<string, unknown>,
  expected: Readonly<Record<string, unknown>> | undefined,
): string[] {
  if (!expected) return [];
  const mismatches: string[] = [];
  for (const [key, want] of Object.entries(expected)) {
    const got = actual[key];
    if (JSON.stringify(got) !== JSON.stringify(want)) {
      mismatches.push(`${key}: expected ${JSON.stringify(want)}, answered ${JSON.stringify(got)}`);
    }
  }
  return mismatches;
}

/**
 * Many cases put to the saved rule at once, each with what it should answer.
 * They stay in this browser until they are changed. Mount it anew for another rule.
 */
export function LogicScenarioRunner({
  ruleKey,
  sample,
  disabled,
}: {
  readonly ruleKey: string;
  readonly sample: Readonly<Record<string, unknown>> | undefined;
  readonly disabled: boolean;
}) {
  const [typed, setTyped] = useState(() => keptScenarios(ruleKey));
  const text = typed || starterScenariosJson(sample);
  const [running, setRunning] = useState(false);
  const [parseError, setParseError] = useState<string | null>(null);
  const [results, setResults] = useState<readonly ScenarioResult[] | null>(null);

  const type = (next: string) => {
    setTyped(next);
    keepScenarios(ruleKey, next);
  };

  const runAll = async () => {
    setParseError(null);
    let cases: ScenarioCase[];
    try {
      cases = parseScenarioCases(text);
    } catch (err) {
      setParseError(err instanceof Error ? err.message : 'This is not JSON yet.');
      return;
    }
    setRunning(true);
    const next: ScenarioResult[] = [];
    for (const c of cases) {
      const started = performance.now();
      try {
        const raw = await evaluateRule(ruleKey, 'simulate', c.input);
        const durationMs = Math.max(0, Math.round(performance.now() - started));
        const output = extractOutputMap(raw);
        const mismatches = diffExpectedOutput(output, c.expected);
        next.push({
          name: c.name,
          status: mismatches.length > 0 ? 'fail' : 'pass',
          durationMs,
          output,
          mismatches,
        });
      } catch (err) {
        const durationMs = Math.max(0, Math.round(performance.now() - started));
        next.push({
          name: c.name,
          status: 'error',
          durationMs,
          error: err instanceof Error ? err.message : 'The rule could not be tried.',
        });
      }
    }
    setResults(next);
    setRunning(false);
  };

  const passed = results?.filter((r) => r.status === 'pass').length ?? 0;

  return (
    <ErpSection
      id="rule-batch-scenarios"
      title="Many cases at once"
      description="Each case is put to the rule as it is saved. Your cases stay in this browser."
      count={results ? results.length : undefined}
      padded
      actions={
        <Btn
          size="xs"
          variant="primary"
          disabled={disabled || running}
          loading={running}
          icon={<PlayIcon aria-hidden="true" className="size-3" />}
          onClick={() => void runAll()}
        >
          Try all of them
        </Btn>
      }
    >
      <ErpStack tight>
        <Field
          label="Cases, as JSON"
          hint='A list of { "name", "input": { … }, "expected": { … } }. What is not in "expected" is not compared.'
          error={parseError ?? undefined}
          dense
        >
          <TextArea
            rows={6}
            spellCheck={false}
            value={text}
            onChange={(e) => type(e.target.value)}
            className="font-mono text-xs"
          />
        </Field>
        {results && (
          <div className="flex flex-col gap-2">
            <div className="flex items-center gap-2">
              <Chip tone={passed === results.length ? 'good' : 'warn'} icon={null}>
                {passed} of {results.length} as expected
              </Chip>
            </div>
            <ul
              aria-label="What each case answered"
              className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
            >
              {results.map((r, idx) => (
                <li key={`${r.name}-${idx}`} className="flex flex-col gap-1 px-3 py-2">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="flex items-center gap-1.5">
                      {r.status === 'pass' ? (
                        <CheckCircle2Icon aria-hidden="true" className="size-3.5 text-good" />
                      ) : (
                        <XCircleIcon aria-hidden="true" className="size-3.5 text-bad" />
                      )}
                      <span className={cn(chromeText.sm, 'font-medium text-ink')}>{r.name}</span>
                    </span>
                    <span className={cn(chromeText.xs, 'font-mono text-ink3 tabular-nums')}>
                      {STATUS_WORDS[r.status]} · {r.durationMs} ms
                    </span>
                  </div>
                  {r.error && <p className={cn(chromeText.xs, 'm-0 text-bad')}>{r.error}</p>}
                  {r.mismatches && r.mismatches.length > 0 && (
                    <ul className={cn(chromeText.xs, 'm-0 list-disc ps-5 font-mono text-bad')}>
                      {r.mismatches.map((m) => (
                        <li key={m}>{m}</li>
                      ))}
                    </ul>
                  )}
                </li>
              ))}
            </ul>
          </div>
        )}
      </ErpStack>
    </ErpSection>
  );
}
