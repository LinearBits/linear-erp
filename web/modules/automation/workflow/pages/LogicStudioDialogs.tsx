import { ConfirmDialog } from '@erp/components/Sheet';
import type { WorkflowRevision } from '../lib/workflowApi';
import type { RuleActions } from './useLogicStudioActions';

/** An earlier version to write on from, or to have decide again. */
export type VersionChoice =
  | { readonly to: 'edit'; readonly revision: WorkflowRevision }
  | { readonly to: 'use'; readonly revision: WorkflowRevision };

/** Asks before an earlier version takes the place of what is written, or of what decides. */
export function LogicStudioDialogs({
  choice,
  replaces,
  needsApproval,
  actions,
  onClose,
}: {
  readonly choice: VersionChoice | null;
  /** Something is written that the version takes the place of. */
  readonly replaces: boolean;
  readonly needsApproval: boolean;
  readonly actions: RuleActions;
  readonly onClose: () => void;
}) {
  const version = choice?.revision.version ?? '';
  const editing = choice?.to === 'edit';
  const confirm = async () => {
    if (!choice) return;
    const done =
      choice.to === 'edit'
        ? await actions.restoreRevision(choice.revision)
        : await actions.requestLiveRestore(choice.revision, needsApproval);
    if (done) onClose();
  };
  return editing ? (
    <ConfirmDialog
      open
      title={`Write on from version ${version}?`}
      body={`${
        replaces ? 'It takes the place of what you wrote for this rule, saved or not. ' : ''
      }Nothing decides differently until you publish it.`}
      confirmLabel="Write on from it"
      busyLabel="Opening it…"
      tone={replaces ? 'danger' : 'primary'}
      busy={actions.busy}
      onConfirm={() => void confirm()}
      onClose={onClose}
    />
  ) : (
    <ConfirmDialog
      open={choice !== null}
      title={`Put version ${version} back into use?`}
      body={
        needsApproval
          ? 'It is sent for approval, and decides once somebody else approves it. What you wrote since is kept as a draft.'
          : 'It decides from now on, in place of the version in use. What you wrote since is kept as a draft.'
      }
      confirmLabel={needsApproval ? 'Send for approval' : 'Put it back'}
      busyLabel={needsApproval ? 'Sending…' : 'Putting it back…'}
      tone="primary"
      busy={actions.busy}
      onConfirm={() => void confirm()}
      onClose={onClose}
    />
  );
}
