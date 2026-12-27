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
export const WAITING_WORKFLOW_VERSIONS_KEY = 'workflow:documents:waiting:senders';

/** Who sent each change that waits for a second person. */
const sendersOf =
  (list: string) =>
  async (signal: AbortSignal): Promise<readonly string[]> => {
    const path = tenantWorkflowPath(list);
    if (!path) return [];
    const answer = unwrapData<{
      readonly revisions?: readonly { readonly submittedById?: string | null }[] | null;
    } | null>(await erpRequest(path, { signal }));
    return (answer?.revisions ?? []).map((change) => change.submittedById ?? '');
  };
const ruleSenders = sendersOf('/logic/revisions/pending');
const workflowSenders = sendersOf('/workflows/revisions/pending');

function waitingWords(rules: number, workflows: number): { title: string; description: string } {
  const verb = rules + workflows === 1 ? 'waits' : 'wait';
  const ofRules = `${countOf(rules, 'change')} of business rules`;
  if (!workflows)
    return {
      title: `${ofRules} ${verb} for approval`,
      description: 'What decides now keeps deciding until then.',
    };
  const ofWorkflows = countOf(workflows, 'workflow version');
  return {
    title: `${rules ? `${ofRules} and ${ofWorkflows}` : ofWorkflows} ${verb} for approval`,
    description: 'What runs now keeps running until then.',
  };
}

/** Leads a person who may approve changes of business rules and workflows to the ones somebody else sent. */
export function WaitingRuleChanges() {
  const can = useErpCan();
  const access = useAutomationAccess();
  const { userId } = useErpViewer();
  const approves = can('workflowlogic:approve') || can('config_revision:approve');
  const rules = useErpResource(
    approves && access.rules ? WAITING_RULE_CHANGES_KEY : null,
    ruleSenders,
  );
  const workflows = useErpResource(
    approves && access.editWorkflows ? WAITING_WORKFLOW_VERSIONS_KEY : null,
    workflowSenders,
  );
  const reads = [
    { read: rules, what: 'the changes of business rules that wait' },
    { read: workflows, what: 'the workflow versions that wait' },
  ];
  const [ofRules = 0, ofWorkflows = 0] = reads.map(
    ({ read }) => (read.data ?? []).filter((sender) => !sender || sender !== userId).length,
  );
  const words = waitingWords(ofRules, ofWorkflows);
  return (
    <>
      {reads.map(({ read, what }) => {
        const failure = read.error ?? read.lastError;
        return (
          failure && (
            <LoadFailed key={what} quiet what={what} error={failure} onRetry={read.reload} />
          )
        );
      })}
      {ofRules + ofWorkflows > 0 && (
        <Notice
          compact
          badge="Automation"
          badgeTone="warning"
          title={words.title}
          description={words.description}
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
