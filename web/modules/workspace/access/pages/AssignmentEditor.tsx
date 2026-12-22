import { useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { ConfirmDialog } from '@erp/components/Sheet';
import { assignmentRoleLabel, personLabel, type AssignmentRow } from '../lib/assignments';
import { refreshAssignments, updateAssignments } from '../lib/assignmentActions';
import { errorText } from '../lib/format';
import { EditAssignmentSheet, type PendingAssignment } from './EditAssignmentSheet';

/**
 * Changes one role somebody holds, and asks before turning it off or taking it
 * away (`revokeUserRoles`, kept for audit). `onRemoved` runs while the row is
 * still on screen, so the page can say where focus goes.
 */
export function AssignmentEditor({
  row,
  onClose,
  onRemoved,
}: {
  readonly row: AssignmentRow | null;
  readonly onClose: () => void;
  readonly onRemoved?: (() => void) | undefined;
}) {
  const toast = useToast();
  const [pending, setPending] = useState<PendingAssignment | null>(null);
  const [busy, setBusy] = useState(false);

  const confirm = async () => {
    if (!pending) return;
    setBusy(true);
    try {
      if (pending.kind === 'revoke') {
        await callErpFunction('revokeUserRoles', { assignment_ids: pending.row.ids });
        toast.push(
          `${personLabel(pending.row)} no longer has ${assignmentRoleLabel(pending.row)}`,
          'success',
        );
      } else {
        await updateAssignments(pending.row.ids, { is_active: false });
        toast.push(
          `${assignmentRoleLabel(pending.row)} is off for ${personLabel(pending.row)}`,
          'success',
        );
      }
      onRemoved?.();
      setPending(null);
      onClose();
    } catch (err) {
      toast.push(errorText(err, 'Could not save.'), 'error');
    } finally {
      refreshAssignments();
      setBusy(false);
    }
  };

  return (
    <>
      {row && <EditAssignmentSheet key={row.key} row={row} onClose={onClose} onAsk={setPending} />}
      <ConfirmDialog
        open={pending !== null}
        title={pending?.kind === 'revoke' ? 'Remove this role?' : 'Turn this role off?'}
        body={
          pending
            ? pending.kind === 'revoke'
              ? `${personLabel(pending.row)} loses ${assignmentRoleLabel(pending.row)} at once and keeps their other roles. The record stays in the audit trail.`
              : `${personLabel(pending.row)} loses ${assignmentRoleLabel(pending.row)} until it is turned back on.`
            : ''
        }
        confirmLabel={pending?.kind === 'revoke' ? 'Remove' : 'Turn off'}
        busy={busy}
        onConfirm={() => void confirm()}
        onClose={() => setPending(null)}
      />
    </>
  );
}
