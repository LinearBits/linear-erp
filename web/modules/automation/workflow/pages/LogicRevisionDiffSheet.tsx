import { useMemo } from 'react';
import { Accordion, AccordionItem, AuditDiffViewer, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { RuleChangeList } from '../decision-table/RuleChangeList';
import { revisionTables } from '../lib/ruleBundle';
import type { RuleVocabulary } from '../lib/ruleFields';
import type { WorkflowRevision } from '../lib/workflowApi';

const NO_CONTENT = {};

/** What a version of a rule changed against the one before it, in words and as it is stored. */
export function LogicRevisionDiffSheet({
  revision,
  earlier,
  words,
  onClose,
}: {
  /** Null keeps the sheet closed. */
  readonly revision: WorkflowRevision | null;
  /** The version before it; absent for the first. */
  readonly earlier: WorkflowRevision | undefined;
  readonly words: RuleVocabulary;
  readonly onClose: () => void;
}) {
  const before = useMemo(() => revisionTables(earlier?.content), [earlier]);
  const after = useMemo(() => revisionTables(revision?.content), [revision]);
  const name = `Version ${revision?.version ?? ''}`;
  const earlierName = earlier ? `Version ${earlier.version}` : 'Nothing';
  return (
    <Sheet
      open={revision !== null}
      onClose={onClose}
      title={`What version ${revision?.version ?? ''} changed`}
      subtitle={
        earlier
          ? `Against version ${earlier.version}, the one before it`
          : 'It is the first version'
      }
    >
      {revision && (
        <ErpStack>
          {revision.summary && (
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>“{revision.summary}”</p>
          )}
          <RuleChangeList
            before={before}
            after={after}
            words={words}
            same="It says the same as the version before it."
          />
          <Accordion>
            <AccordionItem title="For developers: as it is stored">
              <AuditDiffViewer
                title={`${name} against ${earlier ? `version ${earlier.version}` : 'nothing'}`}
                original={JSON.stringify(earlier?.content ?? NO_CONTENT, null, 2)}
                modified={JSON.stringify(revision.content ?? NO_CONTENT, null, 2)}
                beforeLabel={earlierName}
                afterLabel={name}
              />
            </AccordionItem>
          </Accordion>
        </ErpStack>
      )}
    </Sheet>
  );
}
