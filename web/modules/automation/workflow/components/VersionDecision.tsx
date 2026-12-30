import { useEffect, useRef, useState, type ReactNode } from 'react';
import { CheckIcon, Undo2Icon } from 'lucide-react';
import { Btn, Field, TextArea, useToast } from '@linearbits/sdk/ui';
import { useModuleTitle } from '@erp/components/registryContext';
import { ConfirmDialog } from '@erp/components/Sheet';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { broadcastAutomationChange, useAutomationCatalog } from '../lib/automationCatalog';
import { refusalWords } from '../lib/issueWords';
import {
  decideWorkflowRevision,
  revisionsKey,
  WORKFLOWS_KEY,
  type RevisionVerdict,
  type WorkflowDocument,
  type WorkflowRevision,
} from '../lib/workflowApi';

const FAILED: Readonly<Record<RevisionVerdict, (version: string) => string>> = {
  approve: (version) => `Version ${version} cannot run as it is.`,
  reject: () => 'Could not send the version back.',
  withdraw: () => 'Could not take the version back.',
};

const DONE: Readonly<Record<RevisionVerdict, (version: string, runs: boolean) => string>> = {
  approve: (version, runs) =>
    runs
      ? `Version ${version} is approved and is the one that runs.`
      : `Version ${version} is approved. It runs once the workflow is turned on.`,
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

/** What this person may do with a version that waits: whoever sent it cannot approve it, but can take it back. */
export function VersionDecision({
  workflowId,
  revision,
  name,
  mine,
  mayApprove,
  mayPublish,
  children,
  onDecided,
}: {
  readonly workflowId: string;
  readonly revision: WorkflowRevision;
  /** The workflow, where the versions of several are listed. */
  readonly name?: string | undefined;
  readonly mine: boolean;
  readonly mayApprove: boolean;
  readonly mayPublish: boolean;
  /** What somebody who cannot decide is told or offered. */
  readonly children: ReactNode;
  /** The workflow after its approval; null when the version went back to whoever sent it. */
  readonly onDecided?: ((approved: WorkflowDocument | null) => void) | undefined;
}) {
  const toast = useToast();
  const catalog = useAutomationCatalog();
  const appTitle = useModuleTitle();
  const [asking, setAsking] = useState<keyof typeof QUESTIONS | null>(null);
  const [sendingBack, setSendingBack] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);
  const allowed = mine ? mayPublish : mayApprove;
  useEffect(() => {
    if (!allowed) {
      setAsking(null);
      setSendingBack(false);
    }
  }, [allowed]);
  const question = QUESTIONS[asking ?? 'approve'];
  const version = name ? `${revision.version} of ${name}` : revision.version;

  const decide = async (verdict: RevisionVerdict) => {
    if (submitting.current || !allowed || (verdict === 'withdraw') !== mine) return;
    submitting.current = true;
    setBusy(true);
    try {
      const approved = await decideWorkflowRevision(workflowId, revision.id, verdict, reason);
      toast.push(DONE[verdict](version, approved?.enabled === true), 'success');
      setAsking(null);
      invalidateErpResources(WORKFLOWS_KEY);
      invalidateErpResources(revisionsKey(workflowId));
      broadcastAutomationChange('workflow', workflowId);
      onDecided?.(approved);
    } catch (err) {
      toast.push(
        err instanceof ErpApiError && err.status === 403
          ? 'You cannot decide on this version. Whoever sent it cannot approve it, and the role of the person who does must allow it.'
          : refusalWords(err, FAILED[verdict](version), {
              catalog: catalog.data,
              appTitle,
            }),
        'error',
      );
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  return (
    <>
      {mine || !mayApprove ? (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          {mine && mayPublish && (
            <Btn
              variant="ghost"
              disabled={busy}
              aria-label={name ? `Take the version of ${name} back` : undefined}
              icon={<Undo2Icon aria-hidden="true" className="size-3.5" />}
              onClick={() => setAsking('withdraw')}
            >
              Take it back
            </Btn>
          )}
          {children}
        </div>
      ) : sendingBack ? (
        <form
          className="space-y-2"
          onSubmit={(event) => {
            event.preventDefault();
            void decide('reject');
          }}
        >
          <Field label="Why it goes back" hint="The person who sent it reads this.">
            <TextArea
              rows={3}
              autoFocus
              value={reason}
              onChange={(event) => setReason(event.target.value)}
            />
          </Field>
          <div className="flex flex-wrap items-center gap-2">
            <Btn type="submit" variant="danger" loading={busy}>
              Send it back
            </Btn>
            <Btn variant="quiet" disabled={busy} onClick={() => setSendingBack(false)}>
              Cancel
            </Btn>
          </div>
        </form>
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <Btn
            variant="good"
            disabled={busy}
            aria-label={name ? `Approve the version of ${name}` : undefined}
            icon={<CheckIcon aria-hidden="true" className="size-3.5" />}
            onClick={() => setAsking('approve')}
          >
            Approve
          </Btn>
          <Btn
            variant="ghost"
            disabled={busy}
            aria-label={name ? `Send the version of ${name} back` : undefined}
            icon={<Undo2Icon aria-hidden="true" className="size-3.5" />}
            onClick={() => setSendingBack(true)}
          >
            Send it back…
          </Btn>
        </div>
      )}
      <ConfirmDialog
        open={allowed && asking !== null && (asking === 'withdraw') === mine}
        {...question}
        title={question.title(version)}
        tone="primary"
        busy={busy}
        onConfirm={() => void decide(asking ?? 'approve')}
        onClose={() => setAsking(null)}
      />
    </>
  );
}
