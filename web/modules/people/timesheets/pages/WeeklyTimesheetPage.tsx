import { useEffect, useMemo, useRef, useState } from 'react';
import { CalendarDaysIcon, ClipboardListIcon, SendIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyStatePresentational,
  Field,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityField } from '@erp/kit/entity';
import { addDays, dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, formatList, formatWeekday } from '@erp/kit/format';
import { createRetryKey, type RetryKey } from '@erp/kit/retryKey';
import { callErpFunction, createEntity, getEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  SplitView,
} from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText, hoursLabel } from '../lib/format';
import {
  dayHoursError,
  hoursToLog,
  MAX_DAY_HOURS,
  isSheetOpen,
  loggedEntries,
  sheetWeek,
  sheetOptionLabel,
  sheetStatus,
  sheetStatusLabel,
  takesHours,
  totalHours,
  withoutDays,
} from '../lib/weekly';
import { loadSheetEntries } from '../lib/sheetEntries';
import { LoggedEntries } from './LoggedEntries';
import { useCompanyWeekend } from './useCompanyWeekend';

type Busy = 'log' | 'submit' | null;

const EMPLOYEE_REF: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
];

/** `/erp/timesheets/weekly`: this week's hours typed per day onto one timesheet. */
export default function WeeklyTimesheetPage() {
  const toast = useToast();
  const can = useErpCan();
  const canCreate = can('timesheets:create');
  const formRef = useRef<HTMLElement>(null);
  const savingRef = useRef(false);
  const entryRetry = useRef(new Map<string, RetryKey>());
  const [projectId, setProjectId] = useState('');
  const [drafts, setDrafts] = useState<Record<string, Record<string, string>>>({});
  const [weeks, setWeeks] = useState<Record<string, string>>({});
  const [dailyHours, setDailyHours] = useState('8');
  const [busy, setBusy] = useState<Busy>(null);
  const [showWeekend, setShowWeekend] = useScreenPref<boolean>('weekend', true);
  const weekend = useCompanyWeekend();

  const sheets = useErpResource('entity:Timesheet:weekly', (signal) =>
    listEntities('Timesheet', { page: 1, size: 50, sort: '-created_at', signal }),
  );
  const listedSheetRows = sheets.data?.items ?? [];
  const listedSheetIds = useMemo(
    () => new Set(listedSheetRows.map((s) => String(s.id))),
    [listedSheetRows],
  );
  const [rawSheetId, setRawSheetId] = useQueryParam('sheet', '');
  const requestedSheet = useErpResource(
    rawSheetId && sheets.data && !listedSheetIds.has(rawSheetId)
      ? `entity:Timesheet:single:${rawSheetId}`
      : null,
    (signal) => getEntity('Timesheet', rawSheetId, signal).catch(() => null),
  );
  const sheetRows = useMemo(() => {
    const extra = requestedSheet.data;
    if (
      rawSheetId &&
      extra &&
      typeof extra['id'] === 'string' &&
      extra['id'] === rawSheetId &&
      !listedSheetIds.has(rawSheetId)
    ) {
      return [...listedSheetRows, extra];
    }
    return listedSheetRows;
  }, [listedSheetRows, listedSheetIds, rawSheetId, requestedSheet.data]);
  const sheetsTotal = sheets.data?.total ?? 0;
  // Each employee has a timesheet per period: the picker names whose it is.
  const sheetOwners = useRefLabels(EMPLOYEE_REF, sheetRows);
  const sheetIds = useMemo(() => new Set(sheetRows.map((s) => String(s.id))), [sheetRows]);
  const selectedSheetId = sheetIds.has(rawSheetId) ? rawSheetId : '';
  const setSelectedSheetId = (nextId: string) => setRawSheetId(nextId);
  const waitingRequestedSheet =
    Boolean(rawSheetId) &&
    !listedSheetIds.has(rawSheetId) &&
    requestedSheet.data === undefined &&
    !requestedSheet.error;
  const autoPickedSheet = useRef(false);
  useEffect(() => {
    if (
      autoPickedSheet.current ||
      selectedSheetId !== '' ||
      waitingRequestedSheet ||
      sheetRows.length === 0
    ) {
      return;
    }
    const preferred =
      sheetRows.find((s) => isSheetOpen(sheetStatus(s))) ??
      sheetRows.find((s) => takesHours(sheetStatus(s))) ??
      (sheetRows.length === 1 ? sheetRows[0] : undefined);
    if (preferred && typeof preferred.id === 'string') {
      autoPickedSheet.current = true;
      setRawSheetId(preferred.id);
    }
  }, [selectedSheetId, waitingRequestedSheet, setRawSheetId, sheetRows]);
  const projects = useErpResource('entity:Project:weekly', (signal) =>
    listEntities('Project', { page: 1, size: 50, sort: 'name', signal }),
  );
  const entries = useErpResource(
    selectedSheetId ? `entity:TimesheetEntry:weekly-sheet:${selectedSheetId}` : null,
    (signal) => loadSheetEntries([selectedSheetId], signal),
  );

  const selectedSheet = sheetRows.find((s) => String(s.id) === selectedSheetId);
  const today = localIsoDay();
  const week = sheetWeek(selectedSheet, weeks[selectedSheetId] ?? today, weekend);
  const weekDays = week.days;
  const hoursByDay = drafts[selectedSheetId] ?? {};
  const setHoursByDay = (change: (previous: Record<string, string>) => Record<string, string>) =>
    setDrafts((previous) => ({
      ...previous,
      [selectedSheetId]: change(previous[selectedSheetId] ?? {}),
    }));
  const logged = useMemo(() => loggedEntries(entries.data?.items ?? []), [entries.data]);
  const loggedThisWeek = logged.filter(
    (entry) => entry.day && entry.day >= week.first && entry.day <= week.last,
  );
  const blankWorkdays = weekDays.filter(
    (day) =>
      !day.weekend &&
      !hoursByDay[day.date]?.trim() &&
      !loggedThisWeek.some((entry) => entry.day === day.date && !entry.voided),
  );
  const weekendNames = formatList(
    weekDays.filter((day) => day.weekend).map((day) => formatWeekday(day.date, 'long')),
  );
  const weekRange = dayRangeLabel(week.first, week.last);
  const shownDays = showWeekend ? weekDays : weekDays.filter((day) => !day.weekend);
  const toLog = hoursToLog(hoursByDay, shownDays);
  const unlogged = Object.values(hoursByDay).some((value) => Number(value) > 0);
  const hasDraft = Object.values(drafts).some((draft) =>
    Object.values(draft).some((value) => Number(value) > 0),
  );
  const invalidDay = shownDays.some((day) => dayHoursError(hoursByDay[day.date]) !== null);
  const { guard, prompt } = useUnsavedChanges(hasDraft, {
    title: 'Submit without the typed hours?',
    body: 'Hours typed in the grid are not logged yet. A submitted timesheet is locked, so they cannot be added to it later. Cancel, then choose Log entered hours, to keep them.',
    confirmLabel: 'Submit anyway',
  });

  const selectedStatus = sheetStatus(selectedSheet);
  const rejectionReason =
    selectedStatus === 'rejected' ? String(selectedSheet?.['rejection_reason'] ?? '').trim() : '';
  const sheetChosen = selectedSheetId !== '';
  // Logging creates entries; submitting edits the timesheet (submitTimesheet).
  const mayLog = can('timesheet_entries:create');
  const maySubmit = can('timesheets:edit');
  const hoursLocked = sheetChosen && !takesHours(selectedStatus);
  const submitLocked = sheetChosen && !isSheetOpen(selectedStatus);
  const canLog = mayLog && busy === null && sheetChosen && !hoursLocked;
  const logDisabled = !mayLog || busy === 'submit' || !sheetChosen || hoursLocked;
  const submitDisabled = !maySubmit || busy === 'log' || !sheetChosen || submitLocked;
  const statusText = sheetStatusLabel(selectedStatus).toLowerCase();
  const lockHint = !mayLog
    ? 'Your role can see timesheets but not log hours on them.'
    : hoursLocked
      ? `This timesheet is ${statusText}, so its hours are locked.`
      : submitLocked
        ? `This timesheet is ${statusText}, so it cannot be submitted.`
        : sheetsTotal > sheetRows.length
          ? `The newest ${formatCount(sheetRows.length)} of ${countOf(sheetsTotal, 'timesheet')} are listed. Open an older one from the timesheet list.`
          : null;
  const noSheets = sheets.data !== undefined && sheetRows.length === 0;
  const sheetsLoading = sheets.loading && !sheets.data;

  const handleSaveHours = async () => {
    if (!canLog || busy !== null || savingRef.current) return;
    if (invalidDay) {
      formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
      return;
    }
    savingRef.current = true;
    setBusy('log');
    const logged: string[] = [];
    try {
      for (const day of toLog) {
        const slot = `${selectedSheetId}:${day.date}`;
        const payload = {
          timesheet_id: selectedSheetId,
          work_date: day.date,
          hours: day.hours,
          ...(projectId ? { project_id: projectId } : {}),
        };
        let retry = entryRetry.current.get(slot);
        if (!retry) {
          retry = createRetryKey();
          entryRetry.current.set(slot, retry);
        }
        try {
          await createEntity('TimesheetEntry', payload, retry.keyFor(JSON.stringify(payload)));
          entryRetry.current.delete(slot);
        } catch (err) {
          retry.settle(err);
          throw err;
        }
        logged.push(day.date);
      }
      // Hours typed on a hidden weekend were not saved, so they are kept for when it shows again.
      setHoursByDay((prev) =>
        withoutDays(
          prev,
          shownDays.map((day) => day.date),
        ),
      );
      invalidateErpResources('entity:TimesheetEntry');
      toast.push(
        logged.length
          ? `Saved ${countOf(logged.length, 'daily entry', 'daily entries')}`
          : 'No non-zero hours to log',
        'success',
      );
    } catch (err) {
      const reason = errorText(err, 'Could not save hours');
      if (logged.length === 0) {
        toast.push(reason, 'error');
      } else {
        // The days already saved are cleared so logging again does not add them twice.
        setHoursByDay((prev) => withoutDays(prev, logged));
        invalidateErpResources('entity:TimesheetEntry');
        toast.push(
          `Saved ${countOf(logged.length, 'daily entry', 'daily entries')}, then stopped: ${reason}`,
          'error',
        );
      }
    } finally {
      savingRef.current = false;
      setBusy(null);
    }
  };

  const handleSubmitSheet = async () => {
    if (!maySubmit || !selectedSheetId || busy !== null) return;
    setBusy('submit');
    try {
      const sent = await callErpFunction<{ readonly status?: string } | undefined>(
        'submitTimesheet',
        { id: selectedSheetId },
      );
      invalidateErpResources('entity:Timesheet');
      setHoursByDay(() => ({}));
      toast.push(
        sent?.status === 'approved'
          ? 'Timesheet approved. Your approval rule asks nobody to decide it.'
          : 'Timesheet submitted for approval',
        'success',
      );
    } catch (err) {
      toast.push(errorText(err, 'Submit failed'), 'error');
    } finally {
      setBusy(null);
    }
  };

  return (
    <ErpPage
      size="default"
      icon={CalendarDaysIcon}
      eyebrow="Timesheets"
      title="Weekly grid"
      description="Log daily hours against a timesheet and project, then submit the week for approval."
      actions={
        <>
          <Btn
            variant="primary"
            disabled={submitDisabled}
            loading={busy === 'submit'}
            icon={<SendIcon className="size-3.5" />}
            onClick={() =>
              unlogged ? guard(() => void handleSubmitSheet()) : void handleSubmitSheet()
            }
          >
            {busy === 'submit' ? 'Submitting…' : 'Submit timesheet'}
          </Btn>
          <RecordAutomationBar entity="Timesheet" recordId={selectedSheetId || undefined} />
        </>
      }
    >
      <SplitView
        inspectorTitle="Logged entries"
        prefKey="logged-entries"
        inspectorResetKeys={[selectedSheetId]}
        inspector={
          <LoggedEntries
            sheetChosen={sheetChosen}
            locked={hoursLocked}
            loading={entries.loading && !entries.data}
            error={entries.data ? null : entries.error}
            onRetry={entries.reload}
            records={entries.data?.items}
          />
        }
      >
        <ErpSection
          id="enter-weekly-hours"
          title="Enter weekly hours"
          description={weekRange ? `Week of ${weekRange}` : undefined}
          icon={CalendarDaysIcon}
          resetKeys={[selectedSheetId]}
          landmark
          padded
        >
          {noSheets ? (
            <FirstVisitOrArchived
              entity="Timesheet"
              scope="weekly"
              plural="timesheets"
              icon={ClipboardListIcon}
              listPath={erpModulePath('timesheets', 'timesheets')}
              action={
                canCreate && (
                  <NewButton
                    noun="timesheet"
                    to={`${erpModulePath('timesheets', 'timesheets')}?new=1`}
                  />
                )
              }
            >
              <EmptyStatePresentational
                icon={ClipboardListIcon}
                title={canCreate ? 'Create your first timesheet' : 'No timesheets yet'}
                description="Each timesheet covers one pay period; its hours are logged here, day by day."
              >
                {canCreate && (
                  <NewButton
                    noun="timesheet"
                    to={`${erpModulePath('timesheets', 'timesheets')}?new=1`}
                  />
                )}
              </EmptyStatePresentational>
            </FirstVisitOrArchived>
          ) : (
            <ErpStack
              as="form"
              ref={formRef}
              noValidate
              aria-label="Weekly hours"
              onSubmit={(event) => {
                event.preventDefault();
                void handleSaveHours();
              }}
            >
              {sheets.error && !sheets.data && (
                <LoadFailed what="timesheets" error={sheets.error} onRetry={sheets.reload} />
              )}
              {projects.error && !projects.data && (
                <LoadFailed what="projects" error={projects.error} onRetry={projects.reload} />
              )}
              <ErpGrid min="14rem" fit>
                <Field
                  label="Timesheet"
                  dense
                  required
                  className="min-w-0"
                  {...(lockHint ? { hint: lockHint } : {})}
                >
                  <select
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={selectedSheetId}
                    disabled={sheetsLoading || busy !== null}
                    aria-busy={sheetsLoading}
                    onChange={(e) => setSelectedSheetId(e.target.value)}
                  >
                    <option value="">
                      {sheetsLoading ? 'Loading timesheets…' : 'Select timesheet…'}
                    </option>
                    {sheetRows.map((s) => (
                      <option key={String(s.id)} value={String(s.id)}>
                        {sheetOptionLabel(s, sheetOwners.get(String(s['employee_id'] ?? '')))}
                      </option>
                    ))}
                  </select>
                </Field>
                <Field label="Project (optional)" dense className="min-w-0">
                  <select
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={projectId}
                    disabled={busy !== null}
                    onChange={(e) => setProjectId(e.target.value)}
                  >
                    <option value="">General / no project</option>
                    {(projects.data?.items ?? []).map((p) => (
                      <option key={String(p.id)} value={String(p.id)}>
                        {String(p['name'] ?? p.id)}
                      </option>
                    ))}
                  </select>
                </Field>
              </ErpGrid>

              {rejectionReason && (
                <p
                  role="status"
                  className={cn(chromeText.sm, 'm-0 whitespace-pre-wrap wrap-anywhere text-ink2')}
                >
                  <strong>Reviewer feedback</strong> {rejectionReason}
                </p>
              )}

              <ErpToolbar
                label="Week and workdays"
                start={
                  <PeriodStepper
                    label={weekRange}
                    unit="week"
                    onToday={() => {
                      if (!busy)
                        setWeeks((previous) => ({ ...previous, [selectedSheetId]: today }));
                    }}
                    todayLabel="Current week"
                    onStep={(step) =>
                      setWeeks((previous) => ({
                        ...previous,
                        [selectedSheetId]: addDays(week.first, step * 7),
                      }))
                    }
                    canStepBack={busy === null && week.previous}
                    canStepForward={busy === null && week.next}
                  />
                }
                end={
                  <div className="flex flex-wrap items-center gap-2">
                    <TextInput
                      aria-label="Hours per blank workday"
                      type="number"
                      min="0"
                      max={MAX_DAY_HOURS}
                      step="0.25"
                      value={dailyHours}
                      className="w-20"
                      disabled={!canLog}
                      onChange={(event) => setDailyHours(event.target.value)}
                    />
                    <Btn
                      type="button"
                      variant="quiet"
                      disabled={
                        !canLog ||
                        !entries.data ||
                        entries.loading ||
                        !!entries.error ||
                        entries.data.truncated ||
                        !blankWorkdays.length ||
                        Number(dailyHours) <= 0 ||
                        !!dayHoursError(dailyHours)
                      }
                      onClick={() =>
                        setHoursByDay((previous) => ({
                          ...previous,
                          ...Object.fromEntries(
                            blankWorkdays.map(({ date }) => [date, dailyHours]),
                          ),
                        }))
                      }
                    >
                      Fill blank workdays
                    </Btn>
                  </div>
                }
              />
              <ErpGrid min="5rem" fit role="group" label="Hours per day">
                {shownDays.map((day) => {
                  const error = dayHoursError(hoursByDay[day.date]);
                  return (
                    <Field
                      key={day.date}
                      label={`${day.label} (${dayRangeLabel(day.date, day.date)})`}
                      dense
                      className="min-w-0"
                      {...(error ? { error } : {})}
                    >
                      <TextInput
                        type="number"
                        inputMode="decimal"
                        autoComplete="off"
                        min="0"
                        max={String(MAX_DAY_HOURS)}
                        step="0.25"
                        placeholder="0"
                        className="erp-num"
                        readOnly={!canLog}
                        value={hoursByDay[day.date] ?? ''}
                        onChange={(e) =>
                          setHoursByDay((prev) => ({ ...prev, [day.date]: e.target.value }))
                        }
                      />
                    </Field>
                  );
                })}
              </ErpGrid>

              <ErpToolbar
                label="Week actions"
                start={
                  <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
                    Pending{' '}
                    <strong className="erp-num font-semibold text-ink">
                      {hoursLabel(totalHours(toLog))}
                    </strong>
                    {entries.data && (
                      <>
                        {' '}
                        · Logged {hoursLabel(totalHours(loggedThisWeek))}
                        {entries.data.truncated ? '+' : ''}
                      </>
                    )}
                  </p>
                }
                end={
                  <>
                    {weekendNames && (
                      <ErpSwitch
                        checked={showWeekend}
                        disabled={busy !== null}
                        onChange={setShowWeekend}
                        label="Weekend"
                        hint={`Show ${weekendNames}`}
                      />
                    )}
                    <Btn
                      type="submit"
                      variant="ghost"
                      disabled={logDisabled}
                      loading={busy === 'log'}
                    >
                      {busy === 'log' ? 'Saving…' : 'Log entered hours'}
                    </Btn>
                  </>
                }
              />
            </ErpStack>
          )}
        </ErpSection>
      </SplitView>
      {prompt}
    </ErpPage>
  );
}
