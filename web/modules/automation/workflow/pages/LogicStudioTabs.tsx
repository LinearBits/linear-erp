import { useState } from 'react';
import { GitCompareIcon, HistoryIcon, PlayIcon, RotateCcwIcon, ZapIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Field, Notice, TextArea } from '@linearbits/sdk/ui';
import { ErpColumns, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { TraceSteps } from '../decision-graph/TraceSteps';
import { readExplanation } from '../decision-graph/trace';
import type { LogicRule, LogicTemplate } from '../lib/logicCatalog';
import type { EvaluateMode } from '../lib/logicStudio';
import type { WorkflowRevision } from '../lib/workflowApi';
import { JsonBlock } from '../components/JsonBlock';
import { ReadGate, type ReadState } from '../components/ReadGate';
import { RevisionList } from '../components/RevisionList';
import { LogicRevisionDiffSheet } from './LogicRevisionDiffSheet';
import { LogicScenarioRunner } from './LogicScenarioRunner';

/**
 * The Logic Studio's simulator, revisions, and rule-switch tabs. Like the
 * decision-tables tab, they only present: the page keeps the state (so a table
 * being edited survives a look at the simulator) and makes the calls.
 */

/** The path a simulated or executed rule took, from its trace's `decision_path`. */
function rulePath(value: unknown) {
  const body = value && typeof value === 'object' ? (value as Record<string, unknown>) : {};
  const trace = body['trace'];
  const path =
    trace && typeof trace === 'object' ? (trace as Record<string, unknown>)['decision_path'] : null;
  return readExplanation({ trace: path }).trace;
}

export function SimulatorTab({
  ruleKey,
  sample,
  input,
  result,
  templates,
  definition,
  definitionRead,
  mayEdit,
  busy,
  evaluating,
  onInput,
  onEvaluate,
  onInstall,
}: {
  readonly ruleKey: string;
  readonly sample?: Readonly<Record<string, unknown>> | undefined;
  readonly input: string;
  /** The last evaluation's answer (or its error); null before the first. */
  readonly result: { readonly value: unknown } | null;
  readonly templates: readonly LogicTemplate[];
  readonly definition: Record<string, unknown> | undefined;
  readonly definitionRead: ReadState;
  /** Running and installing the rule need workflowlogic:edit, as on the server. */
  readonly mayEdit: boolean;
  readonly busy: boolean;
  /** Which evaluation is in flight, if any. */
  readonly evaluating: EvaluateMode | null;
  readonly onInput: (input: string) => void;
  readonly onEvaluate: (mode: EvaluateMode) => void;
  readonly onInstall: (template: LogicTemplate) => void;
}) {
  return (
    <ErpStack>
      <ErpColumns cols={2}>
        <ErpSection
          id="rule-simulator"
          title="Rule simulator"
          description="Simulate reads only; Execute runs the rule live."
          resetKeys={[ruleKey]}
          landmark
          padded
          actions={
            <>
              <Btn
                size="xs"
                variant="ghost"
                disabled={(busy && evaluating !== 'simulate') || !ruleKey || !mayEdit}
                loading={evaluating === 'simulate'}
                icon={<PlayIcon aria-hidden="true" className="size-3" />}
                onClick={() => onEvaluate('simulate')}
              >
                Simulate
              </Btn>
              <Btn
                size="xs"
                variant="primary"
                disabled={(busy && evaluating !== 'execute') || !ruleKey || !mayEdit}
                loading={evaluating === 'execute'}
                icon={<ZapIcon aria-hidden="true" className="size-3" />}
                onClick={() => onEvaluate('execute')}
              >
                Execute
              </Btn>
            </>
          }
        >
          <ErpStack tight>
            <Field
              label="Input JSON"
              hint="An object with the rule's inputs, such as amount."
              dense
            >
              <TextArea
                rows={6}
                spellCheck={false}
                value={input}
                onChange={(e) => onInput(e.target.value)}
                className="font-mono text-xs"
              />
            </Field>
            <div className="flex min-w-0 flex-col gap-1">
              <span className={cn(chromeText.xs, 'font-medium text-ink2')}>Evaluation output</span>
              {result ? (
                <>
                  {rulePath(result.value).length > 0 && (
                    <TraceSteps trace={rulePath(result.value)} />
                  )}
                  <JsonBlock label="Evaluation output" value={result.value} />
                </>
              ) : (
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  Run Simulate or Execute to evaluate the active rule.
                </p>
              )}
            </div>
          </ErpStack>
        </ErpSection>

        <ErpSection
          id="rule-definition"
          title="Starter templates & active definition"
          count={templates.length}
          resetKeys={[ruleKey]}
          padded
        >
          <ErpStack tight>
            {templates.length > 0 && (
              <ul className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0">
                {templates.map((tpl) => (
                  <li key={tpl.id} className="flex items-center justify-between gap-2 px-3 py-2">
                    <div className="min-w-0">
                      <div className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
                        {tpl.name}
                      </div>
                      {tpl.description && (
                        <div className={cn(chromeText.xs, 'truncate text-ink3')}>
                          {tpl.description}
                        </div>
                      )}
                    </div>
                    {!tpl.installable ? (
                      <Chip tone="good" icon={null}>
                        Applies already
                      </Chip>
                    ) : (
                      mayEdit && (
                        <Btn
                          size="xs"
                          variant="ghost"
                          disabled={busy}
                          aria-label={`Install ${tpl.name}`}
                          onClick={() => onInstall(tpl)}
                        >
                          Install
                        </Btn>
                      )
                    )}
                  </li>
                ))}
              </ul>
            )}
            <ReadGate read={definitionRead} ready={definition !== undefined} what="the definition">
              <JsonBlock label="Active definition" value={definition ?? {}} />
            </ReadGate>
          </ErpStack>
        </ErpSection>
      </ErpColumns>
      <LogicScenarioRunner ruleKey={ruleKey} sample={sample} mayEdit={mayEdit} disabled={busy} />
    </ErpStack>
  );
}

export function RevisionsTab({
  ruleKey,
  revisions,
  read,
  mayEdit,
  mayPublish,
  busy,
  onRestore,
  onLiveRestore,
}: {
  readonly ruleKey: string;
  /** Undefined until the rule's revisions are read. */
  readonly revisions: readonly WorkflowRevision[] | undefined;
  readonly read: ReadState;
  /** Restoring into the draft needs workflowlogic:edit, as on the server. */
  readonly mayEdit: boolean;
  /** Requesting a live rollback needs workflowlogic:publish, as on the server. */
  readonly mayPublish?: boolean | undefined;
  readonly busy: boolean;
  readonly onRestore: (revision: WorkflowRevision) => void;
  readonly onLiveRestore?: ((revision: WorkflowRevision) => void) | undefined;
}) {
  const [diffTarget, setDiffTarget] = useState<WorkflowRevision | null>(null);
  const diffIndex =
    diffTarget && revisions ? revisions.findIndex((r) => r.id === diffTarget.id) : -1;
  const previousRevision = diffIndex >= 0 && revisions ? revisions[diffIndex + 1] : undefined;
  return (
    <ErpSection
      id="rule-revisions"
      title="Rule revisions"
      count={revisions?.length}
      resetKeys={[ruleKey]}
      landmark
    >
      <ReadGate
        read={read}
        ready={revisions !== undefined}
        what="the revisions"
        className="m-[var(--erp-panel-pad,0.75rem)]"
      >
        {!revisions || revisions.length === 0 ? (
          <EmptyState
            className="py-8"
            icon={<HistoryIcon />}
            title="No revisions recorded yet"
            hint="Publish this business rule to create a versioned revision you can audit and restore."
          />
        ) : (
          <RevisionList
            revisions={revisions}
            action={(rev) => (
              <span className="flex flex-wrap items-center gap-1.5">
                {rev.content !== undefined && (
                  <Btn
                    size="xs"
                    variant="ghost"
                    icon={<GitCompareIcon aria-hidden="true" className="size-3" />}
                    onClick={() => setDiffTarget(rev)}
                  >
                    Diff
                  </Btn>
                )}
                {mayPublish && onLiveRestore && rev.status !== 'published' && (
                  <Btn size="xs" variant="ghost" disabled={busy} onClick={() => onLiveRestore(rev)}>
                    Restore live
                  </Btn>
                )}
                {mayEdit && (
                  <Btn
                    size="xs"
                    variant="ghost"
                    disabled={busy}
                    icon={<RotateCcwIcon aria-hidden="true" className="size-3" />}
                    onClick={() => onRestore(rev)}
                  >
                    Restore to draft
                  </Btn>
                )}
              </span>
            )}
          />
        )}
      </ReadGate>
      <LogicRevisionDiffSheet
        revision={diffTarget}
        baseline={previousRevision?.content ?? {}}
        baselineLabel={previousRevision ? `v${previousRevision.version}` : 'empty'}
        onClose={() => setDiffTarget(null)}
      />
    </ErpSection>
  );
}

export function RuleSwitchesTab({
  rules,
  switches,
  read,
  mayConfigure,
  busy,
  onToggle,
}: {
  readonly rules: readonly LogicRule[];
  /** Undefined until the workspace's settings are read. */
  readonly switches: Readonly<Record<string, boolean>> | undefined;
  readonly read: ReadState;
  /** Switching needs workflows:configure, as on the server. */
  readonly mayConfigure: boolean;
  readonly busy: boolean;
  readonly onToggle: (ruleKey: string, enabled: boolean) => void;
}) {
  return (
    <ErpSection
      id="rule-switches"
      title="Workspace logic rule switches"
      count={rules.length}
      landmark
      padded
    >
      <ErpStack tight>
        <Notice
          badge="Runtime"
          badgeTone="default"
          title="Control which business rules run the custom Logic Engine vs built-in defaults"
          description="Toggling a switch off immediately falls back to deterministic Go defaults for that rule without deleting your tables."
        />
        <ReadGate read={read} ready={switches !== undefined} what="the rule switches">
          <ul
            aria-label="Rule switches"
            className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
          >
            {rules.map((rule) => {
              const enabled = switches?.[rule.key] !== false;
              return (
                <li key={rule.key} className="px-3 py-2.5">
                  <ErpSwitch
                    label={rule.title}
                    hint={
                      <>
                        <span className="font-mono">{rule.key}</span>
                        {` · ${enabled ? 'Custom logic on' : 'Using default'}`}
                      </>
                    }
                    checked={enabled}
                    busy={busy}
                    disabled={!mayConfigure}
                    onChange={(next) => onToggle(rule.key, next)}
                  />
                </li>
              );
            })}
          </ul>
        </ReadGate>
      </ErpStack>
    </ErpSection>
  );
}
