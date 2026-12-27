import { ActivityIcon, AlertCircleIcon, CheckCircle2Icon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { ErpSection } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import type { LogicExecutionRow } from '../lib/logicStudio';
import { JsonBlock } from '../components/JsonBlock';
import { ReadGate, type ReadState } from '../components/ReadGate';

/** Recent recorded executions of one business rule (`GET /logic/{key}/executions`). */
export function ExecutionsTab({
  ruleKey,
  executions,
  read,
}: {
  readonly ruleKey: string;
  readonly executions: readonly LogicExecutionRow[] | undefined;
  readonly read: ReadState;
}) {
  return (
    <ErpSection
      id="rule-executions"
      title="Recent runs"
      description="Each time this rule ran, with what it was given and what it decided."
      count={executions?.length}
      resetKeys={[ruleKey]}
      landmark
    >
      <ReadGate
        read={read}
        ready={executions !== undefined}
        what="the recent runs"
        className="m-[var(--erp-panel-pad,0.75rem)]"
      >
        {!executions || executions.length === 0 ? (
          <EmptyState
            className="py-8"
            icon={<ActivityIcon />}
            title="No runs yet"
            hint="Runs from checkout, workflows, and Execute appear here."
          />
        ) : (
          <ul aria-label="Rule runs" className="divide-y divide-edge">
            {executions.map((ex) => {
              const failed = Boolean(ex.error) || ex.status === 'failed' || ex.status === 'error';
              return (
                <li key={ex.id} className="px-3 py-2.5">
                  <details className="group">
                    <summary className="flex cursor-pointer list-none flex-wrap items-center gap-2">
                      <div className="flex min-w-0 flex-wrap items-center gap-2">
                        {failed ? (
                          <AlertCircleIcon
                            aria-hidden="true"
                            className="size-3.5 shrink-0 text-bad"
                          />
                        ) : (
                          <CheckCircle2Icon
                            aria-hidden="true"
                            className="size-3.5 shrink-0 text-good"
                          />
                        )}
                        <Chip tone={failed ? 'bad' : 'good'} icon={null}>
                          {failed ? 'Failed' : 'Finished'}
                        </Chip>
                        {ex.createdAt && (
                          <span className={cn(chromeText.xs, 'text-ink')}>
                            <Timestamp value={ex.createdAt} />
                          </span>
                        )}
                        {ex.durationMs !== null && (
                          <span className={cn(chromeText.xs, 'font-mono text-ink3 tabular-nums')}>
                            {ex.durationMs} ms
                          </span>
                        )}
                      </div>
                    </summary>
                    <div className="mt-2.5 grid gap-2 sm:grid-cols-2">
                      <JsonBlock label="Input" value={ex.input ?? {}} />
                      {ex.error ? (
                        <JsonBlock label="Error" value={{ error: ex.error }} />
                      ) : (
                        <JsonBlock label="Output" value={ex.output ?? {}} />
                      )}
                    </div>
                  </details>
                </li>
              );
            })}
          </ul>
        )}
      </ReadGate>
    </ErpSection>
  );
}
