import { PencilIcon } from 'lucide-react';
import { Accordion, AccordionItem, Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { ReadGate } from '../components/ReadGate';
import { RuleInWords } from '../decision-table/RuleInWords';
import type { RuleVocabulary } from '../lib/ruleFields';
import type { RunningRule } from './useLogicStudioReads';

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
}: {
  readonly running: RunningRule;
  readonly words: RuleVocabulary;
  readonly heading: string;
}) {
  return (
    <ReadGate
      read={running.read}
      ready={running.tables !== undefined}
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
        {running.tables?.length === 0 ? (
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            {running.from === 'nothing'
              ? 'Nothing yet. The rule decides once it is published.'
              : 'It is not among the versions this page can show.'}
          </p>
        ) : (
          running.tables?.map((table) => (
            <RuleInWords key={table.id} content={table.content} words={words} label={heading} />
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
}: {
  readonly running: RunningRule;
  readonly words: RuleVocabulary;
  /** False when the company switched the rule off. */
  readonly asked?: boolean | undefined;
  /** What changing it means, for whoever may. */
  readonly note?: string | undefined;
  /** Starts a copy to change; absent for whoever may only look. */
  readonly onChange?: ((name: string, content: unknown) => void) | undefined;
}) {
  const table = running.tables?.[0];
  const heading = headingOf(running, asked);
  return (
    <ErpSection
      id="rule-running"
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
      <RunningTables running={running} words={words} heading={heading} />
    </ErpSection>
  );
}
