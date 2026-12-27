import { useState } from 'react';
import { CheckIcon, Undo2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  Hint,
  RADIUS_SHELL,
  TextArea,
  useToast,
} from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { workflowDesignerPath } from '@erp/components/automationPaths';
import { useModuleTitle } from '@erp/components/registryContext';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { changeWords } from '../components/RevisionList';
import { broadcastAutomationChange, useAutomationCatalog } from '../lib/automationCatalog';
import { refusalWords } from '../lib/issueWords';
import {
  decideWorkflowRevision,
  WORKFLOWS_KEY,
  type RevisionVerdict,
  type WorkflowDocument,
  type WorkflowRevision,
} from '../lib/workflowApi';

export const WHO_APPROVES =
  'Somebody else has to approve it: an administrator, or a person whose role may approve automation rules and edit workflows.';

/** The address of the designer with its versions open, for the person who approves. */
export const versionsLink = (workflowId: string, origin: string): string =>
  `${origin}${workflowDesignerPath(workflowId)}?versions=1`;

const FAILED: Readonly<Record<RevisionVerdict, (version: string) => string>> = {
  approve: (version) => `Version ${version} cannot run as it is.`,
  reject: () => 'Could not send the version back.',
  withdraw: () => 'Could not take the version back.',
};

const DONE: Readonly<Record<RevisionVerdict, (version: string) => string>> = {
  approve: (version) => `Version ${version} is approved and is the one that runs.`,
  reject: (version) => `Version ${version} is sent back.`,
  withdraw: (version) => `Version ${version} is taken back. The draft stays as it is.`,
};

const QUESTIONS = {
  approve: {
    title: (version: string) => `Approve version ${version}?`,
    body: 'It becomes the version that runs. The draft stays as it is, with what was changed after this version was sent.',
    confirmLabel: 'Approve',
    busyLabel: 'Approving…',
  },
  withdraw: {
    title: (version: string) => `Take version ${version} back?`,
    body: 'Nobody can approve it any more. The draft stays as it is, so you can send it again.',
    confirmLabel: 'Take it back',
    busyLabel: 'Taking it back…',
  },
} as const;

/**
 * The version that waits for a second person: what it is, and what this person
 * may do with it. Whoever sent it cannot approve it, but can take it back.
 */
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
  const toast = useToast();
  const catalog = useAutomationCatalog();
  const appTitle = useModuleTitle();
  const [asking, setAsking] = useState<keyof typeof QUESTIONS | null>(null);
  const [sendingBack, setSendingBack] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const summary = changeWords(revision.summary);
  const said = /[.!?…]$/.test(summary) ? `“${summary}”` : `“${summary}”.`;
  const question = QUESTIONS[asking ?? 'approve'];
  const sender = mine ? 'You' : sentBy;

  const decide = async (verdict: RevisionVerdict) => {
    setBusy(true);
    try {
      const approved = await decideWorkflowRevision(workflowId, revision.id, verdict, reason);
      toast.push(DONE[verdict](revision.version), 'success');
      setAsking(null);
      invalidateErpResources(WORKFLOWS_KEY);
      broadcastAutomationChange('workflow', workflowId);
      onDecided(approved);
    } catch (err) {
      toast.push(
        err instanceof ErpApiError && err.status === 403
          ? 'You cannot decide on this version. Whoever sent it cannot approve it, and the role of the person who does must allow it.'
          : refusalWords(err, FAILED[verdict](revision.version), {
              catalog: catalog.data,
              appTitle,
            }),
        'error',
      );
    } finally {
      setBusy(false);
    }
  };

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
      {mayApprove && !mine ? (
        <>
          {sendingBack && (
            <Field label="Why it goes back" hint="The person who sent it reads this.">
              <TextArea
                rows={3}
                autoFocus
                value={reason}
                onChange={(event) => setReason(event.target.value)}
              />
            </Field>
          )}
          <div className="flex flex-wrap items-center gap-2">
            {sendingBack ? (
              <>
                <Btn variant="danger" loading={busy} onClick={() => void decide('reject')}>
                  Send it back
                </Btn>
                <Btn variant="quiet" disabled={busy} onClick={() => setSendingBack(false)}>
                  Cancel
                </Btn>
              </>
            ) : (
              <>
                <Btn
                  variant="good"
                  icon={<CheckIcon aria-hidden="true" className="size-3.5" />}
                  onClick={() => setAsking('approve')}
                >
                  Approve
                </Btn>
                <Btn
                  variant="ghost"
                  icon={<Undo2Icon aria-hidden="true" className="size-3.5" />}
                  onClick={() => setSendingBack(true)}
                >
                  Send it back…
                </Btn>
              </>
            )}
          </div>
        </>
      ) : (
        <Hint>{WHO_APPROVES} They find it here, under Versions of this workflow.</Hint>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <CopyButton
          value={versionsLink(workflowId, window.location.origin)}
          label="Copy the link to this version"
          text="Copy a link for them"
          className="w-fit"
        />
        {mine && mayPublish && (
          <Btn
            variant="ghost"
            icon={<Undo2Icon aria-hidden="true" className="size-3.5" />}
            onClick={() => setAsking('withdraw')}
          >
            Take it back
          </Btn>
        )}
      </div>
      <ConfirmDialog
        open={asking !== null}
        {...question}
        title={question.title(revision.version)}
        tone="primary"
        busy={busy}
        onConfirm={() => void decide(asking ?? 'approve')}
        onClose={() => setAsking(null)}
      />
    </section>
  );
}
