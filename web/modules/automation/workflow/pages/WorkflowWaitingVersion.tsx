import { chromeText, cn } from '@linearbits/sdk/ui';
import { workflowDesignerPath } from '@erp/components/automationPaths';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { Timestamp } from '@erp/components/Timestamp';
import { TextLink } from '../components/links';
import { changeWords } from '../components/RevisionList';
import { VersionChange } from '../components/VersionChange';
import { VersionDecision } from '../components/VersionDecision';
import type { WaitingWorkflow } from '../lib/waitingVersions';

/** One version of a workflow that waits, among the others: what it is, what it would change, and the decision. */
export function WorkflowWaitingVersion({
  waiting: { workflowId, name, revision },
  mine,
  mayApprove,
  mayPublish,
  startsOpen,
}: {
  readonly waiting: WaitingWorkflow;
  readonly mine: boolean;
  readonly mayApprove: boolean;
  readonly mayPublish: boolean;
  readonly startsOpen: boolean;
}) {
  const summary = changeWords(revision.summary);
  const sender = mine ? 'You' : revision.submittedByName;
  return (
    <li data-row-key={revision.id} className="space-y-2 px-3 py-3">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h3 className={cn(chromeText.sm, 'm-0 font-medium wrap-anywhere text-ink')}>
            <TextLink to={`${workflowDesignerPath(workflowId)}?versions=1`}>{name}</TextLink>
          </h3>
          <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>
            Version {revision.version} · {sender ? `${sender} sent it` : 'Sent'}{' '}
            <Timestamp value={revision.createdAt} />
          </p>
          {summary && (
            <p className={cn(chromeText.sm, 'm-0 mt-1 wrap-anywhere text-ink')}>“{summary}”</p>
          )}
        </div>
        <LogicFlowButton target={{ kind: 'workflow', id: workflowId, title: name }}>
          View on canvas
        </LogicFlowButton>
      </div>
      <VersionChange
        workflowId={workflowId}
        revisionId={revision.id}
        name={name}
        startsOpen={startsOpen}
      />
      <VersionDecision
        workflowId={workflowId}
        revision={revision}
        name={name}
        mine={mine}
        mayApprove={mayApprove}
        mayPublish={mayPublish}
      >
        <span className={cn(chromeText.xs, 'text-ink3')}>
          {mine
            ? 'You sent this one, so somebody else has to approve it.'
            : 'An administrator, or a person whose role may approve automation rules and edit workflows, decides on it.'}
        </span>
      </VersionDecision>
    </li>
  );
}
