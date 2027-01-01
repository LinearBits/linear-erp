import { useState, type FormEvent } from 'react';
import { Btn, Field, TextInput } from '@linearbits/sdk/ui';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import type { WorkflowRow } from '../lib/workflowList';

/** Fast inline rename modal without loading the full React Flow designer. */
export function WorkflowRenameSheet({
  workflow,
  busy,
  onRename,
  onClose,
}: {
  readonly workflow: WorkflowRow | null;
  readonly busy: boolean;
  readonly onRename: (row: WorkflowRow, nextName: string) => Promise<void>;
  readonly onClose: () => void;
}) {
  const [name, setName] = useState(workflow?.name ?? '');
  const trimmed = name.trim();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!workflow || !trimmed || trimmed === workflow.name) return;
    void onRename(workflow, trimmed);
  };
  return (
    <ErpDialog
      open={workflow !== null}
      onClose={onClose}
      size="small"
      title="Rename workflow"
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <ErpDialogCancel />
          <Btn
            size="sm"
            variant="primary"
            type="submit"
            form="rename-workflow-form"
            loading={busy}
            disabled={!trimmed || trimmed === workflow?.name}
          >
            Save name
          </Btn>
        </div>
      }
    >
      <form id="rename-workflow-form" onSubmit={submit}>
        <Field label="Workflow name" required error={!trimmed ? 'Enter a name.' : null}>
          <TextInput autoFocus value={name} onChange={(event) => setName(event.target.value)} />
        </Field>
      </form>
    </ErpDialog>
  );
}
