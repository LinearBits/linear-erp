import { RefreshCwIcon, SparklesIcon, WorkflowIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { RECORD_AUTOMATION_KEY } from '@erp/hooks/automationSync';
import { pluralNoun } from '@erp/kit/actionRules';
import { humanize } from '@erp/kit/entity';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useAutomationAccess } from './automationAccess';
import { recordNoun } from './automationWords';
import { ButtonLink } from './ButtonLink';
import { AutomationNote } from './EntityAutomationsParts';
import { ApprovalsSection } from './EntityAutomationsApprovals';
import { DecisionsSection, RunsSection } from './EntityAutomationsHistory';
import { RulesSection } from './EntityAutomationsRules';
import { WorkflowsSection } from './EntityAutomationsWorkflows';
import { Sheet } from './Sheet';

export interface AutomationsTarget {
  readonly entity: string;
  readonly recordId?: string | undefined;
  readonly recordLabel?: string | undefined;
  /** The open record, when it was read whole: what it stores about rules is not read again. */
  readonly record?: object | null | undefined;
}

/**
 * What acts on the records of a type: the rules at each moment of their life,
 * the workflows they start and who approves them, each on or off. For one
 * record also what rules decided about it and which workflows ran.
 */
export function EntityAutomationsSheet({
  open,
  entity,
  recordId,
  recordLabel,
  record,
  onClose,
}: AutomationsTarget & {
  readonly open: boolean;
  readonly onClose: () => void;
}) {
  const access = useAutomationAccess();
  const noun = recordNoun(entity);
  const records = pluralNoun(noun);
  const named = recordLabel || `this ${noun}`;

  return (
    <Sheet
      open={open}
      onClose={onClose}
      title={`Automations · ${recordLabel || humanize(recordId ? noun : records)}`}
      subtitle={
        recordId
          ? `What decided about ${named}, and what acts on ${records}`
          : `Rules, workflows and approvals that act on ${records}`
      }
      footer={
        <>
          <Btn
            variant="quiet"
            icon={<RefreshCwIcon className="size-3.5" />}
            onClick={() => invalidateErpResources(RECORD_AUTOMATION_KEY)}
          >
            Refresh
          </Btn>
          {access.rules && (
            <ButtonLink
              to={erpModulePath('workflow', 'logic')}
              icon={<SparklesIcon className="size-3.5" aria-hidden="true" />}
            >
              All rules
            </ButtonLink>
          )}
          {access.workflows && (
            <ButtonLink
              to={erpModulePath('workflow')}
              icon={<WorkflowIcon className="size-3.5" aria-hidden="true" />}
            >
              All workflows
            </ButtonLink>
          )}
        </>
      }
    >
      {open && access.any ? (
        <div className="flex flex-col gap-5">
          {recordId && access.rules && (
            <DecisionsSection
              key={`${entity}:${recordId}`}
              entity={entity}
              recordId={recordId}
              record={record}
            />
          )}
          {recordId && access.workflows && (
            <RunsSection entity={entity} records={records} recordId={recordId} />
          )}
          {access.rules && <RulesSection entity={entity} records={records} access={access} />}
          {access.workflows && (
            <WorkflowsSection
              entity={entity}
              records={records}
              recordId={recordId}
              recordLabel={named}
              access={access}
            />
          )}
          <ApprovalsSection entity={entity} records={records} access={access} />
          {!recordId && access.workflows && <RunsSection entity={entity} records={records} />}
        </div>
      ) : (
        <AutomationNote>Your role cannot see rules or workflows.</AutomationNote>
      )}
    </Sheet>
  );
}
