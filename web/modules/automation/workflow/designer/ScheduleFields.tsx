import { useMemo, useState } from 'react';
import { chromeText, cn, Field, focusRing, Hint, RADIUS_CTRL, TextInput } from '@linearbits/sdk/ui';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import {
  cronOf,
  MORNING,
  readSchedule,
  scheduleWords,
  timeZones,
  WEEKDAYS,
  writeSchedule,
  type Schedule,
} from '../lib/schedules';
import type { StartSettings } from '../lib/startEvents';
import { CUSTOM_CRON_EVENT } from '../lib/stepKinds';
import { useNextRuns } from '../lib/useNextRuns';
import { ChoicePicker } from '../components/ChoicePicker';
import { MONO_CLS, SELECT_CLS } from './fieldKit';

type Every = Schedule['every'];

const EVERY: readonly { readonly value: Every; readonly label: string }[] = [
  { value: 'hour', label: 'Every hour' },
  { value: 'day', label: 'Every day' },
  { value: 'week', label: 'On days of the week' },
  { value: 'month', label: 'Once a month' },
  { value: 'custom', label: 'Written as cron' },
];

/** Every month has this day; a later one is skipped in a shorter month. */
const LAST_DAY_OF_EVERY_MONTH = 28;
const MONTH_DAYS = Array.from({ length: 31 }, (_, index) => index + 1);
/** People read a week from Monday; cron counts from Sunday. */
const FROM_MONDAY = [1, 2, 3, 4, 5, 6, 0];

function switched(every: Exclude<Every, 'custom'>, from: Schedule): Schedule {
  const time = 'time' in from ? from.time : MORNING;
  switch (every) {
    case 'hour':
      return { every, minute: 0 };
    case 'day':
      return { every, time };
    case 'week':
      return { every, days: [1, 2, 3, 4, 5], time };
    case 'month':
      return { every, day: 1, time };
  }
}

function WeekdayButtons({
  days,
  onDays,
}: {
  readonly days: readonly number[];
  readonly onDays: (days: number[]) => void;
}) {
  const toggle = (day: number) => {
    const next = days.includes(day) ? days.filter((other) => other !== day) : [...days, day];
    // A week without a day would never run.
    if (next.length > 0) onDays(next.sort((a, b) => a - b));
  };
  return (
    <div role="group" aria-label="Days" className="flex flex-wrap gap-1">
      {FROM_MONDAY.map((day) => {
        const on = days.includes(day);
        const name = WEEKDAYS[day] ?? '';
        return (
          <button
            tabIndex={0}
            key={day}
            type="button"
            aria-pressed={on}
            aria-label={name}
            onClick={() => toggle(day)}
            className={cn(
              focusRing,
              chromeText.xs,
              RADIUS_CTRL,
              'min-w-9 border px-1.5 py-1',
              on
                ? 'border-accent bg-accentbg font-medium text-accent'
                : 'border-edge text-ink2 hover:bg-panel2',
            )}
          >
            {name.slice(0, 3)}
          </button>
        );
      })}
    </div>
  );
}

/** When a scheduled workflow runs, by hour, day, week or month; cron for anything else. */
export function ScheduleFields({
  start,
  onStart,
}: {
  readonly start: StartSettings;
  readonly onStart: (patch: StartSettings) => void;
}) {
  const [asCron, setAsCron] = useState(false);
  const schedule = readSchedule(start);
  const every: Every = asCron ? 'custom' : schedule.every;
  const next = useNextRuns(cronOf(schedule), start.cronTimezone ?? '');
  const set = (chosen: Schedule) => onStart(writeSchedule(chosen));
  const zones = useMemo(
    () =>
      timeZones().map(({ zone, region }) => ({
        value: zone,
        label: zone.replaceAll('_', ' '),
        group: region,
      })),
    [],
  );
  const setZone = (zone: string) => onStart({ cronTimezone: zone || undefined });
  return (
    <>
      <Field label="How often">
        <select
          className={SELECT_CLS}
          value={every}
          onChange={(e) => {
            const chosen = e.target.value as Every;
            setAsCron(chosen === 'custom');
            if (chosen === 'custom') onStart({ event: CUSTOM_CRON_EVENT, cron: cronOf(schedule) });
            else set(switched(chosen, schedule));
          }}
        >
          {EVERY.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      </Field>
      {every === 'custom' && (
        <Field
          label="Cron schedule"
          hint={`Minute, hour, day of the month, month, day of the week. ${
            schedule.every === 'custom' ? 'Such as 30 8 * * 1-5.' : `${scheduleWords(schedule)}.`
          }`}
          error={
            next.wrong === 'schedule'
              ? 'This schedule cannot run. Check its five parts.'
              : undefined
          }
        >
          <TextInput
            className={MONO_CLS}
            value={cronOf(schedule)}
            placeholder="30 8 * * 1-5"
            onChange={(e) => onStart({ event: CUSTOM_CRON_EVENT, cron: e.target.value })}
          />
        </Field>
      )}
      {!asCron && schedule.every === 'hour' && (
        <Field label="Minutes past the hour">
          <TextInput
            type="number"
            min={0}
            max={59}
            value={String(schedule.minute)}
            onChange={(e) =>
              set({
                every: 'hour',
                minute: Math.min(Math.max(Math.trunc(Number(e.target.value)) || 0, 0), 59),
              })
            }
          />
        </Field>
      )}
      {!asCron && schedule.every === 'week' && (
        <WeekdayButtons days={schedule.days} onDays={(days) => set({ ...schedule, days })} />
      )}
      {!asCron && schedule.every === 'month' && (
        <Field
          label="Day of the month"
          hint={
            schedule.day > LAST_DAY_OF_EVERY_MONTH
              ? 'A month without this day is skipped.'
              : undefined
          }
        >
          <select
            className={SELECT_CLS}
            value={schedule.day}
            onChange={(e) => set({ ...schedule, day: Number(e.target.value) })}
          >
            {MONTH_DAYS.map((day) => (
              <option key={day} value={day}>
                {day}
              </option>
            ))}
          </select>
        </Field>
      )}
      {!asCron && 'time' in schedule && (
        <Field label="At">
          <TextInput
            type="time"
            value={schedule.time}
            onChange={(e) => {
              if (e.target.value) set({ ...schedule, time: e.target.value.slice(0, 5) });
            }}
          />
        </Field>
      )}
      <Field
        label="Time zone"
        hint="The company’s time zone when empty."
        error={
          next.wrong === 'zone' ? 'This time zone is not known. Choose one of the list.' : undefined
        }
      >
        <ChoicePicker
          label="Time zone"
          placeholder="The company’s time zone"
          value={start.cronTimezone ?? ''}
          choices={zones}
          onChange={setZone}
          onType={setZone}
          clearable
        />
      </Field>
      {next.times.length > 0 && (
        <Hint>
          The next times, by the clock of {next.zone}: {next.times.join(' · ')}
        </Hint>
      )}
      {next.failed && <LoadFailed quiet what="the next times" onRetry={next.retry} />}
    </>
  );
}
