import { useMemo } from 'react';
import { PlusIcon } from 'lucide-react';
import { Accordion, AccordionItem } from '@linearbits/sdk/ui';
import { entityNoun } from '@erp/kit/entity';
import type { AutomationAccess } from '@erp/components/automationAccess';
import {
  APPROVED_RECORDS,
  newApprovalChainPath,
  newWorkflowPath,
} from '@erp/components/automationIndex';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ApprovalChainRow } from '@erp/components/EntityAutomationsApprovals';
import {
  AutomationList,
  AutomationNote,
  AutomationSection,
} from '@erp/components/EntityAutomationsParts';
import { RuleRow } from '@erp/components/EntityAutomationsRules';
import { dependenciesKey, fetchDependencies } from '@erp/hooks/automationSync';
import { pluralNoun } from '@erp/kit/actionRules';
import { useErpResource } from '@erp-platform/api/useErpResource';
import type { ConnectedRecord, Happening } from '../lib/connections';
import type { WorkflowRow } from '../lib/workflowList';
import { ActingWorkflow, HappeningItem } from './ConnectedHappenings';

const isBusy = ({ rules, workflows }: Happening) => rules.length + workflows.length > 0;

const LIST =
  'm-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel p-0';

/** The workflows with a step that reads or changes records of a type, besides those listed for it already. */
function useOtherWorkflows(record: ConnectedRecord, all: readonly WorkflowRow[], read: boolean) {
  const used = useErpResource(
    read && record.type ? dependenciesKey('entity', record.type) : null,
    (signal) => fetchDependencies('entity', record.type, signal),
  );
  const others = useMemo(() => {
    const listed = new Set(
      [record, ...record.moments].flatMap(({ workflows }) => workflows.map(({ id }) => id)),
    );
    const byId = new Map(all.map((workflow) => [workflow.id, workflow]));
    return (used.data?.workflows ?? []).flatMap(({ workflowId }) => {
      const workflow = listed.has(workflowId) ? undefined : byId.get(workflowId);
      return workflow ? [workflow] : [];
    });
  }, [all, record, used.data]);
  return { others, error: used.data ? null : used.error, retry: used.reload };
}

/** What every record on the page is shown with. */
export interface ConnectionsView {
  readonly access: AutomationAccess;
  /** Every workflow of the company. */
  readonly workflows: readonly WorkflowRow[];
  /** Every part was read, so what is not listed is not there. */
  readonly complete: boolean;
}

/** Everything that acts on one kind of record, by when it acts. */
export function ConnectedRecordDetails({
  record,
  view: { access, workflows, complete },
}: {
  readonly record: ConnectedRecord;
  readonly view: ConnectionsView;
}) {
  const mayAdd = access.editRules || access.createWorkflows;
  const moments = mayAdd ? record.moments : record.moments.filter(isBusy);
  const placed = record.actions.filter(isBusy);
  const free = access.editRules ? record.actions.filter((action) => !isBusy(action)) : [];
  const chained = access.chains && Object.hasOwn(APPROVED_RECORDS, record.type);
  const { others, error, retry } = useOtherWorkflows(record, workflows, access.workflows);
  const records = record.type ? pluralNoun(entityNoun(record.type)) : 'the app';
  const choosesMoment = record.kept || record.moments.every(({ startsOn }) => startsOn === '');
  const nothing =
    record.moments.length + record.actions.length > 0
      ? `Nothing happens by itself to ${records} yet.`
      : `The app writes ${records} itself, so no rule of your own can stand before them.`;
  const item = (happening: Happening) => (
    <HappeningItem
      key={happening.id}
      happening={happening}
      recordType={record.type}
      access={access}
    />
  );
  return (
    <div className="flex flex-col gap-4">
      {moments.length + placed.length > 0 ? (
        <ul aria-label={`When something happens to ${records}`} className={LIST}>
          {moments.map(item)}
          {placed.map(item)}
        </ul>
      ) : (
        free.length === 0 && complete && <AutomationNote>{nothing}</AutomationNote>
      )}
      {access.createWorkflows && record.type && choosesMoment && (
        <div>
          <ButtonLink
            size="xs"
            to={newWorkflowPath(record.type)}
            icon={<PlusIcon className="size-3" aria-hidden="true" />}
          >
            Add a workflow
          </ButtonLink>
        </div>
      )}
      {free.length > 0 && (
        <Accordion>
          <AccordionItem title="Before an action" meta={free.length}>
            <ul aria-label={`Actions on ${records} a rule can stand before`} className={LIST}>
              {free.map(item)}
            </ul>
          </AccordionItem>
        </Accordion>
      )}
      {record.rules.length > 0 && (
        <AutomationSection title="Rules the app asks" count={record.rules.length}>
          <AutomationList label={`Rules the app asks about ${records}`}>
            {record.rules.map((rule) => (
              <RuleRow key={rule.key} rule={rule} />
            ))}
          </AutomationList>
        </AutomationSection>
      )}
      {chained && (
        <AutomationSection
          title="Approval chains"
          count={complete ? record.chains.length : undefined}
          action={
            access.createChains && (
              <ButtonLink
                size="xs"
                to={newApprovalChainPath()}
                icon={<PlusIcon className="size-3" aria-hidden="true" />}
              >
                Add an approval chain
              </ButtonLink>
            )
          }
        >
          {record.chains.length > 0 ? (
            <AutomationList label={`Approval chains for ${records}`}>
              {record.chains.map((chain) => (
                <ApprovalChainRow key={chain.id} chain={chain} named />
              ))}
            </AutomationList>
          ) : (
            complete && (
              <AutomationNote>
                {`No chain covers ${records}. The built-in rule “`}
                <LogicFlowInlineLink
                  target={{
                    kind: 'rule',
                    id: 'approval.route',
                    title: 'Approval routing',
                  }}
                >
                  Approval routing
                </LogicFlowInlineLink>
                {`” says who approves one.`}
              </AutomationNote>
            )
          )}
        </AutomationSection>
      )}
      {record.workflows.length > 0 && (
        <AutomationSection title="Started another way" count={record.workflows.length}>
          <ul
            aria-label={`Workflows about ${records} that start another way`}
            className="m-0 flex list-none flex-col gap-1 p-0"
          >
            {record.workflows.map((workflow) => (
              <ActingWorkflow key={workflow.id} workflow={workflow} note={workflow.starts} />
            ))}
          </ul>
        </AutomationSection>
      )}
      {others.length > 0 && (
        <AutomationSection title="Also used by" count={others.length}>
          <ul
            aria-label={`Other workflows that read or change ${records}`}
            className="m-0 flex list-none flex-col gap-1 p-0"
          >
            {others.map((workflow) => (
              <ActingWorkflow key={workflow.id} workflow={workflow} note={workflow.starts} />
            ))}
          </ul>
        </AutomationSection>
      )}
      {error && (
        <LoadFailed
          quiet
          what={`the other workflows that read or change ${records}`}
          error={error}
          onRetry={retry}
        />
      )}
    </div>
  );
}
