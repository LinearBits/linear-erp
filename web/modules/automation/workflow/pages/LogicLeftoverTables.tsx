import { useState, type Ref } from 'react';
import { Trash2Icon } from 'lucide-react';
import { Accordion, AccordionItem, Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ConfirmDialog } from '@erp/components/Sheet';
import { ErpSection } from '@erp/components/PageKit';
import { RuleInWords } from '../decision-table/RuleInWords';
import type { DecisionTableRow } from '../lib/logicStudio';
import type { RuleVocabulary } from '../lib/ruleFields';

/** Tables the company stored that no step of the rule reads: they say nothing, and stop it from being published. */
export function LogicLeftoverTables({
  tables,
  words,
  busy,
  sectionRef,
  onDelete,
}: {
  readonly tables: readonly DecisionTableRow[];
  readonly words: RuleVocabulary;
  readonly busy: boolean;
  /** Where a problem about these tables leads. */
  readonly sectionRef?: Ref<HTMLDivElement> | undefined;
  /** Absent for whoever may only look. */
  readonly onDelete?: ((table: DecisionTableRow) => Promise<boolean>) | undefined;
}) {
  const [deleting, setDeleting] = useState<DecisionTableRow | null>(null);
  if (tables.length === 0) return null;
  return (
    <div ref={sectionRef} tabIndex={-1} className="outline-none">
      <ErpSection
        id="rule-leftovers"
        title="Not used by the rule"
        count={tables.length}
        description="The rule does not read these tables, so what they say never counts. Delete them before you publish; copy the rows you still want into the rule first."
        collapsible={false}
        landmark
        padded
      >
        <ul className="m-0 grid list-none gap-2 p-0" aria-label="Tables not used">
          {tables.map((table) => {
            const name = table.name || 'Table without a name';
            return (
              <li key={table.id} data-row-key={table.id} className="space-y-1">
                <div className="flex items-center justify-between gap-2">
                  <span className={cn(chromeText.sm, 'min-w-0 font-medium wrap-anywhere text-ink')}>
                    {name}
                  </span>
                  {onDelete && (
                    <Btn
                      size="xs"
                      variant="ghost"
                      disabled={busy}
                      aria-label={`Delete ${name}`}
                      icon={<Trash2Icon aria-hidden="true" className="size-3" />}
                      onClick={() => setDeleting(table)}
                    >
                      Delete
                    </Btn>
                  )}
                </div>
                <Accordion>
                  <AccordionItem title="Read it in words">
                    <RuleInWords content={table.content} words={words} label={`${name} in words`} />
                  </AccordionItem>
                </Accordion>
              </li>
            );
          })}
        </ul>
      </ErpSection>
      <ConfirmDialog
        open={deleting !== null}
        title={`Delete ${deleting?.name || 'this table'}?`}
        body="Its rows are gone for good. The rule does not read them, so nothing decides differently."
        confirmLabel="Delete the table"
        busyLabel="Deleting…"
        busy={busy}
        onConfirm={() =>
          deleting && void onDelete?.(deleting).then((done) => done && setDeleting(null))
        }
        onClose={() => setDeleting(null)}
      />
    </div>
  );
}
