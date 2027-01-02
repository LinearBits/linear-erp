import { useId, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { ErpSection } from '@erp/components/PageKit';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import {
  copiesText,
  defaultNextDate,
  firstOfNextMonth,
  FREQUENCIES,
  scheduleSummary,
  type ScheduleDraft,
} from '../lib/journalSchedule';
import { financePath, journalPath } from '../lib/links';
import { Notice } from './Notice';
import type { JournalScheduleState } from './useJournalSchedule';

const LINK = cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline');

/** The day a journal reverses, and how it repeats, as fields. */
export function JournalScheduleFields({
  schedule,
  problems,
  journalDate,
  today,
  canRepeat,
  canPost,
  canReverse = true,
  onChange,
}: {
  readonly schedule: ScheduleDraft;
  readonly problems: JournalScheduleState['problems'];
  readonly journalDate: string;
  readonly today: string;
  readonly canRepeat: boolean;
  readonly canPost: boolean;
  /** False once the journal is reversed. */
  readonly canReverse?: boolean;
  readonly onChange: (patch: Partial<ScheduleDraft>) => void;
}) {
  const postId = useId();
  const setFrequency = (value: string) => {
    const frequency = FREQUENCIES.find((f) => f.value === value)?.value ?? '';
    onChange(
      frequency
        ? { frequency, nextDate: defaultNextDate(journalDate, frequency), lastAmount: 0 }
        : { frequency: '', nextDate: '', endDate: '', autoPost: false, lastAmount: 0 },
    );
  };
  const nextMonth = firstOfNextMonth(journalDate);
  const previewable = schedule.frequency && !problems.nextDate && !problems.endDate;
  return (
    <div className="flex flex-col gap-[var(--erp-gap,0.5rem)]">
      <div className="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-2 lg:grid-cols-4">
        {canReverse && (
          <Field
            label="Reverse it on"
            dense
            error={problems.reverseOn}
            hint="Leave empty to keep it in the books."
          >
            <TextInput
              type="date"
              value={schedule.reverseOn}
              onChange={(e) => onChange({ reverseOn: e.target.value })}
            />
          </Field>
        )}
        {canRepeat && (
          <Field label="Repeats" dense>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={schedule.frequency}
              onChange={(e) => setFrequency(e.target.value)}
            >
              <option value="">Does not repeat</option>
              {FREQUENCIES.map((f) => (
                <option key={f.value} value={f.value}>
                  {f.label}
                </option>
              ))}
            </select>
          </Field>
        )}
        {canRepeat && schedule.frequency && (
          <>
            <Field label="Next copy on" dense required error={problems.nextDate}>
              <TextInput
                type="date"
                value={schedule.nextDate}
                onChange={(e) => onChange({ nextDate: e.target.value, lastAmount: 0 })}
              />
            </Field>
            <Field
              label="Last date"
              dense
              error={problems.endDate}
              hint="Leave empty to repeat until you stop it."
            >
              <TextInput
                type="date"
                value={schedule.endDate}
                onChange={(e) => onChange({ endDate: e.target.value, lastAmount: 0 })}
              />
            </Field>
          </>
        )}
      </div>
      {canReverse && nextMonth && schedule.reverseOn !== nextMonth && (
        <Btn
          size="sm"
          variant="quiet"
          className="self-start"
          onClick={() => onChange({ reverseOn: nextMonth })}
        >
          Reverse on the first of next month
        </Btn>
      )}
      {canRepeat && schedule.frequency && canPost && (
        <label htmlFor={postId} className={cn(chromeText.sm, 'flex items-start gap-2 text-ink2')}>
          <input
            id={postId}
            type="checkbox"
            className="mt-0.5 size-4 accent-[var(--accent)]"
            checked={schedule.autoPost}
            onChange={(e) => onChange({ autoPost: e.target.checked })}
          />
          <span>
            Post each copy by itself. Without this, copies wait as drafts. It starts once this
            journal is posted; a closed period or an approval still holds a copy back.
          </span>
        </label>
      )}
      {previewable && (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          {copiesText(schedule, journalDate, today)}
        </p>
      )}
    </div>
  );
}

/**
 * The schedule of a journal that is no longer a draft, saved on its own. A
 * module's own journal has none, and a copy only its reversal day.
 */
export function JournalScheduleSection({
  journalId,
  record,
  state,
  today,
  money,
  canRepeat,
  canPost,
}: {
  readonly journalId: string;
  readonly record: ErpRecord;
  readonly state: JournalScheduleState;
  readonly today: string;
  readonly money: (value: number) => string;
  readonly canRepeat: boolean;
  readonly canPost: boolean;
}) {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const status = String(record['status'] ?? '');
  const journalDate = String(record['journal_date'] ?? '').slice(0, 10);
  const sourceId =
    typeof record['recurring_source_id'] === 'string' ? record['recurring_source_id'] : '';
  const problem = typeof record['schedule_problem'] === 'string' ? record['schedule_problem'] : '';
  const live = status === 'posted' || status === 'pending';
  const canEditRepeat =
    canRepeat && !sourceId && (live || (status === 'reversed' && state.stored.reverseOn !== ''));
  const canEditReverse = live && canPost;
  const editable = canEditRepeat || canEditReverse;
  const summary = scheduleSummary(state.stored, status);
  if (record['is_auto_generated'] === true || record['dedupe_key']) return null;
  if (!editable && summary.length === 0 && !sourceId && !problem) return null;

  const save = async () => {
    if (Object.keys(state.problems).length > 0) {
      setError('Fix the dates marked above.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await state.save(journalId, Number(record['total_debit'] ?? 0), true);
      invalidateErpResources('entity:JournalEntry:');
      invalidateErpResources('fn:getJournalSchedules:');
      toast.push('Schedule saved', 'success');
      setOpen(false);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The schedule was not saved.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpSection title="Repeat and reverse" padded>
      <div className="flex flex-col gap-[var(--erp-gap,0.5rem)]">
        {problem && <Notice>{problem}</Notice>}
        {sourceId && (
          <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
            A copy of{' '}
            <Link className={LINK} to={journalPath(sourceId)}>
              a repeating journal
            </Link>
            .
          </p>
        )}
        {!open && (
          <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
            {summary.join(' ') || 'It does not repeat or reverse by itself.'}
            {state.stored.lastAmount > 0 &&
              ` The last copy is for ${money(state.stored.lastAmount)}.`}{' '}
            <Link className={LINK} to={financePath('recurring-journals')}>
              All repeating journals
            </Link>
          </p>
        )}
        {open && (
          <JournalScheduleFields
            schedule={state.schedule}
            problems={state.problems}
            journalDate={journalDate}
            today={today}
            canRepeat={canEditRepeat}
            canPost={canPost}
            canReverse={canEditReverse}
            onChange={state.change}
          />
        )}
        {error && <Notice>{error}</Notice>}
        {editable && (
          <div className="flex gap-2">
            {open ? (
              <>
                <Btn
                  size="sm"
                  variant="primary"
                  loading={busy}
                  disabled={busy || !state.dirty}
                  onClick={() => void save()}
                >
                  {busy ? 'Saving…' : 'Save'}
                </Btn>
                <Btn
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => {
                    state.reset();
                    setError(null);
                    setOpen(false);
                  }}
                >
                  Keep as it was
                </Btn>
              </>
            ) : (
              <Btn size="sm" variant="ghost" onClick={() => setOpen(true)}>
                {summary.length > 0 ? 'Change' : 'Set it up'}
              </Btn>
            )}
          </div>
        )}
      </div>
    </ErpSection>
  );
}

/** Spreads a cost paid up front over months: fills the lines, the repeat, and its last amount. */
export function SpreadFields({
  onSpread,
}: {
  /** Applies the spread and answers with why it cannot, or null. */
  readonly onSpread: (total: string, months: string) => string | null;
}) {
  const [total, setTotal] = useState('');
  const [months, setMonths] = useState('12');
  const [error, setError] = useState<string | null>(null);
  return (
    <form
      aria-label="Spread a prepaid cost"
      className="mt-2 flex flex-wrap items-end gap-[var(--erp-gap,0.5rem)]"
      onSubmit={(e) => {
        e.preventDefault();
        setError(onSpread(total, months));
      }}
    >
      <Field label="Total paid" dense error={error ?? undefined}>
        <TextInput
          inputMode="decimal"
          value={total}
          placeholder="1200.00"
          onChange={(e) => setTotal(e.target.value)}
        />
      </Field>
      <Field label="Over how many months" dense>
        <TextInput inputMode="numeric" value={months} onChange={(e) => setMonths(e.target.value)} />
      </Field>
      <Btn size="sm" type="submit" variant="ghost">
        Work out the parts
      </Btn>
    </form>
  );
}
