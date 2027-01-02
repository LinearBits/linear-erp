import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { useErpCompanyId, useErpRole } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import {
  ChangeDiffList,
  ReviewSubmitDialog,
  type ReviewDiffItem,
} from '@erp/components/ReviewSubmitDialog';
import { Sheet } from '@erp/components/Sheet';
import { ToneDot } from '@erp/components/ToneDot';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { canGrantRole } from '../lib/roles';
import {
  ASSIGNMENT_STATES,
  assignmentRoleLabel,
  gridRoleKey,
  assignmentState,
  branchCount,
  personLabel,
  personPath,
  type AssignmentRow,
} from '../lib/assignments';
import { refreshAssignments, updateAssignments } from '../lib/assignmentActions';
import { dayOf, endOfDay, errorText } from '../lib/format';
import { missingBranches, roleGrant, sameList, useRoleChoices } from '../lib/roleChoices';
import { DetailList } from '../components/DetailList';
import { PairWarning } from '../components/PairWarning';
import { BranchesField } from '../components/RoleChecklist';
import { When } from '../components/When';

export type PendingAssignment =
  | { readonly kind: 'revoke'; readonly row: AssignmentRow }
  | { readonly kind: 'off'; readonly row: AssignmentRow };

type Running = 'save' | 'approve' | 'reject' | 'resume';

/**
 * Changes, approves, pauses or removes one (possibly merged) assignment.
 * Mounted per row (`key`), so its fields start from that row.
 */
export function EditAssignmentSheet({
  row,
  onClose,
  onAsk,
}: {
  readonly row: AssignmentRow;
  readonly onClose: () => void;
  readonly onAsk: (pending: PendingAssignment) => void;
}) {
  const toast = useToast();
  const callerRole = useErpRole();
  const companyId = useErpCompanyId();
  const choices = useRoleChoices(true, callerRole);
  const heldKey = gridRoleKey(row);
  const [role, setRole] = useState(heldKey);
  const [branches, setBranches] = useState(row.warehouseIds);
  const [ends, setEnds] = useState(() => dayOf(row.expiresAt));
  const [running, setRunning] = useState<Running | null>(null);
  const [reviewOpen, setReviewOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const busy = running !== null;
  const originalEnds = dayOf(row.expiresAt);
  const branchesChanged = !sameList(branches, row.warehouseIds);
  const dirty = role !== heldKey || ends !== originalEnds || branchesChanged;
  const { guard, prompt } = useUnsavedChanges(dirty);
  const close = () => guard(onClose);

  const state = assignmentState(row, new Date());
  const mayChangeRole = canGrantRole(callerRole, row.roleType);
  const nextRole = mayChangeRole && role !== heldKey ? choices.find(role) : undefined;

  const diffRows = useMemo<readonly ReviewDiffItem[]>(() => {
    const out: ReviewDiffItem[] = [];
    if (nextRole) {
      out.push({
        id: 'role',
        type: 'update',
        label: 'Role',
        before: assignmentRoleLabel(row),
        after: nextRole.label,
      });
    }
    if (ends !== originalEnds) {
      out.push({
        id: 'ends',
        type: !originalEnds ? 'add' : !ends ? 'remove' : 'update',
        label: 'Ends on',
        before: originalEnds || 'No expiry',
        after: ends || 'No expiry',
      });
    }
    if (branchesChanged) {
      out.push({
        id: 'branches',
        type: 'update',
        label: 'Branches',
        before: branchCount(row.warehouseIds.length) || 'Every branch',
        after: branchCount(branches.length) || 'Every branch',
      });
    }
    return out;
  }, [nextRole, row, ends, originalEnds, branches, branchesChanged]);

  const run = async (which: Running, patch: Record<string, unknown>, done: string) => {
    setRunning(which);
    setError(null);
    try {
      await updateAssignments(row.ids, patch);
      setReviewOpen(false);
      toast.push(done, 'success');
      onClose();
    } catch (err) {
      setError(errorText(err, 'Could not save.'));
      if (which === 'save') setReviewOpen(false);
    } finally {
      refreshAssignments();
      setRunning(null);
    }
  };

  const commitSave = () => {
    const patch: Record<string, unknown> = {};
    if (nextRole) Object.assign(patch, { role_id: '', ...roleGrant(nextRole) });
    if (branchesChanged) patch['warehouse_ids'] = branches;
    if (ends !== originalEnds) patch['expires_at'] = ends ? endOfDay(ends) : '';
    if (Object.keys(patch).length === 0) {
      onClose();
      return;
    }
    void run('save', patch, `${personLabel(row)}’s role is saved`);
  };

  const save = () => {
    if (diffRows.length === 0) {
      onClose();
      return;
    }
    const missing = missingBranches([choices.find(role)], branches);
    setError(missing);
    if (!missing) setReviewOpen(true);
  };

  return (
    <Sheet
      size="lg"
      open
      onClose={busy ? () => undefined : close}
      title={personLabel(row)}
      subtitle={`${assignmentRoleLabel(row)}${row.companyName ? ` · ${row.companyName}` : ''}`}
      footer={
        <>
          <Btn variant="danger" disabled={busy} onClick={() => onAsk({ kind: 'revoke', row })}>
            Remove
          </Btn>
          <span className="flex-1" />
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn
            variant="primary"
            disabled={busy && running !== 'save'}
            loading={running === 'save'}
            onClick={save}
          >
            Save
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}
        <p className={cn(chromeText.sm, 'flex items-center gap-2 text-ink2')}>
          <ToneDot tone={ASSIGNMENT_STATES[state].tone} />
          {ASSIGNMENT_STATES[state].label}
          {row.effective ? ' · grants access now' : ' · does not grant access now'}
        </p>
        {state === 'pending' && (
          <div className="flex flex-wrap gap-2">
            <Btn
              variant="primary"
              size="sm"
              disabled={busy && running !== 'approve'}
              loading={running === 'approve'}
              onClick={() =>
                void run(
                  'approve',
                  { status: 'active', is_active: true },
                  `${personLabel(row)} is approved`,
                )
              }
            >
              Approve
            </Btn>
            <Btn
              variant="danger"
              size="sm"
              disabled={busy && running !== 'reject'}
              loading={running === 'reject'}
              onClick={() =>
                void run('reject', { status: 'rejected' }, 'The request is turned down')
              }
            >
              Turn down
            </Btn>
          </div>
        )}
        {(state === 'inactive' || state === 'active' || state === 'scheduled') && (
          <div>
            {row.isActive ? (
              <Btn
                variant="ghost"
                size="sm"
                disabled={busy}
                onClick={() => onAsk({ kind: 'off', row })}
              >
                Turn off for now
              </Btn>
            ) : (
              <Btn
                variant="ghost"
                size="sm"
                disabled={busy && running !== 'resume'}
                loading={running === 'resume'}
                onClick={() =>
                  void run('resume', { status: 'active', is_active: true }, 'The role is on again')
                }
              >
                Turn back on
              </Btn>
            )}
          </div>
        )}
        <Field
          label="Role"
          hint={
            mayChangeRole
              ? (choices.find(role)?.hint ?? 'Roles below your own.')
              : 'Your role cannot change this one.'
          }
        >
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={role}
            disabled={!mayChangeRole || busy}
            onChange={(e) => setRole(e.target.value)}
          >
            {!choices.find(heldKey) && <option value={heldKey}>{assignmentRoleLabel(row)}</option>}
            <optgroup label="Built-in roles">
              {choices.builtIn.map((r) => (
                <option key={r.key} value={r.key}>
                  {r.label}
                </option>
              ))}
            </optgroup>
            {choices.custom.length > 0 && (
              <optgroup label="Custom roles">
                {choices.custom.map((r) => (
                  <option key={r.key} value={r.key}>
                    {r.label}
                  </option>
                ))}
              </optgroup>
            )}
          </select>
        </Field>
        <PairWarning
          who="They"
          question={
            nextRole && row.userId && (!row.companyId || row.companyId === companyId)
              ? {
                  user_id: row.userId,
                  except_assignment_ids: row.ids,
                  roles: [roleGrant(nextRole)],
                }
              : null
          }
        />
        {row.companyId && (
          <BranchesField
            picked={branches}
            needed={choices.find(role)?.needsBranches ?? false}
            disabled={busy || !mayChangeRole}
            onChange={setBranches}
          />
        )}
        <Field label="Ends on" hint="Leave empty for a role that does not end.">
          <TextInput
            type="date"
            value={ends}
            disabled={busy}
            onChange={(e) => setEnds(e.target.value)}
          />
        </Field>
        {diffRows.length > 0 && (
          <div className="flex flex-col gap-1">
            <p className={cn(chromeText.xs, 'font-semibold tracking-wide text-ink3 uppercase')}>
              Pending changes
            </p>
            <ChangeDiffList rows={diffRows} />
          </div>
        )}
        <DetailList
          items={[
            { label: 'Email', value: row.email },
            { label: 'Starts', value: <When value={row.validFrom} /> },
            row.note ? { label: 'Note', value: row.note } : null,
            row.ids.length > 1
              ? {
                  label: 'Records',
                  value: `${formatCount(row.ids.length)} merged; changes apply to all`,
                }
              : null,
          ]}
        />
        {row.userId && (
          <Link
            to={personPath(row.userId)}
            className={cn(chromeText.sm, focusRing, 'self-start text-[var(--eh-ink)] underline')}
          >
            Everything about {personLabel(row)}
          </Link>
        )}
      </div>
      {prompt}
      <ReviewSubmitDialog
        open={reviewOpen}
        onClose={() => setReviewOpen(false)}
        title={`Review changes for ${personLabel(row)}`}
        description="Confirm these access changes before applying them."
        rows={diffRows}
        isSubmitting={running === 'save'}
        confirmLabel="Apply access changes"
        onConfirm={commitSave}
      />
    </Sheet>
  );
}
