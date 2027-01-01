import { useMemo } from 'react';
import { Accordion, AccordionItem, AuditDiffViewer, chromeText, cn } from '@linearbits/sdk/ui';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { RuleChangeList } from '../decision-table/RuleChangeList';
import { revisionVersion } from '../lib/ruleBundle';
import type { RuleVocabulary } from '../lib/ruleFields';
import type { RuleStep } from '../lib/ruleSteps';
import type { WorkflowRevision } from '../lib/workflowApi';

const NO_CONTENT = {};

/** What a version of a rule changed against the one before it, in words and as it is stored. */
export function LogicRevisionDiffSheet({
  ruleKey,
  revision,
  earlier,
  words,
  steps,
  onClose,
}: {
  readonly ruleKey?: string | undefined;
  /** Null keeps the sheet closed. */
  readonly revision: WorkflowRevision | null;
  /** The version before it; absent for the first. */
  readonly earlier: WorkflowRevision | undefined;
  readonly words: RuleVocabulary;
  /** What the steps around the table do, for a rule that has them. */
  readonly steps: readonly RuleStep[];
  readonly onClose: () => void;
}) {
  const after = useMemo(() => revisionVersion(revision?.content), [revision]);
  // The first version has nothing before it, so its steps are not told as new.
  const before = useMemo(
    () => (earlier ? revisionVersion(earlier.content) : { tables: [], nodes: after.nodes }),
    [earlier, after],
  );
  const name = `Version ${revision?.version ?? ''}`;
  const earlierName = earlier ? `Version ${earlier.version}` : 'Nothing';
  const afterDoc = after.tables[0]?.content;
  const beforeDoc = earlier ? before.tables[0]?.content : undefined;
  return (
    <Sheet
      open={revision !== null}
      size="lg"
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
          {ruleKey && afterDoc !== undefined && (
            <div>
              <LogicFlowButton
                target={{
                  kind: 'rule',
                  id: ruleKey,
                  content: afterDoc,
                  contentLabel: name,
                  compareContent: beforeDoc,
                  compareLabel: earlierName,
                }}
              >
                {beforeDoc !== undefined ? 'Compare on canvas' : 'View on canvas'}
              </LogicFlowButton>
            </div>
          )}
          <RuleChangeList
            before={before}
            after={after}
            words={words}
            steps={steps}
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
