import { useRef, useState } from 'react';
import { CalendarPlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, Meter, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { formatQuantity } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpSection } from '@erp/components/PageKit';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useFocusRescue } from '@erp/components/focusRescue';
import { errorText } from '../../lib/errors';
import { canWithdraw, type MyLeaveRequest } from '../../lib/selfService';
import { LEAVE_STATUS, optionOf } from '../../lib/statuses';
import { loadMyLeave } from './loaders';

/** Leave: balances, requests, and withdrawing one that has not started. */
export function MyLeavePanel() {
  const toast = useToast();
  const today = localIsoDay();
  const [busy, setBusy] = useState<string | null>(null);
  const [confirming, setConfirming] = useState<MyLeaveRequest | null>(null);
  const leave = useErpResource('hr:my-leave', loadMyLeave);
  const listRef = useRef<HTMLUListElement>(null);
  useFocusRescue(listRef, { rows: 'li', fallback: listRef });
  const withdraw = async (id: string) => {
    setBusy(id);
    try {
      await callErpFunction('cancelLeaveRequest', { id });
      invalidateErpResources('hr:my-leave');
      invalidateErpResources('entity:LeaveRequest:');
      invalidateErpResources('entity:LeaveBalance:');
      toast.push('Leave withdrawn', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not withdraw the leave.'), 'error');
    } finally {
      setBusy(null);
      setConfirming(null);
    }
  };
  const data = leave.data;
  return (
    <ErpSection
      padded
      bodyClassName="flex flex-col gap-2"
      id="my-leave"
      title={data?.year ? `My leave ${data.year}` : 'My leave'}
      description="What you can still book, and your latest requests."
      actions={
        <ButtonLink
          to={`${erpModulePath('hr', 'request-leave')}?from=me`}
          size="xs"
          variant="primary"
          icon={<CalendarPlusIcon className="size-3" />}
        >
          Request leave
        </ButtonLink>
      }
    >
      {leave.error && !data ? (
        <LoadFailed
          title="Could not load your leave."
          error={leave.error}
          onRetry={leave.reload}
          bare
        />
      ) : !data ? (
        <Skeleton className="h-24 w-full" />
      ) : (
        <>
          {data.balances.length === 0 ? (
            <p className={cn(chromeText.sm, 'text-ink3')}>No leave types to book yet.</p>
          ) : (
            <ul className="flex flex-col gap-2.5">
              {data.balances.map((b) => {
                const whole = b.balance + b.used;
                return (
                  <li key={b.typeId} className="flex flex-col gap-1">
                    <div className="flex items-baseline gap-2">
                      <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                        {b.typeName}
                      </span>
                      <span className={cn(chromeText.sm, 'font-semibold text-ink tabular-nums')}>
                        {`${formatQuantity(b.available)} available`}
                      </span>
                    </div>
                    <Meter
                      value={whole > 0 ? b.used / whole : 0}
                      max={1}
                      height={5}
                      tone={b.available <= 0 ? 'bad' : 'accent'}
                      label={`${b.typeName}: ${formatQuantity(b.used)} used of ${formatQuantity(whole)}`}
                    />
                    <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                      {`${formatQuantity(b.used)} used · ${formatQuantity(b.balance)} left this year`}
                      {b.available < b.balance && ' · the rest is earned month by month'}
                    </span>
                  </li>
                );
              })}
            </ul>
          )}
          {data.requests.length > 0 && (
            <ul
              ref={listRef}
              tabIndex={-1}
              aria-label="Your latest requests"
              className="mt-1 flex flex-col divide-y divide-edge border-t border-edge outline-none"
            >
              {data.requests.slice(0, 6).map((r) => (
                <li key={r.id} className="flex items-center gap-2 py-1.5">
                  <span className="min-w-0 flex-1">
                    <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                      {`${r.typeName} · ${dayRangeLabel(r.start, r.end)}`}
                    </span>
                    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                      {`${formatQuantity(r.days)} working ${plural(r.days, 'day')}${r.rejection ? ` · ${r.rejection}` : ''}`}
                    </span>
                  </span>
                  <StatusChip option={optionOf(LEAVE_STATUS, r.status)} />
                  {canWithdraw(r, today) && (
                    <Btn
                      size="xs"
                      variant="quiet"
                      disabled={busy !== null && busy !== r.id}
                      loading={busy === r.id}
                      onClick={() => setConfirming(r)}
                      aria-label={`Withdraw ${r.typeName} ${dayRangeLabel(r.start, r.end)}`}
                    >
                      Withdraw
                    </Btn>
                  )}
                </li>
              ))}
            </ul>
          )}
        </>
      )}
      <ConfirmDialog
        open={confirming !== null}
        title="Withdraw this leave?"
        body={
          confirming
            ? `${confirming.typeName}, ${dayRangeLabel(confirming.start, confirming.end)}. The request is cancelled, and any approved days go back to your balance.`
            : ''
        }
        confirmLabel="Withdraw leave"
        cancelLabel="Keep request"
        busy={busy !== null}
        onConfirm={() => {
          if (confirming) void withdraw(confirming.id);
        }}
        onClose={() => setConfirming(null)}
      />
    </ErpSection>
  );
}
