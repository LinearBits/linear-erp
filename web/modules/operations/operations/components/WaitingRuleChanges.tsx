import { Notice } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { useAutomationAccess } from '@erp/components/automationAccess';
import { tenantWorkflowPath } from '@erp/components/automationIndex';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { AUTOMATION_LOGIC_KEY } from '@erp/hooks/automationSync';
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { countOf } from '@erp/kit/format';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';

export const WAITING_RULE_CHANGES_KEY = `${AUTOMATION_LOGIC_KEY}pending:senders`;

/** Who sent each change of a business rule that waits for a second person. */
async function fetchSenders(signal: AbortSignal): Promise<readonly string[]> {
  const path = tenantWorkflowPath('/logic/revisions/pending');
  if (!path) return [];
  const answer = unwrapData<{
    readonly revisions?: readonly { readonly submittedById?: string | null }[] | null;
  } | null>(await erpRequest(path, { signal }));
  return (answer?.revisions ?? []).map((change) => change.submittedById ?? '');
}

/** Leads a person who may approve changes of business rules to the ones somebody else sent. */
export function WaitingRuleChanges() {
  const can = useErpCan();
  const { rules } = useAutomationAccess();
  const { userId } = useErpViewer();
  const approves = rules && (can('workflowlogic:approve') || can('config_revision:approve'));
  const senders = useErpResource(approves ? WAITING_RULE_CHANGES_KEY : null, fetchSenders);
  const failure = senders.error ?? senders.lastError;
  const waiting = (senders.data ?? []).filter((sender) => !sender || sender !== userId).length;
  return (
    <>
      {failure && (
        <LoadFailed
          quiet
          what="the changes of business rules that wait"
          error={failure}
          onRetry={senders.reload}
        />
      )}
      {waiting > 0 && (
        <Notice
          compact
          badge="Business rules"
          badgeTone="warning"
          title={`${countOf(waiting, 'change')} of business rules ${waiting === 1 ? 'waits' : 'wait'} for approval`}
          description="What decides now keeps deciding until then."
          actions={
            <ButtonLink size="xs" to={erpModulePath('workflow', 'logic-changes')}>
              See what waits
            </ButtonLink>
          }
        />
      )}
    </>
  );
}
