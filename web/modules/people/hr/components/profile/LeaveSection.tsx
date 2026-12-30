import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { CalendarDaysIcon, CalendarPlusIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, Meter } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayLongLabel, dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { formatCount, formatQuantity } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable } from '@erp/components/DataTable';
import { ErpColumns, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed, NoMatches } from '@erp/components/HubParts';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { useLeaveTypeNames } from '../../hooks/hooks';
import { employeeListLink, recordLink } from '../../lib/links';
import { LEAVE_STATUS, optionOf } from '../../lib/statuses';
import { useProfileBalances, useProfileLeave } from '../../lib/profileData';
import { SectionLoading } from './SectionLoading';

/** The profile's Leave tab: the year's balances beside every request of the year. */
export function LeaveSection({
  employeeId,
  year,
  onYear,
  canRequest,
}: {
  readonly employeeId: string;
  readonly year: number;
  readonly onYear: (year: number | null) => void;
  readonly canRequest: boolean;
}) {
  const navigate = useNavigate();
  const balances = useProfileBalances(employeeId, year);
  const leave = useProfileLeave(employeeId, year);
  const types = useLeaveTypeNames();
  const [status, setStatus] = useState('');
  const [type, setType] = useState('');
  const typeOf = (id: string) => types.data?.get(id) ?? 'Leave';
  const rows = balances.data ?? [];
  const taken = rows.reduce((total, row) => total + row.used, 0);
  const waiting = leave.rows.filter((r) => r.status === 'pending').length;
  const visible = leave.rows.filter(
    (row) => (!status || row.status === status) && (!type || row.typeId === type),
  );
  const calendar = (day: string, pending = false) =>
    `${erpModulePath('hr', 'leave-calendar')}?employee=${encodeURIComponent(employeeId)}&date=${day}${pending ? '&show=all' : ''}`;
  const today = localIsoDay();

  return (
    <ErpStack>
      <ErpToolbar
        label="Leave year"
        start={
          <PeriodStepper
            label={String(year)}
            unit="year"
            onStep={(step) => onYear(year + step)}
            onToday={() => onYear(null)}
            todayLabel="This year"
            shortcuts
          />
        }
        end={
          <>
            <ButtonLink
              to={calendar(today.startsWith(String(year)) ? today : `${year}-01-01`)}
              icon={<CalendarDaysIcon className="size-3.5" />}
            >
              Leave calendar
            </ButtonLink>
            {canRequest && (
              <ButtonLink
                to={`${erpModulePath('hr', 'request-leave')}?employee=${encodeURIComponent(employeeId)}&from=profile`}
                variant="primary"
                icon={<CalendarPlusIcon className="size-3.5" />}
              >
                Book leave
              </ButtonLink>
            )}
          </>
        }
      />
      <ErpColumns template="minmax(16rem, 22rem) minmax(0, 1fr)">
        <ErpSection
          id="leave-balances"
          title={`Balances ${year}`}
          description="What is left of each leave type in the year."
          count={balances.data ? rows.length : undefined}
          padded
          resetKeys={[year]}
          actions={
            <SeeAll to={employeeListLink('hr', 'leave-balances', employeeId)}>All years</SeeAll>
          }
        >
          {balances.error && !balances.data ? (
            <LoadFailed
              title="Could not load the balances."
              error={balances.error}
              onRetry={balances.reload}
              bare
            />
          ) : !balances.data ? (
            <SectionLoading />
          ) : rows.length === 0 ? (
            <p className={cn(chromeText.sm, 'text-ink3')}>
              No balance yet this year. One opens with the first approved leave of a type.
            </p>
          ) : (
            <ErpStack as="ul">
              {rows.map((b) => (
                <li key={b.id} className="flex flex-col gap-1">
                  <div className="flex items-baseline gap-2">
                    <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                      {typeOf(b.typeId)}
                    </span>
                    <span className={cn(chromeText.sm, 'erp-num font-semibold text-ink')}>
                      {`${formatQuantity(b.left)} left`}
                    </span>
                  </div>
                  <Meter
                    value={b.share}
                    max={1}
                    height={5}
                    tone={b.left <= 0 ? 'bad' : b.share > 0.75 ? 'warn' : 'accent'}
                    label={`${typeOf(b.typeId)}: ${formatQuantity(b.used)} used, ${formatQuantity(b.left)} left`}
                  />
                  <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                    {`${formatQuantity(b.used)} of ${formatQuantity(b.used + b.left)} ${plural(b.used + b.left, 'day')} used`}
                  </span>
                </li>
              ))}
            </ErpStack>
          )}
          {(rows.length > 0 || waiting > 0) && (
            <p className={cn(chromeText.xs, 'mt-3 border-t border-edge pt-2 text-ink3')}>
              {rows.length > 0 && `${formatQuantity(taken)} ${plural(taken, 'day')} used this year`}
              {waiting > 0 &&
                `${rows.length ? ' · ' : ''}${formatCount(waiting)} waiting for a decision`}
            </p>
          )}
        </ErpSection>
        <ErpSection
          id="leave-requests"
          title={`Requests ${year}`}
          description="Requests overlapping this year. Days cover the full request."
          count={leave.data ? visible.length : undefined}
          actions={
            leave.data && (
              <ReportCsvButton
                title={`Leave requests ${year}`}
                accessibleLabel="Download leave requests as CSV"
                header={['Type', 'Starts', 'Ends', 'Request days', 'Status']}
                rows={() =>
                  visible.map((row) => [
                    typeOf(row.typeId),
                    row.start,
                    row.end,
                    row.days,
                    optionOf(LEAVE_STATUS, row.status).label,
                  ])
                }
                disabled={!visible.length}
              />
            )
          }
          stack="tight"
          resetKeys={[year]}
        >
          {leave.rows.length > 0 && (
            <ErpToolbar
              label="Filter requests"
              start={
                <>
                  <select
                    className={cn(INPUT_CLS, 'erp-select w-auto')}
                    aria-label="Request status"
                    value={status}
                    onChange={(e) => setStatus(e.target.value)}
                  >
                    <option value="">All statuses</option>
                    {LEAVE_STATUS.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </select>
                  <select
                    className={cn(INPUT_CLS, 'erp-select w-auto')}
                    aria-label="Request type"
                    value={type}
                    onChange={(e) => setType(e.target.value)}
                  >
                    <option value="">All types</option>
                    {Array.from(types.data ?? [], ([id, label]) => (
                      <option key={id} value={id}>
                        {label}
                      </option>
                    ))}
                  </select>
                </>
              }
            />
          )}
          {leave.error && !leave.data ? (
            <LoadFailed
              title="Could not load the leave."
              error={leave.error}
              onRetry={leave.reload}
              bare
            />
          ) : leave.rows.length > 0 && !visible.length ? (
            <NoMatches
              bare
              title="No matching requests"
              hint="Choose a different status or type."
              clearLabel="Clear filters"
              onClear={() => {
                setStatus('');
                setType('');
              }}
            />
          ) : (
            <DataTable
              label={`Leave requests ${year}`}
              rows={visible}
              rowKey={(r) => r.id}
              loading={leave.loading && !leave.data}
              failed={Boolean(leave.error)}
              onRowActivate={(r) => void navigate(recordLink('leave-requests', r.id))}
              empty={{ icon: <CalendarDaysIcon />, title: `No leave in ${year}` }}
              columns={[
                { key: 'type', header: 'Type', render: (r) => typeOf(r.typeId) },
                { key: 'dates', header: 'Dates', render: (r) => dayRangeLabel(r.start, r.end) },
                {
                  key: 'days',
                  header: 'Days',
                  align: 'right',
                  render: (r) => formatQuantity(r.days),
                },
                {
                  key: 'status',
                  header: 'Status',
                  render: (r) => <StatusChip option={optionOf(LEAVE_STATUS, r.status)} />,
                },
                {
                  key: 'week',
                  header: 'Calendar',
                  render: (r) => {
                    if (r.status !== 'approved' && r.status !== 'pending') return null;
                    const day = r.start < `${year}-01-01` ? `${year}-01-01` : r.start;
                    return (
                      <Link
                        to={calendar(day, r.status === 'pending')}
                        className={cn(focusRing, 'text-accent hover:underline')}
                        aria-label={`View week of ${dayLongLabel(day)}`}
                        onClick={(event) => event.stopPropagation()}
                      >
                        View week
                      </Link>
                    );
                  },
                },
              ]}
            />
          )}
          {leave.truncated && (
            <p
              role="status"
              className={cn(chromeText.xs, 'px-[var(--erp-panel-pad,0.75rem)] pb-2 text-warn')}
            >
              The company’s leave this year is large; some requests may be missing. The leave
              requests list has every one.
            </p>
          )}
        </ErpSection>
      </ErpColumns>
    </ErpStack>
  );
}
