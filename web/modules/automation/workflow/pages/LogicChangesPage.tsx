import { useRef, useState, type ReactNode } from 'react';
import { ClipboardCheckIcon } from 'lucide-react';
import { EmptyState, useToast } from '@linearbits/sdk/ui';
import { ruleName } from '@erp/components/automationWords';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as PartFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { erpModulePath } from '@erp/erpPaths';
import type { AutomationChangeEvent } from '@erp/hooks/automationSync';
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import {
  invalidateErpResources,
  useErpResource,
  type ErpResource,
} from '@erp-platform/api/useErpResource';
import { ReadGate } from '../components/ReadGate';
import { usePeopleNames } from '../components/usePeopleNames';
import { refreshWorkflows, useAutomationChangeSync } from '../lib/automationCatalog';
import { fetchLogicCatalog, LOGIC_CATALOG_KEY, refreshRules } from '../lib/logicStudio';
import {
  APPROVAL_GATE_KEY,
  fetchApprovalGate,
  listPendingRuleChanges,
  PENDING_RULES_KEY,
  setApprovalGate,
  type ApprovalGate,
} from '../lib/logicStudioApproval';
import { ruleWhen } from '../lib/ruleStanding';
import { listWaitingWorkflows, WAITING_WORKFLOWS_KEY } from '../lib/waitingVersions';
import { errorMessage } from '../lib/workflowApi';
import { LogicWaitingChange } from './LogicWaitingChange';
import { useRuleAccess } from './useRuleAccess';
import { WorkflowWaitingVersion } from './WorkflowWaitingVersion';

/** Whether a second person approves every change: a switch for who may set it, a sentence for the others. */
function SecondPerson({ gate }: { readonly gate: ApprovalGate }) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  if (!gate.canChange) {
    return (
      <p className="m-0 text-sm text-ink2">
        {gate.enabled
          ? 'A second person approves every change of a rule or workflow before it takes effect.'
          : 'A change of a rule or workflow takes effect as soon as it is published. An administrator of the workspace can have a second person approve each one.'}
      </p>
    );
  }
  const change = async (enabled: boolean) => {
    setBusy(true);
    try {
      await setApprovalGate(enabled);
      invalidateErpResources(APPROVAL_GATE_KEY);
      toast.push(
        enabled
          ? 'From now on a second person approves every change of a rule or workflow.'
          : 'A change of a rule or workflow now takes effect as soon as it is published.',
        'success',
      );
    } catch (err) {
      toast.push(errorMessage(err, 'Could not change the setting.'), 'error');
    } finally {
      setBusy(false);
    }
  };
  return (
    <ErpSwitch
      label="Have a second person approve every change of a rule or workflow"
      hint="For every company of this workspace. Changes that wait already keep waiting."
      checked={gate.enabled}
      busy={busy}
      onChange={(enabled) => void change(enabled)}
    />
  );
}

function refreshWaiting(event: AutomationChangeEvent): void {
  refreshRules(event);
  refreshWorkflows(event);
}

/** What waits of one kind. Without anything to show the page says so once, for both kinds. */
function Waiting({
  id,
  title,
  read,
  count,
  what,
  children,
}: {
  readonly id: string;
  readonly title: string;
  readonly read: ErpResource<unknown>;
  readonly count: number;
  /** "the changes of business rules that wait" */
  readonly what: string;
  readonly children: ReactNode;
}) {
  if (read.data !== undefined && count === 0) return null;
  return (
    <ErpSection
      id={id}
      title={title}
      count={read.data === undefined ? undefined : count}
      collapsible={false}
      landmark
    >
      <ReadGate
        read={read}
        ready={read.data !== undefined}
        what={what}
        className="m-[var(--erp-panel-pad,0.75rem)]"
      >
        <ul
          aria-label={`${title} that wait for approval`}
          className="m-0 list-none divide-y divide-edge p-0"
        >
          {children}
        </ul>
      </ReadGate>
    </ErpSection>
  );
}

/** `/erp/workflow/logic-changes`: the changes of business rules and workflows that wait for a second person. */
export default function LogicChangesPage() {
  const may = useRuleAccess();
  const can = useErpCan();
  const seesWorkflows = can('workflows:view');
  const editsWorkflows = can('workflows:edit');
  const viewer = useErpViewer();
  const isMine = (sender: string | undefined) => Boolean(viewer.userId) && viewer.userId === sender;
  const pending = useErpResource(PENDING_RULES_KEY, listPendingRuleChanges);
  const versions = useErpResource(
    seesWorkflows ? WAITING_WORKFLOWS_KEY : null,
    listWaitingWorkflows,
  );
  const catalog = useErpResource(LOGIC_CATALOG_KEY, fetchLogicCatalog);
  const gate = useErpResource(APPROVAL_GATE_KEY, fetchApprovalGate);
  const changes = pending.data ?? [];
  const waitingVersions = versions.data ?? [];
  const nothingWaits =
    pending.data?.length === 0 && (!seesWorkflows || versions.data?.length === 0);
  const names = usePeopleNames(
    changes.map((change) => (change.submittedByName ? undefined : change.submittedById)),
  );
  const list = useRef<HTMLDivElement>(null);
  useFocusRescue(list);
  useAutomationChangeSync(refreshWaiting);

  const reload = () => {
    pending.reload();
    versions.reload();
    catalog.reload();
    gate.reload();
  };

  return (
    <ErpPage
      size="default"
      icon={ClipboardCheckIcon}
      eyebrow="Automation"
      title="Changes to approve"
      description="Changes of business rules and workflows that wait for a second person. What runs now keeps running until then."
      actions={
        <>
          <ButtonLink to={erpModulePath('workflow', 'logic')}>All rules</ButtonLink>
          {seesWorkflows && <ButtonLink to={erpModulePath('workflow')}>All workflows</ButtonLink>}
          <RefreshButton
            loading={pending.loading || versions.loading || catalog.loading || gate.loading}
            onClick={reload}
            updatedAt={pending.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {[pending, versions].map(
          (read, index) =>
            read.data &&
            read.error && (
              <PartFailed
                key={index}
                quiet
                what="the latest changes"
                error={read.error}
                onRetry={read.reload}
              />
            ),
        )}
        <div ref={list} tabIndex={-1} className="outline-none">
          <ErpStack>
            <Waiting
              id="rule-changes-waiting"
              title="Business rules"
              read={pending}
              count={changes.length}
              what="the changes of business rules that wait"
            >
              {changes.map((change, index) => {
                const rule = catalog.data?.find((each) => each.key === change.ruleKey);
                return (
                  <LogicWaitingChange
                    key={change.id}
                    change={change}
                    title={rule?.title ?? ruleName(change.ruleKey)}
                    when={rule ? ruleWhen(rule) : ''}
                    sentBy={change.submittedByName || names.get(change.submittedById)}
                    mine={isMine(change.submittedById)}
                    mayApprove={may.approve}
                    mayPublish={may.publish}
                    startsOpen={index === 0}
                  />
                );
              })}
            </Waiting>
            {seesWorkflows && (
              <Waiting
                id="workflow-versions-waiting"
                title="Workflows"
                read={versions}
                count={waitingVersions.length}
                what="the workflow versions that wait"
              >
                {waitingVersions.map((waiting, index) => (
                  <WorkflowWaitingVersion
                    key={waiting.revision.id}
                    waiting={waiting}
                    mine={isMine(waiting.revision.submittedBy)}
                    mayApprove={editsWorkflows && may.approve}
                    mayPublish={editsWorkflows && may.publish}
                    startsOpen={index === 0}
                  />
                ))}
              </Waiting>
            )}
            {nothingWaits && (
              <ErpSection id="nothing-waiting" title="Waiting" collapsible={false} landmark>
                <EmptyState
                  className="py-8"
                  icon={<ClipboardCheckIcon />}
                  title="Nothing waits for approval"
                  hint={
                    gate.data?.enabled === false
                      ? 'Your company does not ask a second person, so a change takes effect as soon as it is published.'
                      : 'When somebody publishes a change of a rule or workflow, it waits here until a second person approves it.'
                  }
                />
              </ErpSection>
            )}
          </ErpStack>
        </div>
        <ErpSection
          id="rule-changes-setting"
          title="Who approves"
          collapsible={false}
          landmark
          padded
        >
          <ReadGate read={gate} ready={gate.data !== undefined} what="who has to approve">
            {gate.data && <SecondPerson gate={gate.data} />}
          </ReadGate>
        </ErpSection>
      </ErpStack>
    </ErpPage>
  );
}
