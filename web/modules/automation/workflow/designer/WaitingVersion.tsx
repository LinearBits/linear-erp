import { chromeText, cn, Hint, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { workflowDesignerPath } from '@erp/components/automationPaths';
import { CopyButton } from '@erp/components/CopyButton';
import { Timestamp } from '@erp/components/Timestamp';
import { changeWords } from '../components/RevisionList';
import { VersionChange } from '../components/VersionChange';
import { VersionDecision } from '../components/VersionDecision';
import type { WorkflowDocument, WorkflowRevision } from '../lib/workflowApi';

export const WHO_APPROVES =
  'Somebody else has to approve it: an administrator, or a person whose role may approve automation rules and edit workflows.';

/** The address of the designer with its versions open, for the person who approves. */
export const versionsLink = (workflowId: string, origin: string): string =>
  `${origin}${workflowDesignerPath(workflowId)}?versions=1`;

/** The version that waits for a second person: what it is, what it would change, and what this person may do with it. */
export function WaitingVersion({
  workflowId,
  revision,
  sentBy,
  mine,
  runs,
  mayApprove,
  mayPublish,
  onDecided,
}: {
  readonly workflowId: string;
  readonly revision: WorkflowRevision;
  readonly sentBy: string | undefined;
  /** This person sent it. */
  readonly mine: boolean;
  /** What keeps running until then. */
  readonly runs: string;
  readonly mayApprove: boolean;
  readonly mayPublish: boolean;
  /** The workflow after its approval; null when the version went back to whoever sent it. */
  readonly onDecided: (approved: WorkflowDocument | null) => void;
}) {
  const summary = changeWords(revision.summary);
  const said = /[.!?…]$/.test(summary) ? `“${summary}”` : `“${summary}”.`;
  const sender = mine ? 'You' : sentBy;
  return (
    <section
      aria-label="Waits for approval"
      className={cn(RADIUS_SHELL, 'flex flex-col gap-2 border border-edge bg-panel2 p-3')}
    >
      <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
        Version {revision.version} waits for approval
      </h3>
      <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
        {sender ? `${sender} sent it` : 'Sent'} <Timestamp value={revision.createdAt} />
        {summary ? `: ${said}` : '.'} {runs}
      </p>
      <VersionChange workflowId={workflowId} revisionId={revision.id} />
      {(mine || !mayApprove) && (
        <Hint>{WHO_APPROVES} They find it here, under Versions of this workflow.</Hint>
      )}
      <VersionDecision
        workflowId={workflowId}
        revision={revision}
        mine={mine}
        mayApprove={mayApprove}
        mayPublish={mayPublish}
        onDecided={onDecided}
      >
        <CopyButton
          value={versionsLink(workflowId, window.location.origin)}
          label="Copy the link to this version"
          text="Copy a link for them"
          className="w-fit"
        />
      </VersionDecision>
    </section>
  );
}
