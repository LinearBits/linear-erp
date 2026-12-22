import { useState, type FormEvent } from 'react';
import { Btn, Field, TextInput } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { isCustomRule } from '../lib/logicCatalog';
import type { DecisionTableRow } from '../lib/logicStudio';
import type { WorkflowRevision } from '../lib/workflowApi';
import { WhereUsedPanel } from '@erp/components/WhereUsedPanel';

/**
 * Confirmation dialogs owned by Logic Studio, including optional change summary
 * on publish, live rollback confirmation, and custom-table delete warning.
 */
export function LogicStudioDialogs({
  ruleKey,
  busy,
  pendingRestore,
  pendingLiveRestore,
  pendingDelete,
  publishOpen,
  onConfirmRestore,
  onCloseRestore,
  onConfirmLiveRestore,
  onCloseLiveRestore,
  onConfirmDelete,
  onCloseDelete,
  onConfirmPublish,
  onClosePublish,
}: {
  readonly ruleKey: string;
  readonly busy: boolean;
  readonly pendingRestore: WorkflowRevision | null;
  readonly pendingLiveRestore: WorkflowRevision | null;
  readonly pendingDelete: DecisionTableRow | null;
  readonly publishOpen: boolean;
  readonly onConfirmRestore: (revision: WorkflowRevision) => void;
  readonly onCloseRestore: () => void;
  readonly onConfirmLiveRestore: (revision: WorkflowRevision) => void;
  readonly onCloseLiveRestore: () => void;
  readonly onConfirmDelete: (table: DecisionTableRow) => void;
  readonly onCloseDelete: () => void;
  readonly onConfirmPublish: (summary: string) => void;
  readonly onClosePublish: () => void;
}) {
  const [summary, setSummary] = useState('');
  const deleteBody = isCustomRule(ruleKey)
    ? 'The draft table is deleted. If this custom rule already has a published revision, that revision remains live until retired or replaced.'
    : "It is removed from this business rule's saved decision tables.";

  const closePublish = () => {
    setSummary('');
    onClosePublish();
  };

  const handlePublish = (e: FormEvent) => {
    e.preventDefault();
    onConfirmPublish(summary);
    setSummary('');
  };

  return (
    <>
      <Sheet
        open={publishOpen}
        onClose={closePublish}
        title={`Publish ${ruleKey}?`}
        subtitle="Validates and publishes the current draft (or submits it for approval when review is required)."
      >
        <form onSubmit={handlePublish}>
          <ErpStack>
            <Field label="Change summary (optional)" dense>
              <TextInput
                value={summary}
                placeholder="e.g. Raise holiday return window to 45 days"
                onChange={(e) => setSummary(e.target.value)}
              />
            </Field>
            {ruleKey && (
              <WhereUsedPanel
                kind="rule"
                id={ruleKey}
                title="Live impact (workflows & modules)"
                compact
              />
            )}
            <div className="flex justify-end gap-2">
              <Btn variant="ghost" disabled={busy} onClick={closePublish}>
                Cancel
              </Btn>
              <Btn type="submit" variant="primary" loading={busy}>
                Publish rule
              </Btn>
            </div>
          </ErpStack>
        </form>
      </Sheet>
      <ConfirmDialog
        open={pendingRestore !== null}
        title={`Restore v${pendingRestore?.version ?? ''} into the draft?`}
        body="The rule's current draft is replaced by this revision. Publish afterwards to make it live."
        confirmLabel="Restore to draft"
        busy={busy}
        onConfirm={() => pendingRestore && onConfirmRestore(pendingRestore)}
        onClose={onCloseRestore}
      />
      <ConfirmDialog
        open={pendingLiveRestore !== null}
        title={`Request live rollback to v${pendingLiveRestore?.version ?? ''}?`}
        body="Submits a request to restore this revision as the live production rule (taking effect immediately or after reviewer approval)."
        confirmLabel="Restore live"
        busy={busy}
        onConfirm={() => pendingLiveRestore && onConfirmLiveRestore(pendingLiveRestore)}
        onClose={onCloseLiveRestore}
      />
      <ConfirmDialog
        open={pendingDelete !== null}
        title={`Delete ${pendingDelete?.name || 'this decision table'}?`}
        body={deleteBody}
        confirmLabel="Delete table"
        busy={busy}
        onConfirm={() => pendingDelete && onConfirmDelete(pendingDelete)}
        onClose={onCloseDelete}
      />
    </>
  );
}
