import {
  ArrowRightIcon,
  BracesIcon,
  CheckCircle2Icon,
  GitForkIcon,
  LogInIcon,
  LogOutIcon,
  Table2Icon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { JsonBlock } from './JsonBlock';
import {
  branchLabel,
  isOtherwise,
  KIND_LABEL,
  type DecisionGraph,
  type GraphNode,
  type GraphNodeKind,
} from '../decision-graph/graph';
import { linkFrom, stepsInOrder } from '../decision-graph/graphEdit';
import type { TraceStep } from '../decision-graph/trace';
import { RuleSentences } from '../decision-table/RuleSentences';
import { SpokenChanges } from '../decision-table/SpokenValues';
import { answerValueWords } from '../decision-table/words';
import { answerLabel, readLabel, unlistedField, type RuleVocabulary } from '../lib/ruleFields';

const ICONS: Readonly<Record<GraphNodeKind, typeof Table2Icon>> = {
  request: LogInIcon,
  response: LogOutIcon,
  switch: GitForkIcon,
  table: Table2Icon,
  expression: BracesIcon,
};

function valueWords(value: unknown): string {
  if (value === undefined) return '—';
  if (value === null) return 'empty';
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  if (typeof value === 'string' || typeof value === 'number') return String(value);
  return JSON.stringify(value);
}

function NodeTraceDetails({
  stepTrace,
  node,
  words,
}: {
  readonly stepTrace: TraceStep;
  readonly node: GraphNode;
  readonly words: RuleVocabulary;
}) {
  return (
    <section className={cn(RADIUS_CTRL, 'space-y-2 border border-good/35 bg-goodbg/30 p-2.5')}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span
          className={cn(chromeText.xs, 'inline-flex items-center gap-1 font-semibold text-good')}
        >
          <CheckCircle2Icon className="size-3.5" aria-hidden="true" />
          Ran in this decision
        </span>
        {stepTrace.duration && (
          <span className={cn(chromeText.xs, 'font-mono text-ink3 tabular-nums')}>
            {stepTrace.duration}
          </span>
        )}
      </div>
      {stepTrace.changed.length > 0 && (
        <div className="space-y-1 text-xs text-ink2">
          <span className={cn(chromeText.xs, 'block font-medium text-ink2')}>Changed</span>
          <SpokenChanges
            changes={stepTrace.changed}
            nameOf={(path) => words.answerByPath.get(path) ?? unlistedField(path)}
            label={`Values changed by ${node.name}`}
          />
        </div>
      )}
      {(stepTrace.input !== undefined || stepTrace.output !== undefined) && (
        <details className="space-y-1.5">
          <summary className={cn(chromeText.xs, 'cursor-pointer font-medium text-ink2')}>
            Step input &amp; output
          </summary>
          <div className="mt-1.5 space-y-2">
            {stepTrace.input !== undefined && (
              <div>
                <span className={cn(chromeText.xs, 'mb-0.5 block text-ink3')}>Received</span>
                <JsonBlock label={`${node.name} received`} value={stepTrace.input} />
              </div>
            )}
            {stepTrace.output !== undefined && (
              <div>
                <span className={cn(chromeText.xs, 'mb-0.5 block text-ink3')}>Returned</span>
                <JsonBlock label={`${node.name} returned`} value={stepTrace.output} />
              </div>
            )}
          </div>
        </details>
      )}
    </section>
  );
}

/**
 * Side/bottom inspector for a read-only logic flow canvas. Clicking any step
 * on the canvas (or choosing one from the overview list) reveals its real
 * rules, branch conditions, expressions, and execution trace right in place.
 */
export function LogicFlowNodePanel({
  graph,
  selectedId,
  words,
  inputWords,
  trace,
  onSelect,
}: {
  readonly graph: DecisionGraph;
  readonly selectedId: string | null;
  readonly words: RuleVocabulary;
  /** Original rule vocabulary without downstream table outputs, for the Start node. */
  readonly inputWords?: RuleVocabulary | undefined;
  readonly trace: readonly TraceStep[] | null;
  readonly onSelect: (id: string | null) => void;
}) {
  const startWords = inputWords ?? words;
  const ordered = stepsInOrder(graph);
  const node = selectedId ? (graph.nodes.find((n) => n.id === selectedId) ?? null) : null;
  const stepTrace = node && trace ? trace.find((t) => t.nodeId === node.id) : undefined;
  const nameOf = (id: string | undefined) => graph.nodes.find((n) => n.id === id)?.name;

  if (!node) {
    return (
      <div className="flex flex-col gap-3 p-3.5">
        <div>
          <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>Steps in this flow</h3>
          <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>
            Click a card on the canvas or choose a step below to inspect its exact rules.
          </p>
        </div>
        <ol className="m-0 flex list-none flex-col gap-1.5 p-0" aria-label="Steps in this flow">
          {ordered.map((step) => {
            const Icon = ICONS[step.kind];
            const ran = trace ? trace.some((t) => t.nodeId === step.id) : undefined;
            return (
              <li key={step.id}>
                <button
                  tabIndex={0}
                  type="button"
                  onClick={() => onSelect(step.id)}
                  className={cn(
                    RADIUS_CTRL,
                    'flex w-full items-center gap-2 border border-edge bg-panel px-2.5 py-2 text-start transition-colors hover:bg-panel2/70',
                  )}
                >
                  <Icon className="size-3.5 shrink-0 text-ink3" aria-hidden="true" />
                  <span className="min-w-0 flex-1">
                    <span className={cn(chromeText.xs, 'block truncate font-medium text-ink')}>
                      {step.name}
                    </span>
                    <span className={cn(chromeText.xs, 'block text-ink3')}>
                      {KIND_LABEL[step.kind]}
                    </span>
                  </span>
                  {ran === true && (
                    <CheckCircle2Icon className="size-3.5 shrink-0 text-good" aria-label="Ran" />
                  )}
                  <ArrowRightIcon
                    className="size-3.5 shrink-0 text-ink3 rtl:rotate-180"
                    aria-hidden="true"
                  />
                </button>
              </li>
            );
          })}
        </ol>
      </div>
    );
  }

  const Icon = ICONS[node.kind];
  const matched = stepTrace && node.kind === 'table' ? new Set(stepTrace.matchedRules) : undefined;
  const nextId = node.kind === 'switch' ? undefined : linkFrom(graph, node.id)?.target;
  const nextNode = nextId ? graph.nodes.find((n) => n.id === nextId) : undefined;

  return (
    <div className="flex flex-col gap-3 p-3.5">
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <span
            aria-hidden="true"
            className={cn(
              RADIUS_CTRL,
              'grid size-8 shrink-0 place-items-center bg-panel2 text-ink2',
            )}
          >
            <Icon className="size-4" />
          </span>
          <div className="min-w-0">
            <h3 className={cn(chromeText.sm, 'm-0 truncate font-semibold text-ink')}>
              {node.name}
            </h3>
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{KIND_LABEL[node.kind]}</p>
          </div>
        </div>
        <Btn size="xs" variant="quiet" onClick={() => onSelect(null)}>
          All steps
        </Btn>
      </div>

      {stepTrace && <NodeTraceDetails stepTrace={stepTrace} node={node} words={words} />}
      {trace && !stepTrace && (
        <Chip tone="default" icon={null}>
          Not reached in this decision
        </Chip>
      )}

      {node.kind === 'request' && (
        <div className="space-y-1.5">
          <h4 className={cn(chromeText.xs, 'm-0 font-semibold text-ink2')}>Inputs received</h4>
          {startWords.readByPath.size === 0 ? (
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>No declared inputs.</p>
          ) : (
            <ul className="m-0 list-none space-y-1 p-0">
              {[...startWords.readByPath.keys()].slice(0, 24).map((path) => (
                <li
                  key={path}
                  className={cn(
                    RADIUS_CTRL,
                    chromeText.xs,
                    'border border-edge bg-panel px-2 py-1 text-ink',
                  )}
                >
                  {readLabel(startWords, path)}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      {node.kind === 'response' && (
        <div className="space-y-1.5">
          <h4 className={cn(chromeText.xs, 'm-0 font-semibold text-ink2')}>Outputs returned</h4>
          {words.answers.length === 0 ? (
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Whatever arrives at this step.</p>
          ) : (
            <ul className="m-0 list-none space-y-1 p-0">
              {words.answers.map((field) => (
                <li
                  key={field.path}
                  className={cn(
                    RADIUS_CTRL,
                    chromeText.xs,
                    'border border-edge bg-panel px-2 py-1 text-ink',
                  )}
                >
                  <span className="font-medium">{answerLabel(words, field.path)}</span>
                  {field.description && (
                    <span className="mt-0.5 block text-ink3">{field.description}</span>
                  )}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      {node.kind === 'switch' && (
        <div className="space-y-1.5">
          <h4 className={cn(chromeText.xs, 'm-0 font-semibold text-ink2')}>
            Branches ({node.hitPolicy === 'first' ? 'first match' : 'all matches'})
          </h4>
          <ol className="m-0 list-none space-y-1.5 p-0">
            {node.branches.map((branch) => {
              const targetId = linkFrom(graph, node.id, branch.id)?.target;
              const targetName = nameOf(targetId);
              const followed = stepTrace?.branches.includes(branch.id) === true;
              return (
                <li
                  key={branch.id}
                  className={cn(
                    RADIUS_CTRL,
                    'border px-2.5 py-2 text-xs',
                    followed ? 'border-good/50 bg-goodbg/40' : 'border-edge bg-panel',
                  )}
                >
                  <div className="flex flex-wrap items-center justify-between gap-1">
                    <span className="font-medium text-ink">
                      {isOtherwise(branch) ? '' : 'If '}
                      {branchLabel(node, branch, words)}
                    </span>
                    {followed && <Chip tone="good">Taken</Chip>}
                  </div>
                  {targetId && targetName && (
                    <button
                      tabIndex={0}
                      type="button"
                      onClick={() => onSelect(targetId)}
                      className="mt-1 inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
                    >
                      <ArrowRightIcon className="size-3 rtl:rotate-180" aria-hidden="true" />
                      {targetName}
                    </button>
                  )}
                </li>
              );
            })}
          </ol>
        </div>
      )}

      {node.kind === 'expression' && (
        <div className="space-y-1.5">
          <h4 className={cn(chromeText.xs, 'm-0 font-semibold text-ink2')}>Values set</h4>
          {node.rows.length === 0 ? (
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Sets nothing yet.</p>
          ) : (
            <ul className="m-0 list-none space-y-1 p-0">
              {node.rows.map((row) => (
                <li
                  key={row.id}
                  className={cn(RADIUS_CTRL, 'border border-edge bg-panel px-2.5 py-1.5 text-xs')}
                >
                  <span className="text-ink2">{answerLabel(words, row.key)}: </span>
                  <span className="font-medium text-ink">
                    {answerValueWords(row.value, words.answerByPath.get(row.key), words)}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      {node.kind === 'table' && (
        <div className="space-y-1.5">
          <h4 className={cn(chromeText.xs, 'm-0 font-semibold text-ink2')}>Decision rows</h4>
          {node.table ? (
            <RuleSentences
              doc={node.table}
              words={words}
              matched={matched}
              label={`${node.name} rows`}
            />
          ) : (
            <div className="space-y-2">
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                Stored table ({node.reason ?? 'computed cells'}).
              </p>
              <JsonBlock label={`${node.name} raw table`} value={node.raw} />
            </div>
          )}
        </div>
      )}

      {nextNode && (
        <div className="border-t border-edge pt-2.5">
          <button
            tabIndex={0}
            type="button"
            onClick={() => onSelect(nextNode.id)}
            className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
          >
            <span>Next: {nextNode.name}</span>
            <ArrowRightIcon className="size-3 rtl:rotate-180" aria-hidden="true" />
          </button>
        </div>
      )}

      {stepTrace && node.kind === 'table' && stepTrace.matchedRules.length === 0 && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          No row matched — check fallback output ({valueWords(stepTrace.output)}).
        </p>
      )}
    </div>
  );
}
