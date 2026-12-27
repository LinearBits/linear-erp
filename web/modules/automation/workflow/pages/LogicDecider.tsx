import { ArrowDownIcon, GitForkIcon, PencilIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { stepsInOrder } from '../decision-graph/graphEdit';
import type { DecidingRow } from '../decision-table/decidingRows';
import type { OpenedDocument } from '../decision-table/useTableDraft';
import { isAsked, isOnlyExample, ruleRuns, type RuleStanding } from '../lib/ruleStanding';
import { LastTry, Say } from './HowItWorksParts';

/** Whose the table or tree of a rule is. */
export interface Whose {
  readonly standing: RuleStanding;
  /** The company wrote it, rather than going by a version it was given. */
  readonly mine: boolean;
  /** Some of it does not decide yet. */
  readonly unpublished: boolean;
}

/** How the picture leads to the table: `change` opens it to be edited, `go` finds it open. */
export type WayToTable = 'change' | 'go' | 'see';

export const nounOf = ({ graph }: Pick<OpenedDocument, 'graph'>): 'table' | 'tree' =>
  graph ? 'tree' : 'table';

function sizeOf({ doc, graph, locked }: OpenedDocument): string {
  if (locked) return 'a table that can only be read as it is stored';
  if (!graph) return `a table with ${countOf(doc.rules.length, 'row')}`;
  const steps = stepsInOrder(graph).filter(
    (node) => node.kind !== 'request' && node.kind !== 'response',
  );
  return `a tree with ${countOf(steps.length, 'step')}`;
}

/** Whose table decides, what it is, and what it takes for it to count. */
function whoseWords(rule: OpenedDocument, { standing, mine, unpublished }: Whose): string {
  const size = sizeOf(rule);
  const says = (whose: string) =>
    isAsked(standing)
      ? `${whose} decides: ${size}.`
      : `${whose}: ${size}. The ERP does not ask it now.`;
  if (mine) {
    if (!unpublished) return says('Your version');
    return ruleRuns(standing) === 'own'
      ? `Your version, with changes that are not published: ${size}. Until you publish them, the version before goes on deciding.`
      : `Your draft: ${size}. It decides nothing until you publish it.`;
  }
  if (isOnlyExample(standing)) {
    return `The standard version is only an example: ${size}. Only a version of your own decides, once you publish it.`;
  }
  return standing.source === 'tenant'
    ? says('The version your workspace set for all its companies')
    : says('The standard version');
}

function readingWords({ doc, graph, locked }: OpenedDocument, inStep: boolean): string {
  if (locked) return '';
  if (graph) return 'It goes from step to step, and takes the way that fits.';
  if (doc.hitPolicy !== 'first') return 'Every row that fits adds its answer.';
  return inStep ? '' : 'It is read from the top, and the first row that fits decides.';
}

/** The table or tree that decides: whose it is, how it is read, the way to it, and the rows of the last try. */
export function LogicDecider({
  rule,
  standing,
  mine,
  unpublished,
  inStep,
  rows,
  way,
  onShow,
  onBranch,
  onShowRow,
}: Whose & {
  /** Null while nobody has written the rule. */
  readonly rule: OpenedDocument | null;
  /** It is told below its own step, which says how a table is read. */
  readonly inStep: boolean;
  /** The rows that decided in the last try; null when there was none, or it was about another version. */
  readonly rows: readonly DecidingRow[] | null;
  readonly way: WayToTable;
  readonly onShow: () => void;
  /** Turns the table into a tree; absent when it is one, or the person may not. */
  readonly onBranch?: (() => void) | undefined;
  readonly onShowRow: (row: DecidingRow) => void;
}) {
  if (!rule) return <Say>Nobody has written this rule yet, so nothing decides.</Say>;
  const noun = nounOf(rule);
  const Icon = way === 'change' ? PencilIcon : ArrowDownIcon;
  return (
    <div className="flex flex-col items-start gap-2 text-sm text-ink2">
      <Say>
        {[whoseWords(rule, { standing, mine, unpublished }), readingWords(rule, inStep)]
          .filter(Boolean)
          .join(' ')}
      </Say>
      <Btn
        // Another button once the editor is open, so that focus moves on to the editor.
        key={way}
        size="xs"
        icon={<Icon aria-hidden="true" className="size-3" />}
        onClick={onShow}
      >
        {way === 'change'
          ? `Change the ${noun}`
          : way === 'go'
            ? `Go to the ${noun}`
            : `See the ${noun}`}
      </Btn>
      {onBranch && (
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className={cn(chromeText.xs, 'text-ink3')}>
            Does it have to go different ways? The table can become a tree, where each way has rows
            of its own.
          </span>
          <Btn
            size="xs"
            variant="ghost"
            icon={<GitForkIcon aria-hidden="true" className="size-3" />}
            onClick={onBranch}
          >
            Make it a tree
          </Btn>
        </div>
      )}
      {rows && (
        <LastTry>
          {rows.length === 0 ? (
            <Say>No row fitted.</Say>
          ) : (
            <div className="flex flex-wrap gap-1.5">
              {rows.map((row) => (
                <Btn
                  key={`${row.nodeId ?? ''}:${row.row}`}
                  size="xs"
                  variant="ghost"
                  onClick={() => onShowRow(row)}
                >
                  {row.name} decided
                </Btn>
              ))}
            </div>
          )}
        </LastTry>
      )}
    </div>
  );
}
