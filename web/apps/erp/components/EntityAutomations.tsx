import { RefreshCwIcon, SparklesIcon, WorkflowIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { RECORD_AUTOMATION_KEY } from '@erp/hooks/automationSync';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun, humanize } from '@erp/kit/entity';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useAutomationAccess } from './automationAccess';
import { ButtonLink } from './ButtonLink';
import { ErpDialog } from './ErpDialog';
import { AutomationNote } from './EntityAutomationsParts';
import { ApprovalsSection } from './EntityAutomationsApprovals';
import { DecisionsSection, RunsSection } from './EntityAutomationsHistory';
import { RulesSection } from './EntityAutomationsRules';
import { WorkflowsSection } from './EntityAutomationsWorkflows';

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
  const noun = entityNoun(entity);
  const records = pluralNoun(noun);
  const named = recordLabel || `this ${noun}`;
  const hasPolicies = access.rules || access.chains;
  const hasActivity = access.workflows || (Boolean(recordId) && access.rules);

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="xlarge"
      padded={false}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-ink2">
          <WorkflowIcon className="size-4" aria-hidden="true" />
        </span>
      }
      title={`Automations · ${recordLabel || humanize(recordId ? noun : records)}`}
      subtitle={
        recordId
          ? `What decided about ${named}, and what acts on ${records}`
          : `Rules, workflows and approvals that act on ${records}`
      }
      className="md:max-w-[min(70rem,calc(100vw-2rem))]"
      footer={
        <>
          <Btn
            variant="quiet"
            className="me-auto"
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
        <div
          className={
            hasPolicies && hasActivity
              ? 'grid min-h-0 flex-1 grid-cols-1 divide-y divide-border-default lg:grid-cols-2 lg:divide-x lg:divide-y-0 lg:overflow-hidden'
              : 'min-h-0 flex-1 overflow-y-auto p-4 sm:p-5'
          }
        >
          {hasPolicies && (
            <div className="flex min-w-0 flex-col gap-5 p-4 sm:p-5 lg:overflow-y-auto">
              {access.rules && <RulesSection entity={entity} records={records} access={access} />}
              <ApprovalsSection entity={entity} records={records} access={access} />
            </div>
          )}
          {hasActivity && (
            <div className="flex min-w-0 flex-col gap-5 bg-surface-75/35 p-4 sm:p-5 lg:overflow-y-auto">
              {recordId && access.rules && (
                <DecisionsSection
                  key={`${entity}:${recordId}`}
                  entity={entity}
                  recordId={recordId}
                  record={record}
                />
              )}
              {access.workflows && (
                <WorkflowsSection
                  entity={entity}
                  records={records}
                  recordId={recordId}
                  recordLabel={named}
                  access={access}
                />
              )}
              {access.workflows && (
                <RunsSection entity={entity} records={records} recordId={recordId} />
              )}
            </div>
          )}
        </div>
      ) : (
        <div className="p-5">
          <AutomationNote>Your role cannot see rules or workflows.</AutomationNote>
        </div>
      )}
    </ErpDialog>
  );
}
