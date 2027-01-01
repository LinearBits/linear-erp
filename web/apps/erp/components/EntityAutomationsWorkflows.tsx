import { useState } from 'react';
import { GitForkIcon, PencilIcon, PlayIcon, PlusIcon, WorkflowIcon } from 'lucide-react';
import { Btn, EmptyState, useToast } from '@linearbits/sdk/ui';
import { RECORD_AUTOMATION_KEY } from '@erp/hooks/automationSync';
import { useErpCompanyId } from '@erp/hooks/useErpSession';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import type { AutomationAccess } from './automationAccess';
import {
  fetchWorkflowIndex,
  newWorkflowPath,
  workflowDesignerPath,
  type WorkflowIndexEntry,
} from './automationIndex';
import { startWorkflow } from './automationRecord';
import { runWords, triggerWords } from './automationWords';
import { ButtonLink } from './ButtonLink';
import { LogicFlowButton } from './LogicFlowButton';
import {
  AutomationList,
  AutomationRead,
  AutomationRow,
  AutomationSection,
  OnOffChip,
} from './EntityAutomationsParts';
import { ConfirmDialog } from './Sheet';

export const RUNS_KEY = `${RECORD_AUTOMATION_KEY}runs:`;

function workflowNote(workflow: WorkflowIndexEntry, entity: string): string {
  const starts = triggerWords(workflow.trigger, entity);
  if (!workflow.lastRunStatus) return `${starts}. It has not run yet.`;
  return `${starts}. Last run: ${runWords(workflow.lastRunStatus).label.toLowerCase()}.`;
}

/** The workflows that start from records of a type, or from one record, and a way to run one by hand. */
export function WorkflowsSection({
  entity,
  records,
  recordId,
  recordLabel,
  access,
}: {
  readonly entity: string;
  /** The records in words: "sales orders". */
  readonly records: string;
  readonly recordId?: string | undefined;
  readonly recordLabel: string;
  readonly access: AutomationAccess;
}) {
  const toast = useToast();
  const companyId = useErpCompanyId();
  const [asked, setAsked] = useState<WorkflowIndexEntry | null>(null);
  const [starting, setStarting] = useState(false);
  const workflows = useErpResource(
    `${RECORD_AUTOMATION_KEY}wf:${entity}:${recordId ?? ''}`,
    (signal) => fetchWorkflowIndex(signal, entity, recordId),
  );

  const run = async (workflow: WorkflowIndexEntry) => {
    if (!recordId) return;
    setStarting(true);
    try {
      await startWorkflow(workflow.id, entity, recordId, companyId);
      toast.push(`Started “${workflow.name}”`, 'success');
      invalidateErpResources(RUNS_KEY);
    } catch (err) {
      toast.push(
        err instanceof Error ? err.message : 'Could not start the workflow. Try again.',
        'error',
      );
    } finally {
      setStarting(false);
      setAsked(null);
    }
  };

  const add = access.createWorkflows && (
    <ButtonLink
      size="xs"
      to={newWorkflowPath(entity)}
      icon={<PlusIcon className="size-3" aria-hidden="true" />}
    >
      Add a workflow
    </ButtonLink>
  );

  return (
    <AutomationSection
      title="Workflows"
      count={workflows.data?.length}
      action={workflows.data?.length ? add : undefined}
    >
      <AutomationRead what="Workflows" read={workflows}>
        {(list) =>
          list.length === 0 ? (
            <EmptyState
              className="py-5"
              icon={<WorkflowIcon />}
              title={`No workflows for ${records} yet`}
              hint="A workflow does something by itself when a record changes: it sends a message, asks for approval or creates the next document."
              action={add || undefined}
            />
          ) : (
            <AutomationList label="Workflows">
              {list.map((workflow) => {
                const mayEdit = access.editWorkflows && workflow.canChange;
                return (
                  <AutomationRow
                    key={workflow.id}
                    title={workflow.name}
                    chip={<OnOffChip on={workflow.enabled} />}
                    note={workflowNote(workflow, entity)}
                    actions={
                      <>
                        <LogicFlowButton
                          target={{ kind: 'workflow', id: workflow.id, title: workflow.name }}
                          label={`View flow for ${workflow.name}`}
                          icon={<GitForkIcon className="size-3" aria-hidden="true" />}
                        >
                          View flow
                        </LogicFlowButton>
                        {recordId && workflow.enabled && access.runWorkflows && (
                          <Btn
                            size="xs"
                            variant="ghost"
                            aria-label={`Run ${workflow.name}`}
                            icon={<PlayIcon className="size-3" />}
                            onClick={() => setAsked(workflow)}
                          >
                            Run
                          </Btn>
                        )}
                        <ButtonLink
                          size="xs"
                          variant="quiet"
                          to={workflowDesignerPath(workflow.id)}
                          aria-label={`${mayEdit ? 'Edit' : 'Open'} ${workflow.name}`}
                          icon={
                            mayEdit ? (
                              <PencilIcon className="size-3" aria-hidden="true" />
                            ) : (
                              <WorkflowIcon className="size-3" aria-hidden="true" />
                            )
                          }
                        >
                          {mayEdit ? 'Edit' : 'Open'}
                        </ButtonLink>
                      </>
                    }
                  />
                );
              })}
            </AutomationList>
          )
        }
      </AutomationRead>
      <ConfirmDialog
        open={asked !== null}
        tone="primary"
        title={`Run “${asked?.name ?? ''}” for ${recordLabel}?`}
        body="It starts at once. Messages it sends and changes it makes are real, and stay."
        confirmLabel="Run it now"
        busy={starting}
        onConfirm={() => {
          if (asked) void run(asked);
        }}
        onClose={() => setAsked(null)}
      />
    </AutomationSection>
  );
}
