import { BanknoteIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed as LoadFailedPanel } from '@erp/components/HubParts';
import type { SellerRow } from '../lib/leaderboard';
import { OwedList } from './Leaderboard';

/** "To pay out": approved, unpaid commission per employee, whenever it was earned. */
export function PayOutInspector({
  owed,
  payoutError = null,
  onRetryPayout,
  rows,
  names,
  money,
  mayEdit,
  incomplete = false,
  withPayroll,
  mayPay,
  onPayOut,
}: {
  readonly owed: Pick<ErpResource<unknown>, 'data' | 'error' | 'reload'>;
  readonly payoutError?: string | null | undefined;
  readonly onRetryPayout?: (() => void) | undefined;
  readonly rows: readonly SellerRow[];
  readonly names: ReadonlyMap<string, string>;
  readonly money: (value: number) => string;
  readonly mayEdit: boolean;
  readonly incomplete?: boolean | undefined;
  /** The company pays commission with payroll, so nothing is marked paid here. */
  readonly withPayroll: boolean;
  readonly mayPay: (employeeId: string) => boolean;
  readonly onPayOut: (employeeId: string) => void;
}) {
  if (owed.error && !owed.data) {
    return (
      <LoadFailedPanel
        bare
        title="Could not load approved entries."
        error={owed.error}
        onRetry={owed.reload}
      />
    );
  }
  return (
    <div className="p-1.5">
      {owed.error && (
        <LoadFailed
          quiet
          className="m-1.5"
          what="approved entries"
          error={owed.error}
          onRetry={owed.reload}
        />
      )}
      {payoutError &&
        (onRetryPayout ? (
          <LoadFailed
            quiet
            className="m-1.5"
            what="payout settings"
            error={payoutError}
            onRetry={onRetryPayout}
          />
        ) : (
          <p role="alert" className={cn(chromeText.sm, 'm-1.5 text-bad')}>
            {`Could not load payout settings. ${payoutError}`}
          </p>
        ))}
      {incomplete && (
        <p role="alert" className={cn(chromeText.sm, 'p-1.5 text-warn')}>
          Only part of the approved history is available. Open Approved entries to review the full
          list.
        </p>
      )}
      {!owed.data ? (
        <Skeleton className="m-1.5 h-24" />
      ) : rows.length === 0 ? (
        <EmptyState
          className="py-6"
          icon={<BanknoteIcon />}
          title="Nothing waiting to be paid"
          hint={
            withPayroll
              ? 'Approved entries wait here until a payroll run pays them.'
              : 'Approved entries wait here until they are marked paid.'
          }
        />
      ) : (
        <OwedList
          rows={rows}
          names={names}
          money={money}
          mayPay={(id) => mayEdit && !incomplete && !withPayroll && mayPay(id)}
          onPayOut={onPayOut}
        />
      )}
      {withPayroll && rows.length > 0 && (
        <p className={cn(chromeText.xs, 'px-1.5 pt-1.5 text-ink3')}>
          Payroll pays these: each run adds what was earned by the end of its period to the payslip.
          Somebody who owes commission back waits until they earn more than that. HR settings say
          how commission is paid.
        </p>
      )}
      {mayEdit && !incomplete && !withPayroll && rows.length > 0 && (
        <p className={cn(chromeText.xs, 'px-1.5 pt-1.5 text-ink3')}>
          Pay out records all of somebody’s approved commission as paid, less adjustments that take
          some back. To pay single entries, open the approved list.
        </p>
      )}
    </div>
  );
}
