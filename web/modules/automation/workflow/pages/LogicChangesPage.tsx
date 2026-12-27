import { useRef, useState } from 'react';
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
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ReadGate } from '../components/ReadGate';
import { usePeopleNames } from '../components/usePeopleNames';
import { useAutomationChangeSync } from '../lib/automationCatalog';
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
import { errorMessage } from '../lib/workflowApi';
import { LogicWaitingChange } from './LogicWaitingChange';
import { useRuleAccess } from './useRuleAccess';

/** Whether a second person approves every change of a rule: a switch for who may set it, a sentence for the others. */
function SecondPerson({ gate }: { readonly gate: ApprovalGate }) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  if (!gate.canChange) {
    return (
      <p className="m-0 text-sm text-ink2">
        {gate.enabled
          ? 'A second person approves every change of a rule before it decides.'
          : 'A change of a rule decides as soon as it is published. An administrator of the workspace can have a second person approve each one.'}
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
          ? 'From now on a second person approves every change of a rule.'
          : 'A change of a rule now decides as soon as it is published.',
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
      label="Have a second person approve every change of a rule"
      hint="For every company of this workspace. Changes that wait already keep waiting."
      checked={gate.enabled}
      busy={busy}
      onChange={(enabled) => void change(enabled)}
    />
  );
}

/** `/erp/workflow/logic-changes`: the changes of business rules that wait for a second person. */
export default function LogicChangesPage() {
  const may = useRuleAccess();
  const viewer = useErpViewer();
  const pending = useErpResource(PENDING_RULES_KEY, listPendingRuleChanges);
  const catalog = useErpResource(LOGIC_CATALOG_KEY, fetchLogicCatalog);
  const gate = useErpResource(APPROVAL_GATE_KEY, fetchApprovalGate);
  const changes = pending.data ?? [];
  const names = usePeopleNames(changes.map((change) => change.submittedById));
  const list = useRef<HTMLDivElement>(null);
  useFocusRescue(list);
  useAutomationChangeSync(refreshRules);

  const reload = () => {
    pending.reload();
    catalog.reload();
    gate.reload();
  };

  return (
    <ErpPage
      size="default"
      icon={ClipboardCheckIcon}
      eyebrow="Business rules"
      title="Changes to approve"
      description="Changes of business rules that wait for a second person. What decides now keeps deciding until then."
      actions={
        <>
          <ButtonLink to={erpModulePath('workflow', 'logic')}>All rules</ButtonLink>
          <RefreshButton
            loading={pending.loading || catalog.loading || gate.loading}
            onClick={reload}
            updatedAt={pending.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {pending.data && pending.error && (
          <PartFailed
            quiet
            what="the latest changes"
            error={pending.error}
            onRetry={pending.reload}
          />
        )}
        <ErpSection
          id="rule-changes-waiting"
          title="Waiting"
          count={pending.data?.length}
          collapsible={false}
          landmark
        >
          <div ref={list} tabIndex={-1} className="outline-none">
            <ReadGate
              read={pending}
              ready={pending.data !== undefined}
              what="the changes that wait"
              className="m-[var(--erp-panel-pad,0.75rem)]"
            >
              {changes.length === 0 ? (
                <EmptyState
                  className="py-8"
                  icon={<ClipboardCheckIcon />}
                  title="Nothing waits for approval"
                  hint={
                    gate.data?.enabled === false
                      ? 'Your company does not ask a second person, so a change decides as soon as it is published.'
                      : 'When somebody publishes a change of a rule, it waits here until a second person approves it.'
                  }
                />
              ) : (
                <ul
                  aria-label="Changes that wait for approval"
                  className="m-0 list-none divide-y divide-edge p-0"
                >
                  {changes.map((change, index) => {
                    const rule = catalog.data?.find((each) => each.key === change.ruleKey);
                    return (
                      <LogicWaitingChange
                        key={change.id}
                        change={change}
                        title={rule?.title ?? ruleName(change.ruleKey)}
                        when={rule ? ruleWhen(rule) : ''}
                        sentBy={names.get(change.submittedById)}
                        mine={Boolean(viewer.userId) && viewer.userId === change.submittedById}
                        mayApprove={may.approve}
                        mayPublish={may.publish}
                        startsOpen={index === 0}
                      />
                    );
                  })}
                </ul>
              )}
            </ReadGate>
          </div>
        </ErpSection>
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
