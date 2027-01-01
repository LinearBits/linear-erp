import { useState } from 'react';
import { HistoryIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, EmptyState, useToast } from '@linearbits/sdk/ui';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { useReviewResource } from '@erp/components/useReviewResource';
import { humanize } from '@erp/kit/entity';
import { matchTerms } from '@erp/kit/termSearch';
import { useModuleTitle } from '@erp/components/registryContext';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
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
import { FilterSelect } from '../components/FilterSelect';
import { WorkflowChangeList } from '../components/WorkflowChangeList';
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
  const [query, setQuery] = useState('');
  const [status, setStatus] = useState('');
  const [comparedId, setComparedId] = useState('');
  const revisions = useReviewResource(open ? revisionsKey(workflowId) : null, (signal) =>
    listWorkflowRevisions(workflowId, signal),
  );
  const refreshError = revisions.lastError ?? revisions.error;
  const all = revisions.data?.filter((rev) => rev.id.trim()) ?? [];
  const waiting = all.find((rev) => rev.status === PENDING_STATUS);
  const others = all.filter((rev) => rev.status !== PENDING_STATUS);
  const published = others.find((rev) => rev.status === 'published');
  const matches = matchTerms(query);
  const visible = others.filter(
    (rev) =>
      (!status || rev.status === status) &&
      matches(
        rev.version,
        rev.summary,
        rev.submittedByName ?? '',
        rev.decidedByName ?? '',
        rev.rejectionReason ?? '',
      ),
  );
  const compared = visible.find((rev) => rev.id === comparedId);
  const resetFilters = () => {
    setQuery('');
    setStatus('');
    setComparedId('');
  };
  const mayApprove = editable && (can('workflowlogic:approve') || can('config_revision:approve'));

  const restore = async (revision: WorkflowRevision) => {
    if (restoring || refreshError || !editable || !others.some((rev) => rev.id === revision.id))
      return;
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
        size="lg"
        onClose={() => {
          resetFilters();
          onClose();
        }}
        title="Versions"
        subtitle="What was published, by whom, and what waits for approval"
      >
        <ReadGate read={revisions} ready={revisions.data !== undefined} what="the versions">
          <div className="flex flex-col gap-3">
            {refreshError && (
              <LoadFailed
                bare
                title="Could not refresh the versions"
                error={refreshError}
                onRetry={revisions.reload}
              />
            )}
            {revisions.data && all.length !== revisions.data.length && (
              <p role="alert">A version is missing its reference and cannot be opened.</p>
            )}
            {waiting && (
              <WaitingVersion
                workflowId={workflowId}
                revision={waiting}
                sentBy={waiting.submittedByName}
                mine={viewer.userId !== undefined && viewer.userId === waiting.submittedBy}
                runs={runs}
                mayApprove={mayApprove && !refreshError}
                mayPublish={mayPublish && !refreshError}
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
              <>
                <div className="flex flex-wrap gap-2">
                  <SearchField
                    label="Search versions"
                    placeholder="Version, author or change"
                    value={query}
                    onChange={setQuery}
                    onClear={() => setQuery('')}
                    className="min-w-48 flex-1"
                  />
                  <FilterSelect
                    label="Version status"
                    everything="All statuses"
                    current="This status"
                    value={status}
                    options={others.map(
                      (rev) =>
                        [
                          rev.status,
                          rev.status === 'superseded'
                            ? 'Replaced'
                            : rev.status === 'rejected'
                              ? 'Sent back or withdrawn'
                              : humanize(rev.status),
                        ] as const,
                    )}
                    onChange={setStatus}
                  />
                </div>
                {visible.length > 0 ? (
                  <RevisionList
                    revisions={visible}
                    className="rounded-[var(--radius)] border border-edge"
                    action={(rev) => (
                      <div className="flex flex-wrap gap-1">
                        {published && rev.id !== published.id && (
                          <Btn
                            variant="ghost"
                            size="xs"
                            aria-label={`Compare version ${rev.version}`}
                            aria-expanded={compared?.id === rev.id}
                            onClick={() => setComparedId(compared?.id === rev.id ? '' : rev.id)}
                          >
                            {compared?.id === rev.id ? 'Close comparison' : 'Compare'}
                          </Btn>
                        )}
                        {editable && (
                          <Btn
                            size="xs"
                            variant="ghost"
                            disabled={restoring || Boolean(refreshError)}
                            icon={<RotateCcwIcon aria-hidden="true" className="size-3" />}
                            onClick={() => setPending(rev)}
                          >
                            Restore
                          </Btn>
                        )}
                      </div>
                    )}
                  />
                ) : (
                  <NoMatches
                    bare
                    title="No matching versions"
                    hint="Try a different author, change or status."
                    clearLabel="Clear filters"
                    onClear={resetFilters}
                  />
                )}
                {published && compared && published.id !== compared.id && (
                  <section
                    aria-label={`Version ${compared.version} compared with version ${published.version}`}
                    className="flex flex-col gap-2"
                  >
                    <h3 className="font-medium">
                      Version {compared.version} compared with version {published.version}
                    </h3>
                    <WorkflowChangeList before={published.content} after={compared.content} />
                  </section>
                )}
              </>
            ) : (
              !waiting &&
              revisions.data?.length === 0 && (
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
        open={
          open && pending !== null && !refreshError && others.some((rev) => rev.id === pending.id)
        }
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
