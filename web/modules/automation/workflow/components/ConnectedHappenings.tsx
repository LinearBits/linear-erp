import type { ReactNode } from 'react';
import { PlusIcon, SparklesIcon, WorkflowIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { AutomationAccess } from '@erp/components/automationAccess';
import {
  newRulePath,
  ruleState,
  ruleStudioPath,
  workflowDesignerPath,
} from '@erp/components/automationIndex';
import { ButtonLink } from '@erp/components/ButtonLink';
import { OnOffChip } from '@erp/components/EntityAutomationsParts';
import { LogicFlowLink } from '@erp/components/LogicFlowButton';
import type { LogicFlowTarget } from '@erp/components/logicFlowContext';
import type { Happening } from '../lib/connections';
import { newWorkflowOnPath } from '../lib/paths';
import { lastRunFailed, type WorkflowRow } from '../lib/workflowList';

/** One rule or workflow at a moment: what it is, its name, and whether it runs. */
function Acting({
  kind,
  title,
  to,
  target,
  on,
  note,
}: {
  readonly kind: 'Rule' | 'Workflow';
  readonly title: string;
  readonly to: string;
  readonly target: LogicFlowTarget;
  readonly on: boolean;
  readonly note: string;
}) {
  const Icon = kind === 'Rule' ? SparklesIcon : WorkflowIcon;
  return (
    <li className={cn(chromeText.sm, 'flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5')}>
      <span className="inline-flex shrink-0 items-center gap-1 text-ink3">
        <Icon className="size-3.5" aria-hidden="true" />
        {kind}
      </span>
      <LogicFlowLink
        target={target}
        fallbackTo={to}
        className={cn(
          focusRing,
          'min-w-0 font-medium wrap-anywhere text-accent underline-offset-2 hover:underline',
        )}
      >
        {title}
      </LogicFlowLink>
      <OnOffChip on={on} />
      {note && <span className={cn(chromeText.xs, 'text-ink3')}>{note}</span>}
    </li>
  );
}

export function ActingWorkflow({
  workflow,
  note = '',
}: {
  readonly workflow: WorkflowRow;
  readonly note?: string | undefined;
}) {
  return (
    <Acting
      kind="Workflow"
      title={workflow.name}
      to={workflowDesignerPath(workflow.id)}
      target={{ kind: 'workflow', id: workflow.id, title: workflow.name }}
      on={workflow.enabled}
      note={[note, lastRunFailed(workflow) ? 'Its last run failed' : ''].filter(Boolean).join('. ')}
    />
  );
}

function AddLink({
  to,
  when,
  children,
}: {
  readonly to: string;
  readonly when: string;
  readonly children: string;
}) {
  return (
    <ButtonLink
      size="xs"
      variant="quiet"
      to={to}
      aria-label={`${children}. ${when}`}
      icon={<PlusIcon className="size-3" aria-hidden="true" />}
    >
      {children}
    </ButtonLink>
  );
}

/** What acts when something happens, and the ways to add to it. */
export function HappeningItem({
  happening,
  recordType,
  access,
}: {
  readonly happening: Happening;
  readonly recordType: string;
  readonly access: AutomationAccess;
}) {
  const { when, rules, workflows, ruleAt, startsOn } = happening;
  const adds: ReactNode[] = [];
  if (access.editRules && ruleAt)
    adds.push(
      <AddLink key="rule" to={newRulePath(ruleAt)} when={when}>
        Add a rule
      </AddLink>,
    );
  if (access.createWorkflows && startsOn)
    adds.push(
      <AddLink key="workflow" to={newWorkflowOnPath(recordType, startsOn)} when={when}>
        Add a workflow
      </AddLink>,
    );
  const busy = rules.length + workflows.length > 0;
  return (
    <li className="flex flex-col gap-1.5 px-3 py-2">
      <div className="flex min-h-6 flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <span
          className={cn(
            chromeText.sm,
            'min-w-0 flex-1 basis-40 wrap-anywhere',
            busy ? 'font-medium text-ink' : 'text-ink2',
          )}
        >
          {when}
        </span>
        {adds.length > 0 && <span className="flex flex-wrap items-center gap-1">{adds}</span>}
      </div>
      {busy && (
        <ul aria-label={when} className="m-0 flex list-none flex-col gap-1 p-0 ps-3">
          {rules.map((rule) => {
            const { on, note } = ruleState(rule);
            return (
              <Acting
                key={rule.key}
                kind="Rule"
                title={rule.title === when ? 'Your rule' : rule.title}
                to={ruleStudioPath(rule.key)}
                target={{ kind: 'rule', id: rule.key, title: rule.title, subtitle: when }}
                on={on}
                note={note}
              />
            );
          })}
          {workflows.map((workflow) => (
            <ActingWorkflow key={workflow.id} workflow={workflow} />
          ))}
        </ul>
      )}
    </li>
  );
}
