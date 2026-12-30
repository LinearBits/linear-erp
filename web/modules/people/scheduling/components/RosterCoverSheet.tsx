import { useRef, useState } from 'react';
import { UserRoundSearchIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { callErpFunction, getEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSwitch } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import {
  CANDIDATE_STATE,
  candidateNote,
  candidateState,
  matchesShift,
  shiftStartLabel,
  type CoverCandidate,
  type ShiftCover,
} from '../lib/roster';

export function RosterCoverSheet({
  coverFor,
  coverHolder,
  scheduleId,
  rules,
  keyPrefix,
  mayAssign,
  onClose,
}: {
  readonly coverFor: string;
  readonly coverHolder: string;
  readonly scheduleId: string;
  readonly rules: Readonly<Record<string, number>>;
  readonly keyPrefix: string;
  readonly mayAssign: boolean;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const [assigning, setAssigning] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [eligibleOnly, setEligibleOnly] = useState(false);
  const inFlight = useRef(false);
  const request = { shift_id: coverFor, rules, limit: 100 };
  const cover = useReviewResource(keyPrefix, (signal) =>
    callErpFunction<ShiftCover>('findShiftCover', request, signal),
  );
  const readError = cover.lastError ?? cover.error;
  const ranking = cover.loading || readError ? undefined : cover.data;
  const assign = async (candidate: CoverCandidate) => {
    if (!ranking || !mayAssign || !candidate.eligible || inFlight.current) return;
    inFlight.current = true;
    setAssigning(candidate.employee_id);
    setError(null);
    try {
      const shift = await getEntity('Shift', coverFor);
      if (!matchesShift(shift, ranking, scheduleId, coverHolder)) {
        invalidateErpResources('entity:Shift');
        throw new Error(
          'Someone else has moved this shift since the check. Check the roster again.',
        );
      }
      const updated = await callErpFunction<ShiftCover>('findShiftCover', request);
      if (
        !matchesShift(shift, updated, scheduleId, coverHolder) ||
        !updated.candidates.some((c) => c.employee_id === candidate.employee_id && c.eligible)
      ) {
        cover.reload();
        throw new Error('Cover has changed. Check the new ranking before assigning.');
      }
      if (typeof shift.updated_at !== 'string' || !shift.updated_at) {
        throw new Error('The shift has no update time. Refresh the roster before assigning.');
      }
      await updateEntity(
        'Shift',
        coverFor,
        { employee_id: candidate.employee_id },
        shift.updated_at,
      );
      invalidateErpResources('entity:Shift');
      toast.push(`Shift handed to ${candidate.name || 'the employee'}`, 'success');
      onClose();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'The shift was not reassigned.');
    } finally {
      inFlight.current = false;
      setAssigning(null);
    }
  };

  const candidateColumns: readonly DataTableColumn<CoverCandidate>[] = [
    {
      key: 'name',
      header: 'Employee',
      render: (c) => (
        <span className="text-ink">
          {c.name || c.employee_id}
          {c.job_title && <span className="text-ink3"> · {c.job_title}</span>}
          {c.same_role_shifts > 0 && (
            <span className={cn(chromeText.xs, 'block text-ink3')}>
              {c.same_role_shifts} {c.same_role_shifts === 1 ? 'shift' : 'shifts'} in this role
            </span>
          )}
        </span>
      ),
    },
    {
      key: 'state',
      header: 'Status',
      render: (c) => {
        const state = CANDIDATE_STATE[candidateState(c)];
        return (
          <Chip tone={state.tone} icon={null}>
            {state.label}
          </Chip>
        );
      },
    },
    {
      key: 'note',
      header: 'Their week',
      render: (c) => <span className="whitespace-normal">{candidateNote(c)}</span>,
    },
    {
      key: 'assign',
      header: 'Assign',
      headerHidden: true,
      align: 'right',
      render: (c) =>
        mayAssign && c.eligible ? (
          <Btn
            variant="primary"
            size="xs"
            disabled={assigning !== null}
            onClick={() => void assign(c)}
          >
            {assigning === c.employee_id ? 'Assigning…' : 'Assign'}
          </Btn>
        ) : null,
    },
  ];

  return (
    <Sheet
      open
      onClose={
        assigning
          ? () => undefined
          : () => {
              setError(null);
              onClose();
            }
      }
      title="Find cover"
      subtitle={
        ranking
          ? [shiftStartLabel(ranking.shift_start), shiftStartLabel(ranking.shift_end), ranking.role]
              .filter(Boolean)
              .join(' · ')
          : undefined
      }
    >
      <div className="flex flex-col gap-3 p-4">
        {error && <ErpFormError>{error}</ErpFormError>}
        {readError && !cover.loading && (
          <LoadFailed title="Could not rank cover" error={readError} onRetry={cover.reload} />
        )}
        {cover.loading && (
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>Weighing everyone’s week…</p>
        )}
        {ranking && (
          <>
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
              {ranking.eligible === 0
                ? `None of the ${ranking.considered} employees can take it within the rules.`
                : `${ranking.eligible} of ${ranking.considered} employees can take it within the rules. The least loaded this week comes first.`}
              {ranking.leave_checked
                ? ''
                : ' Leave was not checked: your role cannot see leave requests.'}
            </p>
            <ErpSwitch
              label="Eligible candidates only"
              checked={eligibleOnly}
              onChange={setEligibleOnly}
            />
            {ranking.candidates.length < ranking.considered && (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                Showing the first {ranking.candidates.length} of {ranking.considered} employees.
              </p>
            )}
            <DataTable
              label="Cover candidates"
              columns={candidateColumns}
              rows={
                eligibleOnly ? ranking.candidates.filter((c) => c.eligible) : ranking.candidates
              }
              rowKey={(c) => c.employee_id}
              empty={{
                icon: <UserRoundSearchIcon />,
                title: eligibleOnly ? 'No eligible candidates' : 'No one else to ask',
              }}
            />
          </>
        )}
      </div>
    </Sheet>
  );
}
