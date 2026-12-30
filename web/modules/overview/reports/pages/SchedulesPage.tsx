import { useEffect, useRef, useState } from 'react';
import {
  CalendarClockIcon,
  CopyIcon,
  HistoryIcon,
  LayoutTemplateIcon,
  PencilIcon,
  PlusIcon,
  SendIcon,
  Trash2Icon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  Chip,
  cn,
  EmptyStatePresentational,
  INPUT_CLS,
  Notice,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { countOf } from '@erp/kit/format';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  draftFrom,
  newDraft,
  onItsWay,
  reportLabel,
  runOutcome,
  whenLabel,
  type ReportChoice,
  type Schedule,
  type ScheduleDraft,
  type SchedulesPageData,
} from '../lib/schedules';
import { draftFromPreset } from '../lib/schedulePresets';
import { RunOutcome, ScheduleRunsSheet } from '../components/ScheduleRuns';
import { ScheduleSheet } from '../components/ScheduleSheet';
import { useQueryPatch } from '../hooks/useReportParams';
import { useSchedulePresets } from '../hooks/useSchedulePresets';

const RECHECK_MS = 3000;
const NEW = 'new';
const NO_REPORTS: readonly ReportChoice[] = [];

const said = (err: unknown, fallback: string) =>
  err instanceof Error && err.message ? err.message : fallback;

function ScheduleRow({
  schedule,
  reports,
  canEdit,
  emailReady,
  busy,
  onActive,
  onSend,
  onEdit,
  onDuplicate,
  onHistory,
  onDelete,
}: {
  readonly schedule: Schedule;
  readonly reports: readonly ReportChoice[];
  readonly canEdit: boolean;
  readonly emailReady: boolean;
  readonly busy: boolean;
  readonly onActive: (active: boolean) => void;
  readonly onSend: () => void;
  readonly onEdit: () => void;
  readonly onDuplicate?: (() => void) | undefined;
  readonly onHistory: () => void;
  readonly onDelete: () => void;
}) {
  const { name } = schedule;
  return (
    <li className="space-y-1.5 px-[var(--erp-panel-pad,0.75rem)] py-3">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-1.5">
        <div className="min-w-0 flex-1 basis-60">
          <h3 className={cn(chromeText.sm, 'm-0 flex flex-wrap items-center gap-2 text-ink')}>
            <span className="min-w-0 break-words font-semibold">{name}</span>
            {!schedule.active && (
              <Chip tone="muted" icon={null}>
                Paused
              </Chip>
            )}
          </h3>
          <p className={cn(chromeText.sm, 'm-0 text-ink2')}>{reportLabel(schedule, reports)}</p>
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            {`${whenLabel(schedule)} (${schedule.time_zone})`}
            {schedule.next_run_at && (
              <>
                {' · next '}
                <Timestamp value={schedule.next_run_at} className="tabular-nums" />
              </>
            )}
          </p>
          <p className={cn(chromeText.xs, 'm-0 break-all text-ink3')} title="Who gets the email">
            {`To ${schedule.recipients.join(', ')}`}
          </p>
          {schedule.runs_as && (
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              {`Shows what ${schedule.runs_as} may see`}
            </p>
          )}
        </div>
        {canEdit && (
          <ErpSwitch
            label="On"
            accessibleLabel={`On: send ${name} on schedule`}
            checked={schedule.active}
            disabled={busy}
            onChange={onActive}
          />
        )}
      </div>
      {schedule.last_run && <RunOutcome run={schedule.last_run} />}
      <div className="flex flex-wrap items-center gap-1.5">
        {canEdit && (
          <>
            <Btn
              size="xs"
              variant="quiet"
              disabled={busy || !emailReady}
              icon={<SendIcon aria-hidden="true" className="size-3" />}
              aria-label={`Send ${name} now`}
              onClick={onSend}
            >
              Send now
            </Btn>
            <Btn
              size="xs"
              variant="quiet"
              disabled={busy}
              icon={<PencilIcon aria-hidden="true" className="size-3" />}
              aria-label={`Change ${name}`}
              onClick={onEdit}
            >
              Change
            </Btn>
            {onDuplicate && (
              <Btn
                size="xs"
                variant="quiet"
                disabled={busy}
                icon={<CopyIcon aria-hidden="true" className="size-3" />}
                aria-label={`Duplicate ${name}`}
                onClick={onDuplicate}
              >
                Duplicate
              </Btn>
            )}
          </>
        )}
        <Btn
          size="xs"
          variant="quiet"
          icon={<HistoryIcon aria-hidden="true" className="size-3" />}
          aria-label={`Past emails of ${name}`}
          onClick={onHistory}
        >
          Past emails
        </Btn>
        {canEdit && (
          <Btn
            size="xs"
            variant="quiet"
            disabled={busy}
            icon={<Trash2Icon aria-hidden="true" className="size-3" />}
            aria-label={`Delete ${name}`}
            onClick={onDelete}
          >
            Delete
          </Btn>
        )}
      </div>
    </li>
  );
}

type Asked =
  | { readonly what: 'send'; readonly schedule: Schedule; readonly requestId: string }
  | { readonly what: 'delete'; readonly schedule: Schedule };

/**
 * `/erp/reports/schedules`: reports the company sends by email at set times.
 * `?new=<report>` opens a new schedule of that report (each report screen
 * links here). A schedule shows what the person who saved it last may see.
 */
export default function SchedulesPage() {
  const can = useErpCan();
  const canEdit = can('reports:export');
  const toast = useToast();
  const [params, update] = useQueryPatch();
  const page = useErpResource('fn:listReportSchedules:', (signal) =>
    callErpFunction<SchedulesPageData>('listReportSchedules', {}, signal),
  );
  const { data, reload, updatedAt } = page;
  const [editing, setEditing] = useState<ScheduleDraft | null>(null);
  const [history, setHistory] = useState<Schedule | null>(null);
  const [asked, setAsked] = useState<Asked | null>(null);
  const [busy, setBusy] = useState(false);
  const acting = useRef(false);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('');
  const linked = params.get(NEW);
  const canAdd = canEdit && (data?.reports.length ?? 0) > 0;
  const term = query.trim().toLowerCase();
  const visible = (data?.schedules ?? []).filter((schedule) => {
    if (filter === 'active' && !schedule.active) return false;
    if (filter === 'paused' && schedule.active) return false;
    if (filter === 'failed' && (!schedule.last_run || runOutcome(schedule.last_run).tone !== 'bad'))
      return false;
    return (
      !term ||
      [
        schedule.name,
        reportLabel(schedule, data?.reports ?? NO_REPORTS),
        ...schedule.recipients,
      ].some((text) => text.toLowerCase().includes(term))
    );
  });

  const sending = data?.schedules.some((s) => onItsWay(s.last_run, Date.now())) === true;
  useEffect(() => {
    if (!sending) return undefined;
    const timer = window.setTimeout(reload, RECHECK_MS);
    return () => window.clearTimeout(timer);
  }, [sending, updatedAt, reload]);

  const add = (report: string | null) => {
    if (data) setEditing(newDraft(crypto.randomUUID(), report, data));
  };
  useEffect(() => {
    if (linked === null || !data) return;
    if (canAdd) setEditing(newDraft(crypto.randomUUID(), linked, data));
    update({ [NEW]: null });
  }, [linked, data, canAdd, update]);

  const act = async (work: () => Promise<unknown>, done: string, failed: string) => {
    if (acting.current) return;
    acting.current = true;
    setBusy(true);
    try {
      await work();
      toast.push(done, 'success');
      setAsked(null);
    } catch (err) {
      toast.push(said(err, failed), 'error');
    } finally {
      acting.current = false;
      setBusy(false);
      reload();
    }
  };

  const setActive = (schedule: Schedule, active: boolean) =>
    void act(
      () => callErpFunction('setReportScheduleActive', { id: schedule.id, active }),
      active ? `${schedule.name} is on.` : `${schedule.name} is paused.`,
      'Could not change the schedule.',
    );

  const confirmed = () => {
    if (asked?.what === 'send')
      void act(
        () =>
          callErpFunction('sendReportSchedule', {
            id: asked.schedule.id,
            request_id: asked.requestId,
          }),
        `${asked.schedule.name} is on its way.`,
        'Could not send the report.',
      );
    if (asked?.what === 'delete')
      void act(
        () => callErpFunction('deleteReportSchedule', { id: asked.schedule.id }),
        'Schedule deleted.',
        'Could not delete the schedule.',
      );
  };

  const presets = useSchedulePresets({
    reports: data?.reports ?? NO_REPORTS,
    onPick: ({ payload }) => {
      if (!data) return;
      const blank = newDraft(crypto.randomUUID(), payload.report, data);
      setEditing(draftFromPreset(payload, blank, data.reports));
    },
  });

  const addButton = canAdd && (
    <>
      {presets.any && (
        <Btn
          icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
          aria-haspopup="dialog"
          onClick={presets.open}
        >
          Ready schedules
        </Btn>
      )}
      <Btn
        variant="primary"
        icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
        onClick={() => add(null)}
      >
        New schedule
      </Btn>
    </>
  );

  return (
    <ErpPage
      size="full"
      icon={CalendarClockIcon}
      eyebrow="Reports"
      title="Email schedules"
      description="Reports that go out by email at set times, to the people you choose."
      actions={
        <>
          {addButton}
          <RefreshButton loading={page.loading} onClick={reload} updatedAt={updatedAt} />
        </>
      }
    >
      {!data && page.error ? (
        <LoadFailed title="Could not load the schedules." error={page.error} onRetry={reload} />
      ) : !data ? (
        <Skeleton className="h-56 w-full max-w-4xl" />
      ) : (
        <ErpStack className="max-w-4xl">
          {page.data && page.lastError && (
            <RefreshFailed
              quiet
              what="the schedules"
              error={page.lastError}
              onRetry={page.reload}
            />
          )}
          {!data.email_ready && (
            <Notice
              badge="Email is off"
              badgeTone="warning"
              title="Nothing can be sent yet"
              description="Email is not set up on this server. You can prepare schedules; they go out once whoever runs the server sets up email."
            />
          )}
          {data.schedules.length === 0 ? (
            <EmptyStatePresentational
              icon={CalendarClockIcon}
              title={canAdd ? 'Set up your first email schedule' : 'No email schedules yet'}
              description={
                canAdd
                  ? 'Pick a report, who gets it and when. Or start from a ready one, such as yesterday’s sales every morning at 7.'
                  : 'Somebody who may export reports can set one up.'
              }
            >
              {addButton}
            </EmptyStatePresentational>
          ) : (
            <ErpSection
              title="Schedules"
              description={`${countOf(data.schedules.filter((s) => s.active).length, 'schedule')} on`}
              count={visible.length}
              actions={
                <>
                  <SearchField
                    label="Search schedules"
                    placeholder="Name, report or recipient"
                    value={query}
                    onChange={setQuery}
                    onClear={() => setQuery('')}
                    className="w-56 max-w-full"
                    slashFocus
                  />
                  <select
                    aria-label="Schedule status"
                    className={cn(INPUT_CLS, 'w-auto max-w-full')}
                    value={filter}
                    onChange={(event) => setFilter(event.target.value)}
                  >
                    <option value="">All schedules</option>
                    <option value="active">On</option>
                    <option value="paused">Paused</option>
                    <option value="failed">Last delivery failed</option>
                  </select>
                </>
              }
              landmark
            >
              {visible.length === 0 ? (
                <NoMatches
                  title="No matching schedules"
                  onClear={() => {
                    setQuery('');
                    setFilter('');
                  }}
                />
              ) : (
                <ul className="m-0 list-none divide-y divide-edge/60 p-0">
                  {visible.map((schedule) => (
                    <ScheduleRow
                      key={schedule.id}
                      schedule={schedule}
                      reports={data.reports}
                      canEdit={canEdit}
                      emailReady={data.email_ready}
                      busy={busy}
                      onActive={(active) => setActive(schedule, active)}
                      onSend={() =>
                        setAsked({ what: 'send', schedule, requestId: crypto.randomUUID() })
                      }
                      onEdit={() => setEditing(draftFrom(schedule))}
                      onDuplicate={
                        data.reports.some((report) => report.id === schedule.report)
                          ? () =>
                              setEditing({
                                ...draftFrom(schedule),
                                id: crypto.randomUUID(),
                                isNew: true,
                                name: schedule.name ? `Copy of ${schedule.name}`.slice(0, 80) : '',
                                recipients: '',
                                active: false,
                              })
                          : undefined
                      }
                      onHistory={() => setHistory(schedule)}
                      onDelete={() => setAsked({ what: 'delete', schedule })}
                    />
                  ))}
                </ul>
              )}
            </ErpSection>
          )}
        </ErpStack>
      )}
      {editing && data && (
        <ScheduleSheet
          key={editing.id}
          start={editing}
          page={data}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            reload();
          }}
          onKeep={presets.keep}
        />
      )}
      {presets.dialogs}
      {history && <ScheduleRunsSheet schedule={history} onClose={() => setHistory(null)} />}
      <ConfirmDialog
        open={asked !== null}
        title={
          asked?.what === 'delete'
            ? `Delete ${asked.schedule.name}?`
            : `Send ${asked?.schedule.name ?? 'the report'} now?`
        }
        body={
          asked?.what === 'delete'
            ? 'It stops going out and its list of past emails is removed. Emails already sent stay with the people who got them.'
            : `It goes to ${asked?.schedule.recipients.join(', ') ?? ''} at once. The schedule itself does not change.`
        }
        confirmLabel={asked?.what === 'delete' ? 'Delete' : 'Send now'}
        cancelLabel="Cancel"
        tone={asked?.what === 'delete' ? 'danger' : 'primary'}
        busy={busy}
        onConfirm={confirmed}
        onClose={() => setAsked(null)}
      />
    </ErpPage>
  );
}
