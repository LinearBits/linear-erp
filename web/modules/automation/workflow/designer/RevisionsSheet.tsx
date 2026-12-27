import { useState } from 'react';
import { HistoryIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, EmptyState, useToast } from '@linearbits/sdk/ui';
import { useModuleTitle } from '@erp/components/registryContext';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { refusalWords } from '../lib/issueWords';
import {
  isVersionConflict,
  listWorkflowRevisions,
  PENDING_STATUS,
  restoreWorkflowRevision,
  revisionsKey,
  type WorkflowDocument,
  type WorkflowRevision,
} from '../lib/workflowApi';
import { ReadGate } from '../components/ReadGate';
import { RevisionList } from '../components/RevisionList';
import { WaitingVersion } from './WaitingVersion';

/**
 * The versions of the workflow: the one that waits for approval first, to be
 * approved, sent back or taken back, then the ones before it. Restoring one
 * puts it in the draft and reloads the designer.
 */
export function RevisionsSheet({
  open,
  workflowId,
  version,
  editable,
  mayPublish,
  runs,
  onClose,
  onReplaced,
  onApproved,
  onSentBack,
}: {
  readonly open: boolean;
  readonly workflowId: string;
  /** The updatedAt of the saved draft the restore replaces. */
  readonly version: string;
  readonly editable: boolean;
  readonly mayPublish: boolean;
  /** What of the workflow runs now, in words. */
  readonly runs: string;
  readonly onClose: () => void;
  /** The draft on the server is another one now. */
  readonly onReplaced: () => void;
  /** The version that waited is the one that runs now. */
  readonly onApproved: (stored: WorkflowDocument) => void;
  readonly onSentBack: () => void;
}) {
  const toast = useToast();
  const catalog = useAutomationCatalog();
  const appTitle = useModuleTitle();
  const can = useErpCan();
  const viewer = useErpViewer();
  const [pending, setPending] = useState<WorkflowRevision | null>(null);
  const [restoring, setRestoring] = useState(false);
  const revisions = useErpResource(open ? revisionsKey(workflowId) : null, (signal) =>
    listWorkflowRevisions(workflowId, signal),
  );
  const waiting = revisions.data?.find((rev) => rev.status === PENDING_STATUS);
  const others = revisions.data?.filter((rev) => rev !== waiting) ?? [];
  const mayApprove = editable && (can('workflowlogic:approve') || can('config_revision:approve'));

  const restore = async (revision: WorkflowRevision) => {
    setRestoring(true);
    try {
      await restoreWorkflowRevision(workflowId, revision.id, version);
      toast.push(`Version ${revision.version} is in the draft. Publish it to run it.`, 'success');
      setPending(null);
      onClose();
      onReplaced();
    } catch (err) {
      toast.push(
        isVersionConflict(err)
          ? 'Someone saved this workflow after you opened it. Reload it, then restore again.'
          : refusalWords(err, 'Could not restore this version.', {
              catalog: catalog.data,
              appTitle,
            }),
        'error',
      );
    } finally {
      setRestoring(false);
    }
  };

  return (
    <>
      <Sheet
        open={open}
        onClose={onClose}
        title="Versions"
        subtitle="What was published, by whom, and what waits for approval"
      >
        <ReadGate read={revisions} ready={revisions.data !== undefined} what="the versions">
          <div className="flex flex-col gap-3">
            {waiting && (
              <WaitingVersion
                workflowId={workflowId}
                revision={waiting}
                sentBy={waiting.submittedByName}
                mine={viewer.userId !== undefined && viewer.userId === waiting.submittedBy}
                runs={runs}
                mayApprove={mayApprove}
                mayPublish={mayPublish}
                onDecided={(approved) => {
                  revisions.reload();
                  if (!approved) onSentBack();
                  else {
                    onClose();
                    onApproved(approved);
                  }
                }}
              />
            )}
            {others.length > 0 ? (
              <RevisionList
                revisions={others}
                className="rounded-[var(--radius)] border border-edge"
                action={
                  editable
                    ? (rev) => (
                        <Btn
                          size="xs"
                          variant="ghost"
                          disabled={restoring}
                          icon={<RotateCcwIcon aria-hidden="true" className="size-3" />}
                          onClick={() => setPending(rev)}
                        >
                          Restore
                        </Btn>
                      )
                    : undefined
                }
              />
            ) : (
              !waiting && (
                <EmptyState
                  className="py-8"
                  icon={<HistoryIcon />}
                  title="No version yet"
                  hint="Publishing keeps a version here that you can come back to."
                />
              )
            )}
          </div>
        </ReadGate>
      </Sheet>
      <ConfirmDialog
        open={pending !== null}
        title={`Restore version ${pending?.version ?? ''}?`}
        body="It replaces the draft and the designer reloads, so changes you have not saved are lost. What runs stays as it is until you publish."
        confirmLabel="Restore version"
        busy={restoring}
        onConfirm={() => pending && void restore(pending)}
        onClose={() => setPending(null)}
      />
    </>
  );
}
