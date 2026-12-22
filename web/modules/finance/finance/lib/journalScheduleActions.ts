import type { ErpActionInput, ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { defaultNextDate, FREQUENCIES, type Frequency } from './journalSchedule';

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');
const dateOf = (record: ErpRecord) => text(record['journal_date']).slice(0, 10);

/** A journal a person wrote; a module's own is changed through its document. */
export const isManualJournal = (record: ErpRecord): boolean =>
  record['is_auto_generated'] !== true && !text(record['dedupe_key']);

export const reverseJournalOn = (record: ErpRecord, input: ErpActionInput) =>
  callErpFunction('reverseJournal', {
    journal_id: record.id,
    ...(text(input.value) ? { reversal_date: text(input.value) } : {}),
    ...(input.reason ? { reason: input.reason } : {}),
  });

const MANUAL_FIELDS = ['is_auto_generated', 'dedupe_key'];

/** Repeating a journal, stopping that, and having one reverse itself later. */
export const JOURNAL_SCHEDULE_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'repeat',
    label: 'Repeat',
    from: ['draft', 'pending', 'posted'],
    permission: 'journalentry:edit',
    confirm:
      'Writes a copy of this journal for each period from now on, as a draft for you to post. Open the journal to pick the dates or have copies posted by themselves.',
    input: {
      key: 'frequency',
      label: 'How often',
      type: 'enum',
      required: true,
      options: FREQUENCIES,
      defaultValue: 'monthly',
    },
    run: (record, input) =>
      callErpFunction('setJournalRecurrence', {
        journal_id: record.id,
        frequency: text(input.value),
        next_date: defaultNextDate(dateOf(record), text(input.value) as Frequency),
      }),
    done: 'Journal repeats',
    when: (record) =>
      isManualJournal(record) &&
      record['is_recurring'] !== true &&
      !text(record['recurring_source_id']),
    whenFields: [...MANUAL_FIELDS, 'is_recurring', 'recurring_source_id', 'journal_date'],
    unavailableReason: 'Only a journal written by hand that does not repeat yet can be repeated.',
  },
  {
    id: 'stop-repeat',
    label: 'Stop repeating',
    permission: 'journalentry:edit',
    confirm: 'No more copies are written. The copies there are stay as they are.',
    run: (record) => callErpFunction('stopJournalRecurrence', { journal_id: record.id }),
    done: 'Journal no longer repeats',
    when: (record) => record['is_recurring'] === true,
    whenFields: ['is_recurring'],
    unavailableReason: 'This journal does not repeat.',
  },
  {
    id: 'reverse-later',
    label: 'Reverse later',
    from: ['posted'],
    permission: 'journalentry:create',
    confirm: 'The journal reverses by itself on the day below. Leave the day empty to cancel that.',
    input: { key: 'auto_reverse_on', label: 'Reverse it on', type: 'date' },
    run: (record, input) =>
      callErpFunction('setJournalReversalDate', {
        journal_id: record.id,
        reverse_on: text(input.value),
      }),
    done: 'Reversal day saved',
    when: isManualJournal,
    whenFields: MANUAL_FIELDS,
    unavailableReason: 'A module’s journal is undone from its own document.',
  },
];
