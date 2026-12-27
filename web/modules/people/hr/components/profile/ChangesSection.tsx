import { useMemo, useState } from 'react';
import { CalendarClockIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { changedFields, employeeChanges, type EmployeeChange } from '../../lib/employeeChanges';
import { errorText } from '../../lib/errors';
import { text } from '../../lib/raw';
import { dayText } from '../format';
import { ChangeJobSheet, ChangePaySheet } from './EmployeeChangeSheets';

const STATUS: Readonly<Record<EmployeeChange['status'], ErpFieldOption>> = {
  scheduled: { value: 'scheduled', label: 'Planned', tone: 'accent' },
  applied: { value: 'applied', label: 'In effect', tone: 'good' },
  cancelled: { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
};
const SHOWN = 6;

/** The profile's pay and job history: planned changes, past ones, and how to make one. */
export function ChangesSection({
  record,
  name,
  currency,
  canChange,
}: {
  readonly record: ErpRecord;
  readonly name: string;
  readonly currency: string | undefined;
  /** Their employment has not ended. */
  readonly canChange: boolean;
}) {
  const can = useErpCan();
  const toast = useToast();
  const id = text(record['id']);
  const read = useErpResource(`fn:getEmployeeChanges:${id}`, async (signal) =>
    employeeChanges(await callErpFunction('getEmployeeChanges', { employee_id: id }, signal)),
  );
  const [sheet, setSheet] = useState<'pay' | 'job' | null>(null);
  const [all, setAll] = useState(false);
  const [cancelling, setCancelling] = useState<EmployeeChange | null>(null);
  const [busy, setBusy] = useState(false);
  const changes = useMemo(() => read.data?.changes ?? [], [read.data]);
  const money = (value: number) => formatMoney(value, currency);
  const done = () => {
    invalidateErpResources('entity:Employee', `fn:getEmployeeChanges:${id}`);
  };
  const editsPay = can('employeecompensation:edit');
  const mayPay = editsPay && !read.data?.ownPay;
  const mayJob = can('employees:edit');

  const cancel = async (change: EmployeeChange) => {
    setBusy(true);
    try {
      await callErpFunction('cancelEmployeeChange', { id: change.id, employee_id: id });
      toast.push('The planned change is cancelled.', 'success');
      setCancelling(null);
    } catch (err) {
      toast.push(errorText(err, 'Could not cancel the change.'), 'error');
    } finally {
      setBusy(false);
      done();
    }
  };

  return (
    <ErpSection
      title="Pay and job history"
      icon={CalendarClockIcon}
      description={
        editsPay && read.data?.ownPay
          ? 'Changes with the day they take effect, planned ones first. Somebody else changes your own pay.'
          : 'Changes with the day they take effect, planned ones first.'
      }
      padded
      bodyClassName="flex flex-col gap-2"
      actions={
        canChange && (mayPay || mayJob) ? (
          <>
            {mayJob && (
              <Btn size="xs" variant="quiet" onClick={() => setSheet('job')}>
                Change job
              </Btn>
            )}
            {mayPay && (
              <Btn size="xs" variant="quiet" onClick={() => setSheet('pay')}>
                Change pay
              </Btn>
            )}
          </>
        ) : undefined
      }
    >
      {!read.data && !read.error ? (
        <div role="status" aria-label="Loading the pay and job history">
          <Skeleton className="h-12 w-full" />
        </div>
      ) : !read.data ? (
        <LoadFailed
          bare
          title="Could not load the pay and job history."
          error={read.error ?? ''}
          onRetry={read.reload}
        />
      ) : changes.length === 0 ? (
        <EmptyState
          className="py-4"
          icon={<CalendarClockIcon />}
          title="No changes yet"
          hint="Raises, promotions and moves made here take effect on the day you choose."
        />
      ) : (
        <ul className="flex flex-col divide-y divide-edge">
          {(all ? changes : changes.slice(0, SHOWN)).map((change) => {
            const fields = changedFields(change, read.data?.names ?? {}, money);
            const what = change.kind === 'pay' ? 'Pay' : 'Job';
            return (
              <li key={change.id} className="flex flex-wrap items-start gap-2 py-1.5">
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block text-ink')}>
                    {change.correction
                      ? `${what} corrected on ${dayText(change.from)}`
                      : `${what} from ${dayText(change.from)}`}
                  </span>
                  {fields.map((f) => (
                    <span key={f.field} className={cn(chromeText.xs, 'block text-ink2')}>
                      {f.before === undefined
                        ? `${f.label}: ${f.after}`
                        : `${f.label}: ${f.before} to ${f.after}`}
                    </span>
                  ))}
                  {(change.reason || change.by) && (
                    <span className={cn(chromeText.xs, 'block text-ink3 [overflow-wrap:anywhere]')}>
                      {[change.reason, change.by && `by ${change.by}`].filter(Boolean).join(' · ')}
                    </span>
                  )}
                  {change.problem && (
                    <span className={cn(chromeText.xs, 'block text-warn')}>{change.problem}</span>
                  )}
                </span>
                <StatusChip option={STATUS[change.status]} />
                {change.status === 'scheduled' && (change.kind === 'pay' ? mayPay : mayJob) && (
                  <Btn
                    size="xs"
                    variant="quiet"
                    disabled={busy}
                    aria-label={`Cancel the ${change.kind} change of ${dayText(change.from)}`}
                    onClick={() => setCancelling(change)}
                  >
                    Cancel
                  </Btn>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {changes.length > SHOWN && (
        <Btn
          size="xs"
          variant="ghost"
          className="self-start"
          aria-expanded={all}
          onClick={() => setAll((v) => !v)}
        >
          {all ? 'Show fewer' : `Show all ${changes.length}`}
        </Btn>
      )}
      {read.data?.payHidden && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          Pay changes are shown to people who may see pay.
        </p>
      )}
      {sheet === 'pay' && (
        <ChangePaySheet record={record} name={name} onClose={() => setSheet(null)} onDone={done} />
      )}
      {sheet === 'job' && (
        <ChangeJobSheet record={record} name={name} onClose={() => setSheet(null)} onDone={done} />
      )}
      <ConfirmDialog
        open={cancelling !== null}
        title="Cancel this planned change?"
        body={
          cancelling
            ? `The ${cancelling.kind} change of ${dayText(cancelling.from)} will not take effect.`
            : ''
        }
        confirmLabel="Cancel the change"
        cancelLabel="Keep it"
        busy={busy}
        onConfirm={() => cancelling && void cancel(cancelling)}
        onClose={() => setCancelling(null)}
      />
    </ErpSection>
  );
}
