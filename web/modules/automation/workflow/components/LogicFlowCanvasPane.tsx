import { useMemo, useState } from 'react';
import { ArrowRightIcon, CheckCircle2Icon, CircleSlashIcon, Table2Icon } from 'lucide-react';
import { Chip, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { Segments } from '@erp/components/Segments';
import { countOf } from '@erp/kit/format';
import { needsAutoLayout, quickFlowPositions } from '../decision-graph/flowLayout';
import { jdmToGraph, type DecisionGraph } from '../decision-graph/graph';
import { tableAsGraph } from '../decision-graph/graphEdit';
import { EMPTY_PATH, tracePath, type TraceStep } from '../decision-graph/trace';
import { TreeCanvas } from '../decision-graph/TreeCanvas';
import { treeWords } from '../decision-graph/treeWords';
import { openDocument } from '../decision-table/useTableDraft';
import type { RuleVocabulary } from '../lib/ruleFields';
import { TABLE_STEP, type RuleStep } from '../lib/ruleSteps';
import type { StepRun } from '../lib/ruleTrials';
import { LogicFlowNodePanel } from './LogicFlowNodePanel';

/** Converts any stored JDM content (single table or full tree) into a `DecisionGraph`, preserving real engine node IDs for trace highlighting. */
export function documentToFlowGraph(
  content: unknown,
  title: string,
): {
  readonly graph: DecisionGraph | null;
  readonly lockedReason?: string | undefined;
} {
  if (content === undefined || content === null) return { graph: null };
  const parsed = jdmToGraph(content);
  if (parsed.graph && parsed.graph.nodes.length > 0) {
    return {
      graph: {
        ...parsed.graph,
        nodes: parsed.graph.nodes.map((node) =>
          node.kind === 'table' && !node.name.trim() ? { ...node, name: title } : node,
        ),
      },
    };
  }
  const opened = openDocument(content);
  if (opened.locked) return { graph: null, lockedReason: opened.locked.reason };
  const rawGraph = opened.graph ?? tableAsGraph(opened.doc, title);
  return { graph: rawGraph };
}

function PipelineStrip({
  steps,
  stepRuns,
  onFocusTable,
}: {
  readonly steps: readonly RuleStep[];
  readonly stepRuns?: readonly StepRun[] | undefined;
  readonly onFocusTable: () => void;
}) {
  if (steps.length === 0) return null;
  return (
    <div className="border-b border-edge bg-panel px-3 py-2">
      <p className={cn(chromeText.xs, 'm-0 mb-1.5 font-medium text-ink3')}>
        Full rule pipeline (in execution order)
      </p>
      <ol
        aria-label="Rule pipeline steps"
        className="m-0 flex list-none flex-wrap items-center gap-1.5 p-0"
      >
        {steps.map((step, index) => {
          const isTable = step.type === TABLE_STEP;
          const run = stepRuns?.find((r) => r.id === step.id || r.type === step.type);
          const skipped = run?.ended === 'not-reached';
          const ran = run && !skipped;
          const body = (
            <span
              className={cn(
                RADIUS_CTRL,
                chromeText.xs,
                'inline-flex items-center gap-1.5 border px-2 py-1',
                isTable
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] font-semibold text-[var(--eh-ink)]'
                  : skipped
                    ? 'border-edge bg-panel2/50 text-ink3 line-through'
                    : ran
                      ? 'border-good/40 bg-goodbg/40 text-ink'
                      : 'border-edge bg-panel2 text-ink2',
              )}
              title={step.what}
            >
              {isTable && <Table2Icon className="size-3 shrink-0" aria-hidden="true" />}
              {ran && <CheckCircle2Icon className="size-3 shrink-0 text-good" aria-hidden="true" />}
              {skipped && (
                <CircleSlashIcon className="size-3 shrink-0 text-ink3" aria-hidden="true" />
              )}
              <span>{step.title}</span>
              {step.optional && !skipped && <span className="text-ink3">(opt)</span>}
            </span>
          );
          return (
            <li key={step.id} className="inline-flex items-center gap-1.5">
              {isTable ? (
                <button
                  tabIndex={0}
                  type="button"
                  onClick={onFocusTable}
                  className="cursor-pointer"
                >
                  {body}
                </button>
              ) : (
                body
              )}
              {index < steps.length - 1 && (
                <ArrowRightIcon
                  className="size-3 shrink-0 text-ink3 rtl:rotate-180"
                  aria-hidden="true"
                />
              )}
            </li>
          );
        })}
      </ol>
    </div>
  );
}

/**
 * Responsive 2-pane interactive logic flow viewer: pipeline strip (for the 6
 * multi-step rules), full React Flow `TreeCanvas`, optional Before/After toggle
 * when comparing versions, and clickable step/row/trace inspector.
 */
export function LogicFlowCanvasPane({
  title,
  content,
  compareContent,
  compareLabel = 'Current',
  contentLabel = 'Proposed',
  words,
  pipelineSteps = [],
  stepRuns,
  trace = null,
  duration,
}: {
  readonly title: string;
  readonly content: unknown;
  readonly compareContent?: unknown;
  readonly compareLabel?: string | undefined;
  readonly contentLabel?: string | undefined;
  readonly words: RuleVocabulary;
  readonly pipelineSteps?: readonly RuleStep[] | undefined;
  readonly stepRuns?: readonly StepRun[] | undefined;
  readonly trace?: readonly TraceStep[] | null | undefined;
  readonly duration?: string | undefined;
}) {
  const hasCompare = compareContent !== undefined;
  const [side, setSide] = useState<'primary' | 'compare'>('primary');
  const shownContent = hasCompare && side === 'compare' ? compareContent : content;
  const shownTrace = side === 'primary' ? trace : null;

  const parsed = useMemo(() => documentToFlowGraph(shownContent, title), [shownContent, title]);
  const [manualLayout, setManualLayout] = useState<{
    readonly source: DecisionGraph | null;
    readonly graph: DecisionGraph;
  } | null>(null);
  const [fitTick, setFitTick] = useState(0);
  const [selection, setSelection] = useState<{
    readonly source: unknown;
    readonly id: string | null;
  } | null>(null);

  const autoGraph = useMemo(() => {
    if (!parsed.graph) return null;
    return needsAutoLayout(parsed.graph) ? quickFlowPositions(parsed.graph) : parsed.graph;
  }, [parsed.graph]);

  const activeGraph =
    manualLayout && manualLayout.source === parsed.graph ? manualLayout.graph : autoGraph;
  const known = useMemo(
    () => (activeGraph ? treeWords(activeGraph, words) : words),
    [activeGraph, words],
  );
  const path = useMemo(
    () =>
      activeGraph && shownTrace && shownTrace.length > 0
        ? tracePath(activeGraph, shownTrace)
        : EMPTY_PATH,
    [activeGraph, shownTrace],
  );

  // Auto-select the deciding table or first decision node once per document view,
  // while letting "All steps" or clicking empty canvas stay deselected.
  const defaultNodeId = useMemo(() => {
    if (!activeGraph) return null;
    const matchedTable =
      shownTrace &&
      activeGraph.nodes.find((n) => {
        if (n.kind !== 'table') return false;
        const t = shownTrace.find((s) => s.nodeId === n.id);
        return t && t.matchedRules.length > 0;
      });
    return (
      (
        matchedTable ??
        activeGraph.nodes.find((n) => n.kind === 'switch' || n.kind === 'table') ??
        activeGraph.nodes[0] ??
        null
      )?.id ?? null
    );
  }, [activeGraph, shownTrace]);

  const selectedId = selection && selection.source === shownContent ? selection.id : defaultNodeId;
  const setSelectedId = (id: string | null) => setSelection({ source: shownContent, id });

  if (!activeGraph) {
    return (
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
        <PipelineStrip steps={pipelineSteps} stepRuns={stepRuns} onFocusTable={() => undefined} />
        <div className="p-6 text-sm text-ink2">
          {parsed.lockedReason
            ? `This decision table cannot be drawn as a flow yet: ${parsed.lockedReason}.`
            : 'No decision logic is stored for this rule yet.'}
        </div>
      </div>
    );
  }

  const focusTable = () => {
    const table = activeGraph.nodes.find((n) => n.kind === 'table');
    if (table) setSelectedId(table.id);
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      {(hasCompare || (shownTrace && shownTrace.length > 0)) && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-edge bg-panel px-3 py-2">
          {hasCompare ? (
            <Segments<'compare' | 'primary'>
              label="Version to view"
              value={side}
              onChange={(next) => {
                setSide(next);
                setSelection(null);
                setFitTick((t) => t + 1);
              }}
              options={[
                { value: 'compare', label: compareLabel },
                { value: 'primary', label: contentLabel },
              ]}
            />
          ) : (
            <span />
          )}
          {shownTrace && shownTrace.length > 0 && (
            <Chip tone="good" icon={<CheckCircle2Icon className="size-3" aria-hidden="true" />}>
              {`Path taken · ${countOf(shownTrace.length, 'step')}${duration ? ` · ${duration}` : ''}`}
            </Chip>
          )}
        </div>
      )}
      <PipelineStrip steps={pipelineSteps} stepRuns={stepRuns} onFocusTable={focusTable} />
      <div className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-edge lg:grid-cols-[minmax(0,1fr)_22rem] lg:divide-x lg:divide-y-0">
        <div className="relative flex min-h-[20rem] min-w-0 flex-1 flex-col p-2.5 lg:min-h-0">
          <TreeCanvas
            graph={activeGraph}
            words={known}
            trace={shownTrace && shownTrace.length > 0 ? shownTrace : null}
            path={path}
            selectedId={selectedId}
            onSelect={setSelectedId}
            onAutoLayout={(next) => {
              setManualLayout({ source: parsed.graph, graph: next });
              setFitTick((t) => t + 1);
            }}
            fitKey={fitTick}
            className="h-full min-h-[19rem] flex-1"
          />
        </div>
        <aside aria-label="Selected step logic" className="min-h-0 overflow-y-auto bg-panel/60">
          <LogicFlowNodePanel
            graph={activeGraph}
            selectedId={selectedId}
            words={known}
            inputWords={words}
            trace={shownTrace && shownTrace.length > 0 ? shownTrace : null}
            onSelect={setSelectedId}
          />
        </aside>
      </div>
    </div>
  );
}
