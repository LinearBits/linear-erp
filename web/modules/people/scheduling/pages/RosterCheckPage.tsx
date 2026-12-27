import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  CalendarCheckIcon,
  ClockIcon,
  ShieldAlertIcon,
  ShieldCheckIcon,
  UserRoundSearchIcon,
  UsersIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  INPUT_CLS,
  useToast,
} from '@linearbits/sdk/ui';
import { dayRangeLabel, dayMediumLabel } from '@erp/kit/days';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { callErpFunction, getEntity, listEntities, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  CANDIDATE_STATE,
  candidateNote,
  candidateState,
  checkTotals,
  hoursText,
  REST_CHOICES,
  ruleLabel,
  rulesPayload,
  shiftStartLabel,
  shiftToCover,
  WEEK_CHOICES,
  type CoverCandidate,
  type EmployeeLoad,
  type RestChoice,
  type RosterCheck,
  type ShiftCover,
  type Violation,
  type WeekChoice,
} from '../lib/roster';
import { newSchedulePath } from '../lib/paths';

const CHECK_KEY = 'entity:Shift:roster-check';
const dash = <span className="text-ink3">—</span>;
const str = (value: unknown) => (typeof value === 'string' ? value : '');
const violationKey = (v: Violation, index: number) =>
  `${v.employee_id}:${v.rule}:${v.day}:${index}`;
const loadKey = (e: EmployeeLoad) => e.employee_id;
const candidateKey = (c: CoverCandidate) => c.employee_id;

const LOAD_COLUMNS: readonly DataTableColumn<EmployeeLoad>[] = [
  {
    key: 'name',
    header: 'Employee',
    render: (e) => <span className="text-ink">{e.name || e.employee_id}</span>,
  },
  {
    key: 'shifts',
    header: 'Shifts',
    align: 'right',
    render: (e) => <span className="erp-num">{e.shifts}</span>,
  },
  {
    key: 'hours',
    header: 'Hours',
    align: 'right',
    render: (e) => <span className="erp-num">{hoursText(e.hours)}</span>,
  },
  {
    key: 'breaches',
    header: 'Breaches',
    align: 'right',
    render: (e) =>
      e.breaches ? (
        <Chip tone="warn" icon={null} mono>
          {String(e.breaches)}
        </Chip>
      ) : (
        dash
      ),
  },
];

/**
 * A schedule held against the labor rules (`checkSchedule`): rest between
 * working days, hours in a day and a week, days in a row, and shifts on
 * approved leave. A breach can be cleared by handing its shift to someone who
 * can take it (`findShiftCover`), ranked so cover is shared out.
 */
export default function RosterCheckPage() {
  const can = useErpCan();
  const toast = useToast();
  const [params, setParams] = useSearchParams();
  const [rest, setRest] = useScreenPref<RestChoice>('restHours', 'rule', { allowed: REST_CHOICES });
  const [week, setWeek] = useScreenPref<WeekChoice>('weekHours', 'rule', { allowed: WEEK_CHOICES });
  const [coverFor, setCoverFor] = useState<string | null>(null);
  // Who held the shift when the check ran: the ranking weighs moving it off them.
  const [coverHolder, setCoverHolder] = useState('');
  const [assigning, setAssigning] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const schedules = useErpResource('entity:Schedule:roster-check-list', async (signal) => {
    const page = await listEntities('Schedule', {
      sort: '-start_date',
      size: 50,
      fields: ['id', 'name', 'start_date', 'end_date', 'status'],
      signal,
    });
    return page.items.filter((s) => str(s.status) !== 'cancelled');
  });
  const scheduleId = params.get('schedule') ?? str(schedules.data?.[0]?.id);
  const rules = useMemo(() => rulesPayload(rest, week), [rest, week]);

  const check = useErpResource(
    scheduleId ? `${CHECK_KEY}:${scheduleId}:${rest}:${week}` : null,
    (signal) => callErpFunction<RosterCheck>('checkSchedule', { id: scheduleId, rules }, signal),
  );
  const cover = useErpResource(
    coverFor ? `${CHECK_KEY}:cover:${coverFor}:${rest}:${week}` : null,
    (signal) =>
      callErpFunction<ShiftCover>('findShiftCover', { shift_id: coverFor, rules }, signal),
  );
  // A handover makes every cached ranking out of date: while one is re-read (or the re-read
  // failed) it is not offered, so nobody is assigned on loads that have since changed.
  const ranking = cover.loading || cover.error !== null ? undefined : cover.data;

  const totals = useMemo(() => checkTotals(check.data), [check.data]);
  const names = useMemo(
    () => new Map((check.data?.employees ?? []).map((e) => [e.employee_id, e.name])),
    [check.data],
  );
  const mayAssign = can('shifts:update');
  const canCreate = can('schedules:create');

  const assign = async (candidate: CoverCandidate) => {
    if (!coverFor) return;
    setAssigning(candidate.employee_id);
    setError(null);
    try {
      // Hand over the shift as it stands now, not as it was when the check ran.
      const shift = await getEntity('Shift', coverFor);
      if (str(shift.employee_id) !== coverHolder) {
        invalidateErpResources('entity:Shift');
        throw new Error(
          'Someone else has moved this shift since the check. Check the roster again.',
        );
      }
      await updateEntity(
        'Shift',
        coverFor,
        { employee_id: candidate.employee_id },
        str(shift.updated_at) || undefined,
      );
      invalidateErpResources('entity:Shift');
      toast.push(`Shift handed to ${candidate.name || 'the employee'}`, 'success');
      setCoverFor(null);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'The shift was not reassigned.');
    } finally {
      setAssigning(null);
    }
  };

  const violationColumns: readonly DataTableColumn<Violation>[] = [
    {
      key: 'employee',
      header: 'Employee',
      render: (v) => <span className="text-ink">{names.get(v.employee_id) || v.employee_id}</span>,
    },
    {
      key: 'rule',
      header: 'Rule',
      render: (v) => (
        <Chip tone={v.rule === 'leave' ? 'bad' : 'warn'} icon={null}>
          {ruleLabel(v.rule)}
        </Chip>
      ),
    },
    { key: 'day', header: 'Day', render: (v) => dayMediumLabel(v.day) || v.day },
    { key: 'message', header: 'What is wrong', render: (v) => v.message },
    {
      key: 'action',
      header: 'Fix',
      headerHidden: true,
      align: 'right',
      render: (v) => {
        const shiftId = shiftToCover(v);
        return shiftId ? (
          <Btn
            variant="ghost"
            size="xs"
            onClick={() => {
              setError(null);
              setCoverHolder(v.employee_id);
              setCoverFor(shiftId);
            }}
          >
            Find cover
          </Btn>
        ) : null;
      },
    },
  ];

  const candidateColumns: readonly DataTableColumn<CoverCandidate>[] = [
    {
      key: 'name',
      header: 'Employee',
      render: (c) => (
        <span className="text-ink">
          {c.name || c.employee_id}
          {c.job_title && <span className="text-ink3"> · {c.job_title}</span>}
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
    <ErpPage
      size="full"
      icon={CalendarCheckIcon}
      eyebrow="Staff scheduling"
      title="Roster check"
      description="Rest, hours and leave across a schedule, and who can cover a shift."
      actions={
        <RefreshButton loading={check.loading} onClick={check.reload} updatedAt={check.updatedAt} />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Roster check settings"
          start={
            <>
              <label
                className={cn(chromeText.sm, 'inline-flex min-w-0 items-center gap-2 text-ink3')}
              >
                <span className="shrink-0">Schedule</span>
                <select
                  className={cn(INPUT_CLS, 'erp-select w-auto min-w-0 py-1')}
                  value={scheduleId}
                  disabled={!schedules.data?.length}
                  onChange={(e) => {
                    const next = new URLSearchParams(params);
                    next.set('schedule', e.target.value);
                    setParams(next, { replace: true });
                  }}
                >
                  {(schedules.data ?? []).map((s) => (
                    <option key={str(s.id)} value={str(s.id)}>
                      {str(s.name)} ·{' '}
                      {dayRangeLabel(str(s.start_date).slice(0, 10), str(s.end_date).slice(0, 10), {
                        year: 'auto',
                      })}
                    </option>
                  ))}
                </select>
              </label>
              <Segments
                label="Rest between days"
                value={rest}
                onChange={setRest}
                options={REST_CHOICES.map((value) => ({
                  value,
                  label: value === 'rule' ? 'Rest by rule' : `${value} h rest`,
                }))}
              />
              <Segments
                label="Hours in a week"
                value={week}
                onChange={setWeek}
                options={WEEK_CHOICES.map((value) => ({
                  value,
                  label: value === 'rule' ? 'Week by rule' : `${value} h week`,
                }))}
              />
            </>
          }
        />
        {schedules.error !== null && !schedules.data && (
          <LoadFailed
            title="Could not load the schedules"
            error={schedules.error}
            onRetry={schedules.reload}
          />
        )}
        {schedules.data && schedules.data.length === 0 && (
          <EmptyStatePresentational
            icon={CalendarCheckIcon}
            title={canCreate ? 'Create a schedule to check' : 'No schedules yet'}
            description="The check reads the shifts of any schedule that is not cancelled and flags short rest, long weeks and approved leave."
          >
            {canCreate && <NewButton noun="schedule" to={newSchedulePath} />}
          </EmptyStatePresentational>
        )}
        {check.data && check.lastError && (
          <RefreshFailed
            quiet
            what="the roster check"
            error={check.lastError}
            onRetry={check.reload}
          />
        )}
        {check.error !== null && !check.data && (
          <LoadFailed
            title="Could not check the roster"
            error={check.error}
            onRetry={check.reload}
          />
        )}
        {check.data && !check.data.leave_checked && (
          <p className={cn(chromeText.sm, 'm-0 text-warn')}>
            Leave was not checked: your role cannot see leave requests, so a shift on a day of
            approved leave is not flagged here.
          </p>
        )}
        {scheduleId && (check.data || check.loading) && (
          <KpiRow label="Roster check summary">
            {check.data ? (
              <>
                <StatTile
                  label="Breaches"
                  value={String(totals.breaches)}
                  hint={
                    totals.breaches
                      ? totals.byRule
                          .map((r) => `${r.count} ${ruleLabel(r.rule).toLowerCase()}`)
                          .join(' · ')
                      : 'Every shift is within the rules'
                  }
                  tone={totals.breaches ? 'warn' : 'good'}
                  icon={totals.breaches ? ShieldAlertIcon : ShieldCheckIcon}
                />
                <StatTile
                  label="People affected"
                  value={String(totals.affected)}
                  hint={`Of ${totals.people} rostered`}
                  icon={UsersIcon}
                />
                <StatTile
                  label="Shifts"
                  value={String(check.data.shifts)}
                  icon={CalendarCheckIcon}
                />
                <StatTile
                  label="Hours rostered"
                  value={hoursText(check.data.hours)}
                  icon={ClockIcon}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        )}
        {check.data && (
          <>
            <ErpPanel title="Breaches" collapsible={false}>
              <DataTable
                label="Rule breaches"
                columns={violationColumns}
                rows={check.data.violations}
                rowKey={violationKey}
                empty={{
                  icon: <ShieldCheckIcon />,
                  title: 'Nothing to fix',
                  hint: 'Rest, hours, days in a row and leave all hold for this schedule.',
                }}
              />
            </ErpPanel>
            <ErpPanel title="Who is rostered">
              <DataTable
                label="Rostered employees"
                columns={LOAD_COLUMNS}
                rows={check.data.employees}
                rowKey={loadKey}
                empty={{ icon: <UsersIcon />, title: 'No shifts in this schedule yet' }}
              />
            </ErpPanel>
          </>
        )}
      </ErpStack>
      <Sheet
        open={coverFor !== null}
        onClose={
          assigning
            ? () => undefined
            : () => {
                setError(null);
                setCoverFor(null);
              }
        }
        title="Find cover"
        subtitle={
          cover.data
            ? [shiftStartLabel(cover.data.shift_start), cover.data.role].filter(Boolean).join(' · ')
            : undefined
        }
      >
        <div className="flex flex-col gap-3 p-4">
          {error && <ErpFormError>{error}</ErpFormError>}
          {cover.error !== null && !cover.loading && (
            <LoadFailed title="Could not rank cover" error={cover.error} onRetry={cover.reload} />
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
              <DataTable
                label="Cover candidates"
                columns={candidateColumns}
                rows={ranking.candidates}
                rowKey={candidateKey}
                empty={{ icon: <UserRoundSearchIcon />, title: 'No one else to ask' }}
              />
            </>
          )}
        </div>
      </Sheet>
    </ErpPage>
  );
}
