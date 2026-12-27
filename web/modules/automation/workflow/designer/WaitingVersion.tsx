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
import { changeWords } from '../components/RevisionList';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { refusalWords } from '../lib/issueWords';
import { decideWorkflowRevision, type WorkflowRevision } from '../lib/workflowApi';

export const WHO_APPROVES =
  'Somebody else has to approve it: an administrator, or a person whose role may approve automation rules and edit workflows.';

/** The address of the designer with its versions open, for the person who approves. */
export const versionsLink = (workflowId: string, origin: string): string =>
  `${origin}${workflowDesignerPath(workflowId)}?versions=1`;

/** The version that waits for a second person: what it is, and approving or sending it back. */
export function WaitingVersion({
  workflowId,
  revision,
  sentBy,
  runs,
  mayApprove,
  unsaved,
  onDecided,
}: {
  readonly workflowId: string;
  readonly revision: WorkflowRevision;
  readonly sentBy: string | undefined;
  /** What keeps running until then. */
  readonly runs: string;
  readonly mayApprove: boolean;
  /** Changes in the designer that approving would throw away. */
  readonly unsaved: boolean;
  readonly onDecided: (verdict: 'approve' | 'reject') => void;
}) {
  const toast = useToast();
  const catalog = useAutomationCatalog();
  const appTitle = useModuleTitle();
  const [approving, setApproving] = useState(false);
  const [sendingBack, setSendingBack] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const summary = changeWords(revision.summary);
  const said = /[.!?…]$/.test(summary) ? `“${summary}”` : `“${summary}”.`;

  const decide = async (verdict: 'approve' | 'reject') => {
    setBusy(true);
    try {
      await decideWorkflowRevision(workflowId, revision.id, verdict, reason);
      toast.push(
        verdict === 'approve'
          ? `Version ${revision.version} is approved and is the one that runs.`
          : `Version ${revision.version} is sent back.`,
        'success',
      );
      setApproving(false);
      onDecided(verdict);
    } catch (err) {
      toast.push(
        err instanceof ErpApiError && err.status === 403
          ? 'You cannot decide on this version. Whoever sent it cannot approve it, and the role of the person who does must allow it.'
          : refusalWords(
              err,
              verdict === 'approve'
                ? `Version ${revision.version} cannot run as it is.`
                : 'Could not send the version back.',
              { catalog: catalog.data, appTitle },
            ),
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
        {sentBy ? `${sentBy} sent it` : 'Sent'} <Timestamp value={revision.createdAt} />
        {summary ? `: ${said}` : '.'} {runs}
      </p>
      {mayApprove ? (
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
                  onClick={() => setApproving(true)}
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
      <CopyButton
        value={versionsLink(workflowId, window.location.origin)}
        label="Copy the link to this version"
        text="Copy a link for them"
        className="w-fit"
      />
      <ConfirmDialog
        open={approving}
        title={`Approve version ${revision.version}?`}
        body={`It becomes the version that runs. It also replaces the draft, with any change ${
          unsaved
            ? 'saved after it was sent and what you have not saved here'
            : 'saved after it was sent'
        }.`}
        confirmLabel="Approve"
        busyLabel="Approving…"
        tone="primary"
        busy={busy}
        onConfirm={() => void decide('approve')}
        onClose={() => setApproving(false)}
      />
    </section>
  );
}
