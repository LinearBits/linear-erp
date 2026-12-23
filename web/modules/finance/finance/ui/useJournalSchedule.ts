import { useMemo, useState } from 'react';
import { callErpFunction } from '@erp-platform/api/client';
import type { ErpRecord } from '@erp/kit/entity';
import {
  NO_SCHEDULE,
  sameRepeat,
  sameSchedule,
  scheduleOf,
  scheduleProblems,
  type ScheduleDraft,
} from '../lib/journalSchedule';

interface Edited {
  readonly id: string;
  readonly draft: ScheduleDraft;
  /** What the server holds, as far as this page knows. */
  readonly saved: ScheduleDraft;
}

/**
 * The repeat and reversal day of the open journal: what is stored, what is
 * being changed, and saving it. A journal not saved yet keeps its schedule
 * here until it has an id to save it under.
 */
export function useJournalSchedule(
  journalId: string,
  record: ErpRecord | undefined,
  journalDate: string,
) {
  const [edited, setEdited] = useState<Edited | null>(null);
  const loaded = record?.id === journalId;
  const stored = useMemo(() => scheduleOf(loaded ? record : undefined), [loaded, record]);

  const own = edited?.id === journalId ? edited : null;
  const changed = own !== null && !sameSchedule(own.draft, own.saved);
  const schedule = own && (changed || (journalId && !loaded)) ? own.draft : stored;
  const saved = own && journalId && !loaded ? own.saved : stored;

  const change = (patch: Partial<ScheduleDraft>) =>
    setEdited({ id: journalId, draft: { ...schedule, ...patch }, saved });

  /** The journal was just created as `id`: its schedule is still to be saved. */
  const adopt = (id: string) => setEdited({ id, draft: schedule, saved: NO_SCHEDULE });

  /**
   * Saves the repeat of journal `id`, whose lines add up to `amount`. A
   * draft's reversal day is saved with the draft itself; `reversal` saves the
   * one of a journal that is no longer a draft.
   */
  const save = async (id: string, amount: number, reversal: boolean) => {
    const next: ScheduleDraft =
      schedule.lastAmount > 0 && amount !== schedule.partAmount
        ? { ...schedule, lastAmount: 0 }
        : schedule;
    if (reversal && next.reverseOn !== saved.reverseOn) {
      await callErpFunction('setJournalReversalDate', {
        journal_id: id,
        reverse_on: next.reverseOn,
      });
    }
    // Saving a draft's lines clears its last amount, so that is always sent again.
    if (!sameRepeat(next, saved) || next.lastAmount > 0) {
      await (next.frequency
        ? callErpFunction('setJournalRecurrence', {
            journal_id: id,
            frequency: next.frequency,
            next_date: next.nextDate,
            end_date: next.endDate,
            auto_post: next.autoPost,
            last_amount: next.lastAmount,
          })
        : callErpFunction('stopJournalRecurrence', { journal_id: id }));
    }
    setEdited({ id, draft: next, saved: next });
  };

  return {
    schedule,
    stored,
    dirty: !sameSchedule(schedule, saved),
    problems: scheduleProblems(schedule, journalDate),
    change,
    adopt,
    save,
    reset: () => setEdited(null),
  } as const;
}

export type JournalScheduleState = ReturnType<typeof useJournalSchedule>;
