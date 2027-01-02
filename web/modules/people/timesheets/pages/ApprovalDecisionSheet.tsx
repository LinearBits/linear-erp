import { Btn, chromeText, cn, Field, TextArea } from '@linearbits/sdk/ui';
import { countOf, formatQuantity } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { sumHours, type QueuedSheet } from '../lib/approvals';
import { hoursLabel } from '../lib/format';

export type PendingDecision =
  | { readonly kind: 'reject'; readonly sheet: QueuedSheet }
  | { readonly kind: 'bulk'; readonly sheets: readonly QueuedSheet[] };

/** Confirms sending one timesheet back (with a reason) or approving a batch. */
export function ApprovalDecisionSheet({
  pending,
  allowed = true,
  excluded,
  onExclude,
  reason,
  onReasonChange,
  busy,
  error,
  hours,
  nameOf,
  onCancel,
  onConfirm,
}: {
  readonly pending: PendingDecision | null;
  readonly allowed?: boolean;
  readonly excluded?: ReadonlySet<string>;
  readonly onExclude?: (id: string) => void;
  readonly reason: string;
  readonly onReasonChange: (reason: string) => void;
  readonly busy: boolean;
  readonly error: string | null;
  /** Hours per timesheet; null while they cannot be read. */
  readonly hours: ReadonlyMap<string, number> | null;
  readonly nameOf: (employeeId: string) => string;
  readonly onCancel: () => void;
  readonly onConfirm: () => void;
}) {
  const rejecting = pending?.kind === 'reject';
  const selected =
    pending?.kind === 'bulk' ? pending.sheets.filter((sheet) => !excluded?.has(sheet.id)) : [];
  const bulkHours = pending?.kind === 'bulk' && hours ? sumHours(selected, hours) : null;
  return (
    <Sheet
      open={pending !== null}
      onClose={onCancel}
      dirty={rejecting && reason.trim() !== ''}
      busy={busy}
      title={pending?.kind === 'bulk' ? 'Approve these timesheets?' : 'Send the timesheet back?'}
      subtitle={
        pending?.kind === 'reject'
          ? nameOf(pending.sheet.employeeId)
          : pending
            ? countOf(selected.length, 'timesheet')
            : undefined
      }
      footer={
        <>
          <SheetCancel />
          <Btn
            variant={rejecting ? 'danger' : 'primary'}
            disabled={!allowed || (rejecting ? !reason.trim() : !selected.length)}
            loading={busy}
            onClick={onConfirm}
          >
            {busy
              ? 'Working…'
              : rejecting
                ? 'Send back'
                : excluded?.size
                  ? 'Approve selected'
                  : 'Approve all'}
          </Btn>
        </>
      }
    >
      <ErpStack tight>
        {!allowed && (
          <ErpFormError>
            The queue changed or could not refresh. Review it again before deciding.
          </ErpFormError>
        )}
        {error && (
          <ErpFormError>
            <span className="whitespace-pre-line">{error}</span>
          </ErpFormError>
        )}
        {pending?.kind === 'reject' ? (
          <>
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              The timesheet returns to its employee, who can correct and resubmit it.
            </p>
            <Field label="Reason (the employee sees this)" required>
              <TextArea
                placeholder="Tuesday has no end time. Please add it and send it again."
                value={reason}
                rows={3}
                required
                autoFocus
                disabled={busy}
                onChange={(event) => onReasonChange(event.target.value)}
              />
            </Field>
          </>
        ) : pending?.kind === 'bulk' ? (
          <>
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              {`Approves ${countOf(selected.length, 'timesheet')}${bulkHours === null ? '' : ` totalling ${formatQuantity(bulkHours)} ${plural(bulkHours, 'hour')}`}. Hourly staff are paid these hours in the next payroll run.`}
            </p>
            <ul
              aria-label="Timesheets to approve"
              className={cn(
                chromeText.xs,
                'flex max-h-64 flex-col divide-y divide-edge overflow-y-auto rounded-[var(--radius)] border border-edge',
              )}
            >
              {pending.sheets.map((s) => (
                <li
                  key={s.id}
                  className="flex items-center justify-between gap-2 px-2 py-1 text-ink2"
                >
                  <label className="flex min-w-0 items-center gap-2">
                    {onExclude && (
                      <input
                        type="checkbox"
                        className="erp-check accent-[var(--eh)]"
                        checked={!excluded?.has(s.id)}
                        disabled={busy}
                        onChange={() => onExclude(s.id)}
                      />
                    )}
                    <span className="truncate">
                      {nameOf(s.employeeId)}
                      {s.name ? ` · ${s.name}` : ''}
                    </span>
                  </label>
                  <span className="erp-num shrink-0">
                    {hours ? hoursLabel(hours.get(s.id) ?? 0) : '—'}
                  </span>
                </li>
              ))}
            </ul>
          </>
        ) : null}
      </ErpStack>
    </Sheet>
  );
}
