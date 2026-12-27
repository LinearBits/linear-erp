import { useEffect, useRef, type ReactNode } from 'react';
import { PencilIcon } from 'lucide-react';
import { Accordion, AccordionItem, Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { ReadGate } from '../components/ReadGate';
import type { TraceStep } from '../decision-graph/trace';
import { goToSpokenRow } from '../decision-table/decidingRows';
import { RuleInWords } from '../decision-table/RuleInWords';
import type { RuleProblem } from '../decision-table/ruleProblems';
import type { RuleVocabulary } from '../lib/ruleFields';
import type { RunningRule } from './useLogicStudioReads';

/** Where the rule that is read out stands on the page. */
export const RULE_RUNNING = 'rule-running';
export const RULE_DRAFT = 'rule-draft';

/** What a rule that is read out shows of its last try, and the row the page is sent to. */
interface Shown {
  readonly trace?: readonly TraceStep[] | undefined;
  readonly goTo: RuleProblem | null;
  readonly onArrived: () => void;
}

function Reachable({ goTo, onArrived, children }: Shown & { readonly children: ReactNode }) {
  const root = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!goTo || !root.current) return;
    goToSpokenRow(root.current, goTo);
    onArrived();
  }, [goTo, onArrived]);
  return (
    <div ref={root} tabIndex={-1} className="outline-none">
      {children}
    </div>
  );
}

/** What the tables are: they decide, would decide if the rule was asked, or only show how one is written. */
function headingOf({ example }: RunningRule, asked: boolean | undefined): string {
  if (example) return 'An example to start from';
  return asked === false ? 'This is what would run' : 'This is what runs now';
}

/** What decides today, in words: the only thing on the page until somebody changes it. */
function RunningTables({
  running,
  words,
  heading,
  trace,
}: {
  readonly running: RunningRule;
  readonly words: RuleVocabulary;
  readonly heading: string;
  readonly trace?: readonly TraceStep[] | undefined;
}) {
  const tables = running.version?.tables;
  return (
    <ReadGate
      read={running.read}
      ready={tables !== undefined}
      what={running.example ? 'the example' : 'the version that runs now'}
    >
      <ErpStack tight>
        {running.from === 'standard' && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            {running.example
              ? 'This is the example that comes with the ERP. It decides nothing. If your workspace set a version for all its companies, that one decides.'
              : 'This is the version that comes with the ERP. If your workspace set one for all its companies, that one runs instead.'}
          </p>
        )}
        {tables?.length === 0 ? (
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            {running.from === 'nothing'
              ? 'Nothing yet. The rule decides once it is published.'
              : 'It is not among the versions this page can show.'}
          </p>
        ) : (
          tables?.map((table) => (
            <RuleInWords
              key={table.id}
              content={table.content}
              words={words}
              label={heading}
              trace={trace}
            />
          ))
        )}
      </ErpStack>
    </ReadGate>
  );
}

/** What runs now, folded away under the version that is being changed. */
export function RunningNow({
  running,
  words,
  asked,
}: {
  readonly running: RunningRule;
  readonly words: RuleVocabulary;
  /** False when the company switched the rule off. */
  readonly asked?: boolean | undefined;
}) {
  const heading = headingOf(running, asked);
  return (
    <Accordion>
      <AccordionItem title={heading}>
        <RunningTables running={running} words={words} heading={heading} />
      </AccordionItem>
    </Accordion>
  );
}

/** What runs now, with the way to change it. */
export function LogicRunningRule({
  running,
  words,
  asked,
  note,
  onChange,
  trace,
  goTo,
  onArrived,
}: Shown & {
  readonly running: RunningRule;
  readonly words: RuleVocabulary;
  /** False when the company switched the rule off. */
  readonly asked?: boolean | undefined;
  /** What changing it means, for whoever may. */
  readonly note?: string | undefined;
  /** Starts a copy to change; absent for whoever may only look. */
  readonly onChange?: ((name: string, content: unknown) => void) | undefined;
}) {
  const table = running.version?.tables[0];
  const heading = headingOf(running, asked);
  return (
    <ErpSection
      id="rule-running"
      domId={RULE_RUNNING}
      title={heading}
      description={note}
      collapsible={false}
      landmark
      padded
      actions={
        onChange &&
        table && (
          <Btn
            variant="primary"
            icon={<PencilIcon aria-hidden="true" className="size-3.5" />}
            onClick={() => onChange(table.name, table.content)}
          >
            Change it
          </Btn>
        )
      }
    >
      <Reachable goTo={goTo} onArrived={onArrived}>
        <RunningTables running={running} words={words} heading={heading} trace={trace} />
      </Reachable>
    </ErpSection>
  );
}

/** What the company wrote and has not published, for whoever may only look. */
export function LogicStoredDraft({
  content,
  words,
  trace,
  goTo,
  onArrived,
}: Shown & { readonly content: unknown; readonly words: RuleVocabulary }) {
  return (
    <ErpSection
      id="rule-draft"
      domId={RULE_DRAFT}
      title="A draft that decides nothing yet"
      collapsible={false}
      landmark
      padded
    >
      <Reachable goTo={goTo} onArrived={onArrived}>
        <RuleInWords content={content} words={words} label="The draft in words" trace={trace} />
      </Reachable>
    </ErpSection>
  );
}
