import { useState } from 'react';
import { HistoryIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, EmptyState, useToast } from '@linearbits/sdk/ui';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { useErpResource } from '@erp-platform/api/useErpResource';
import {
  errorMessage,
  isVersionConflict,
  listWorkflowRevisions,
  restoreWorkflowRevision,
  type WorkflowRevision,
} from '../lib/workflowApi';
import { ReadGate } from '../components/ReadGate';
import { RevisionList } from '../components/RevisionList';

/** The workflow's saved versions; restoring one puts it back in the draft and reloads the designer. */
export function RevisionsSheet({
  open,
  workflowId,
  version,
  editable,
  onClose,
  onRestored,
}: {
  readonly open: boolean;
  readonly workflowId: string;
  /** The updatedAt of the saved draft the restore replaces. */
  readonly version: string;
  readonly editable: boolean;
  readonly onClose: () => void;
  readonly onRestored: () => void;
}) {
  const toast = useToast();
  const [pending, setPending] = useState<WorkflowRevision | null>(null);
  const [restoring, setRestoring] = useState(false);
  const revisions = useErpResource(open ? `workflow:revisions:${workflowId}` : null, (signal) =>
    listWorkflowRevisions(workflowId, signal),
  );

  const restore = async (revision: WorkflowRevision) => {
    setRestoring(true);
    try {
      await restoreWorkflowRevision(workflowId, revision.id, version);
      toast.push('Revision restored — reloading designer', 'success');
      setPending(null);
      onClose();
      onRestored();
    } catch (err) {
      toast.push(
        isVersionConflict(err)
          ? 'Someone saved this workflow after you opened it. Reload it, then restore again.'
          : errorMessage(err, 'Could not restore this revision.'),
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
        title="Workflow revisions"
        subtitle="Audit saved versions and restore a previous revision into the draft"
      >
        <ReadGate read={revisions} ready={revisions.data !== undefined} what="the revisions">
          {!revisions.data || revisions.data.length === 0 ? (
            <EmptyState
              className="py-8"
              icon={<HistoryIcon />}
              title="No saved revisions recorded yet"
              hint="Each save keeps a version here that you can restore."
            />
          ) : (
            <RevisionList
              revisions={revisions.data}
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
          )}
        </ReadGate>
      </Sheet>
      <ConfirmDialog
        open={pending !== null}
        title={`Restore v${pending?.version ?? ''}?`}
        body="It replaces the draft and the designer reloads, so changes you have not saved are lost."
        confirmLabel="Restore revision"
        busy={restoring}
        onConfirm={() => pending && void restore(pending)}
        onClose={() => setPending(null)}
      />
    </>
  );
}
