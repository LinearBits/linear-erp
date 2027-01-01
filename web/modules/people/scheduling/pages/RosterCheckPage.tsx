import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  CalendarCheckIcon,
  ClockIcon,
  ShieldAlertIcon,
  ShieldCheckIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyStatePresentational, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayRangeLabel, dayMediumLabel } from '@erp/kit/days';
import { matchTerms } from '@erp/kit/termSearch';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { RosterCoverSheet } from '../components/RosterCoverSheet';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ButtonLink } from '@erp/components/ButtonLink';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  checkTotals,
  hoursText,
  REST_CHOICES,
  ruleLabel,
  RULE_ORDER,
  rulesPayload,
  shiftToCover,
  WEEK_CHOICES,
  type EmployeeLoad,
  type RestChoice,
  type RosterCheck,
  type Violation,
  type WeekChoice,
} from '../lib/roster';
import { newSchedulePath, shiftLink } from '../lib/paths';

const CHECK_KEY = 'entity:Shift:roster-check';
const dash = <span className="text-ink3">—</span>;
const str = (value: unknown) => (typeof value === 'string' ? value : '');
const violationKey = (v: Violation, index: number) =>
  `${v.employee_id}:${v.rule}:${v.day}:${index}`;
const loadKey = (e: EmployeeLoad) => e.employee_id;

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
  const [params, setParams] = useSearchParams();
  const [rest, setRest] = useScreenPref<RestChoice>('restHours', 'rule', { allowed: REST_CHOICES });
  const [week, setWeek] = useScreenPref<WeekChoice>('weekHours', 'rule', { allowed: WEEK_CHOICES });
  const [coverFor, setCoverFor] = useState<string | null>(null);
  // Who held the shift when the check ran: the ranking weighs moving it off them.
  const [coverHolder, setCoverHolder] = useState('');
  const [query, setQuery] = useState('');
  const [rule, setRule] = useState('');

  const schedules = useReviewResource('entity:Schedule:roster-check-list', async (signal) => {
    const page = await listEntities('Schedule', {
      sort: '-start_date',
      size: 50,
      fields: ['id', 'name', 'start_date', 'end_date', 'status'],
      signal,
    });
    return page.items.filter((s) => str(s.status) !== 'cancelled');
  });
  const scheduleId = params.get('schedule')?.trim() || str(schedules.data?.[0]?.id);
  const rules = useMemo(() => rulesPayload(rest, week), [rest, week]);

  const check = useReviewResource(
    scheduleId ? `${CHECK_KEY}:${scheduleId}:${rest}:${week}` : null,
    (signal) => callErpFunction<RosterCheck>('checkSchedule', { id: scheduleId, rules }, signal),
  );
  const totals = useMemo(() => checkTotals(check.data), [check.data]);
  const names = useMemo(
    () => new Map((check.data?.employees ?? []).map((e) => [e.employee_id, e.name])),
    [check.data],
  );
  const mayAssign = can('shifts:update');
  const canSeeShifts = can('shifts:view');
  const canCreate = can('schedules:create');
  const checkError = check.lastError ?? check.error;
  const scheduleError = schedules.lastError ?? schedules.error;
  const ready = Boolean(check.data && !check.loading && !checkError && !scheduleError);
  const canOpenCover =
    canSeeShifts &&
    ready &&
    check.data?.violations.some(
      (v) => v.employee_id === coverHolder && shiftToCover(v) === coverFor,
    );
  const matches = matchTerms(query);
  const violations = (check.data?.violations ?? []).filter(
    (v) => (!rule || rule === v.rule) && matches(names.get(v.employee_id) || v.employee_id),
  );
  const affected = new Set(violations.map((v) => v.employee_id));
  const people = (check.data?.employees ?? []).filter(
    (e) => (!rule || affected.has(e.employee_id)) && matches(e.name || e.employee_id),
  );
  const clearFilters = () => {
    setQuery('');
    setRule('');
  };
  const limits = check.data?.rules;
  const refresh = () => {
    setCoverFor(null);
    schedules.reload();
    check.reload();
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
        return shiftId && canSeeShifts ? (
          <div className="flex flex-wrap justify-end gap-1">
            <ButtonLink variant="quiet" size="xs" to={shiftLink(shiftId)}>
              Open shift
            </ButtonLink>
            <Btn
              variant="ghost"
              size="xs"
              disabled={!ready}
              onClick={() => {
                setCoverHolder(v.employee_id);
                setCoverFor(shiftId);
              }}
            >
              Find cover
            </Btn>
          </div>
        ) : null;
      },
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
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'scheduling.roster_policy',
              title: 'Roster policy',
            }}
          >
            Roster policy flow
          </LogicFlowButton>
          <RefreshButton
            loading={check.loading || schedules.loading}
            onClick={refresh}
            updatedAt={check.updatedAt}
          />
        </>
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
                    clearFilters();
                    setCoverFor(null);
                  }}
                >
                  {scheduleId && !schedules.data?.some((s) => s.id === scheduleId) && (
                    <option value={scheduleId}>
                      {str(check.data?.schedule['name']) || 'Linked schedule'}
                    </option>
                  )}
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
                onChange={(value) => {
                  setRest(value);
                  setCoverFor(null);
                }}
                options={REST_CHOICES.map((value) => ({
                  value,
                  label: value === 'rule' ? 'Rest by rule' : `${value} h rest`,
                }))}
              />
              <Segments
                label="Hours in a week"
                value={week}
                onChange={(value) => {
                  setWeek(value);
                  setCoverFor(null);
                }}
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
        {schedules.data && scheduleError && (
          <RefreshFailed
            quiet
            what="the schedules"
            error={scheduleError}
            onRetry={schedules.reload}
          />
        )}
        {schedules.data && schedules.data.length === 0 && !scheduleId && (
          <EmptyStatePresentational
            icon={CalendarCheckIcon}
            title={canCreate ? 'Create a schedule to check' : 'No schedules yet'}
            description="The check reads the shifts of any schedule that is not cancelled and flags short rest, long weeks and approved leave."
          >
            {canCreate && <NewButton noun="schedule" to={newSchedulePath} />}
          </EmptyStatePresentational>
        )}
        {check.data && checkError && (
          <RefreshFailed quiet what="the roster check" error={checkError} onRetry={check.reload} />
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
                      : check.data.leave_checked
                        ? 'Every shift is within the rules'
                        : 'No breaches found in the rules checked'
                  }
                  tone={totals.breaches || !check.data.leave_checked ? 'warn' : 'good'}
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
            {limits && (
              <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
                {[
                  limits.min_rest_hours > 0 && `Rest at least ${hoursText(limits.min_rest_hours)}`,
                  limits.max_daily_hours > 0 && `Daily limit ${hoursText(limits.max_daily_hours)}`,
                  limits.max_weekly_hours > 0 &&
                    `Weekly limit ${hoursText(limits.max_weekly_hours)}`,
                  limits.max_consecutive_days > 0 &&
                    `Up to ${limits.max_consecutive_days} days in a row`,
                ]
                  .filter(Boolean)
                  .join(' · ') || 'No rest or hour limits are active'}
                {(rest !== 'rule' || week !== 'rule') && (
                  <Btn
                    size="xs"
                    variant="quiet"
                    onClick={() => {
                      setRest('rule');
                      setWeek('rule');
                      setCoverFor(null);
                    }}
                  >
                    Restore roster rules
                  </Btn>
                )}
              </p>
            )}
            <ErpToolbar
              label="Filter roster"
              start={
                <>
                  <SearchField
                    label="Find employee"
                    placeholder="Employee name"
                    value={query}
                    onChange={setQuery}
                    onClear={() => setQuery('')}
                    className="w-full max-w-xs"
                    slashFocus
                  />
                  <select
                    className={cn(INPUT_CLS, 'erp-select w-auto')}
                    aria-label="Breach rule"
                    value={rule}
                    onChange={(event) => setRule(event.target.value)}
                  >
                    <option value="">All rules</option>
                    {RULE_ORDER.filter((item) => item !== 'leave' || check.data?.leave_checked).map(
                      (item) => (
                        <option key={item} value={item}>
                          {ruleLabel(item)}
                        </option>
                      ),
                    )}
                  </select>
                  <span className={cn(chromeText.sm, 'text-ink3')}>
                    {violations.length} of {totals.breaches} breaches · {people.length} of{' '}
                    {totals.people} employees
                  </span>
                </>
              }
            />
            <ErpPanel title="Breaches" collapsible={false}>
              <DataTable
                label="Rule breaches"
                columns={violationColumns}
                rows={violations}
                rowKey={violationKey}
                empty={
                  totals.breaches > 0
                    ? noMatchesEmpty({
                        title: 'No matching breaches',
                        hint: 'Try another employee or rule.',
                        onClear: clearFilters,
                      })
                    : {
                        icon: <ShieldCheckIcon />,
                        title: check.data.leave_checked
                          ? 'Nothing to fix'
                          : 'No breaches found in the checks run',
                        hint: check.data.leave_checked
                          ? 'Rest, hours, days in a row and leave all hold for this schedule.'
                          : 'Leave was not checked.',
                      }
                }
              />
            </ErpPanel>
            <ErpPanel title="Who is rostered">
              <DataTable
                label="Rostered employees"
                columns={LOAD_COLUMNS}
                rows={people}
                rowKey={loadKey}
                empty={
                  totals.people
                    ? noMatchesEmpty({
                        title: 'No matching employees',
                        hint: 'Clear the filters to see the roster.',
                        onClear: clearFilters,
                      })
                    : { icon: <UsersIcon />, title: 'No shifts in this schedule yet' }
                }
              />
            </ErpPanel>
          </>
        )}
      </ErpStack>
      {coverFor && canOpenCover && (
        <RosterCoverSheet
          key={`${scheduleId}:${coverFor}:${rest}:${week}`}
          coverFor={coverFor}
          coverHolder={coverHolder}
          scheduleId={scheduleId}
          rules={rules}
          keyPrefix={`${CHECK_KEY}:cover:${coverFor}:${rest}:${week}`}
          mayAssign={mayAssign && ready}
          onClose={() => setCoverFor(null)}
        />
      )}
    </ErpPage>
  );
}
