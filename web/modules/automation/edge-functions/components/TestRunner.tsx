import { useId, useMemo, type Ref } from 'react';
import { Btn, Chip, chromeText, cn, Field, TextArea } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { formatCount } from '@erp/kit/format';
import { parsePayload, resultText, type InvocationRun } from '../lib/functions';
import type { RunnerResult } from '../lib/useTestRunner';

/** The inspector beside the editor: target, payload, result, and this session's runs. */
export function TestRunner({
  target,
  payload,
  onPayloadChange,
  onFormat,
  onClearHistory,
  payloadError,
  payloadRef,
  result,
  history,
  running,
  wrap,
}: {
  readonly target: string;
  readonly payload: string;
  readonly onPayloadChange: (payload: string) => void;
  readonly onFormat: () => void;
  readonly onClearHistory: () => void;
  /** Why the last invoke could not parse the payload; cleared once it is edited. */
  readonly payloadError: string | null;
  readonly payloadRef: Ref<HTMLTextAreaElement>;
  readonly result: RunnerResult | null;
  readonly history: readonly InvocationRun[];
  readonly running: boolean;
  readonly wrap: boolean;
}) {
  const [pretty, setPretty] = useScreenPref<boolean>('prettyResult', true);
  const valid = useMemo(() => {
    try {
      parsePayload(payload);
      return true;
    } catch {
      return false;
    }
  }, [payload]);
  const resultBody = useMemo(
    () =>
      result ? resultText(result.value, pretty) : '// Click Invoke to test the selected function',
    [result, pretty],
  );
  const resultId = useId();
  const runsId = useId();
  return (
    <ErpStack className="p-[var(--erp-panel-pad,0.75rem)]">
      <p className={cn(chromeText.xs, 'min-w-0 truncate text-ink3')}>
        Target <code className="font-mono text-ink">{target || '—'}</code>
      </p>
      <Field
        label="JSON payload"
        hint="Sent to the function as its input. Leave it blank to send {}."
        error={payloadError}
        dense
      >
        <TextArea
          ref={payloadRef}
          rows={6}
          value={payload}
          onChange={(e) => onPayloadChange(e.target.value)}
          wrap={wrap ? 'soft' : 'off'}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          className="resize-y font-mono text-xs"
        />
      </Field>

      <ErpToolbar
        label="Payload options"
        start={
          <span className={cn(chromeText.xs, valid ? 'text-ink3' : 'text-warn')} role="status">
            {valid ? 'Valid JSON' : 'Invalid JSON'}
          </span>
        }
        end={
          <>
            <Btn variant="quiet" size="xs" onClick={onFormat}>
              Format JSON
            </Btn>
            <Btn variant="quiet" size="xs" disabled={!payload} onClick={() => onPayloadChange('')}>
              Clear payload
            </Btn>
          </>
        }
      />
      <ErpStack tight>
        <ErpToolbar
          label="Result options"
          start={
            <span id={resultId} className={cn(chromeText.xs, 'font-medium text-ink3')}>
              Invocation result
            </span>
          }
          end={
            <span className="inline-flex items-center gap-1.5">
              {result && <CopyButton value={resultBody} label="Copy invocation result" />}
              <ErpSwitch label="Pretty-print" checked={pretty} onChange={setPretty} />
            </span>
          }
        />
        <pre
          role="region"
          aria-labelledby={resultId}
          aria-busy={running || undefined}
          tabIndex={0}
          className={cn(
            'max-h-80 min-h-36 overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-2 font-mono text-xs text-ink2',
            wrap && 'break-words whitespace-pre-wrap',
          )}
        >
          {resultBody}
        </pre>
      </ErpStack>

      {history.length > 0 && (
        <ErpStack as="section" tight aria-labelledby={runsId}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3
              id={runsId}
              className={cn(
                chromeText.xs,
                'm-0 flex items-baseline gap-1.5 font-semibold tracking-wide text-ink3 uppercase',
              )}
            >
              Recent runs
              <span className="erp-num font-medium normal-case">
                <span className="sr-only">(</span>
                {formatCount(history.length)}
                <span className="sr-only">)</span>
              </span>
            </h3>
            <Btn variant="quiet" size="xs" onClick={onClearHistory} disabled={running}>
              Clear history
            </Btn>
          </div>
          <ol className="divide-y divide-edge rounded-[var(--radius)] border border-edge">
            {history.map((run) => (
              <li
                key={run.id}
                className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.375rem)] text-xs"
              >
                <span className="min-w-0">
                  <span className="flex min-w-0 items-baseline gap-1.5 font-mono">
                    <Timestamp value={run.at} show="time" seconds className="erp-num text-ink3" />
                    <span className="truncate text-ink">{run.name}</span>
                  </span>
                  <span className="block truncate text-ink3" title={run.preview}>
                    {run.preview}
                  </span>
                </span>
                <Chip tone={run.ok ? 'good' : 'bad'} icon={null}>
                  <span className="erp-num">
                    {run.ok ? `${formatCount(run.durationMs)} ms` : 'Error'}
                  </span>
                </Chip>
                {run.name === target && run.payload !== undefined && (
                  <Btn
                    size="xs"
                    variant="quiet"
                    disabled={running || run.payload === payload}
                    className="col-span-2 justify-self-start"
                    onClick={() => onPayloadChange(run.payload ?? '')}
                  >
                    Restore payload
                  </Btn>
                )}
              </li>
            ))}
          </ol>
        </ErpStack>
      )}
    </ErpStack>
  );
}
