import { useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { callErpFunction, createEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import {
  draftProblems,
  entriesPayload,
  journalTotals,
  postProblems,
  type AccountRef,
  type JournalLineDraft,
} from '../lib/journalDraft';
import { journalPostHeld } from '../lib/approvalHold';
import { LEDGER_CACHES } from '../lib/ledgerCaches';
import type { JournalHeader } from './JournalParts';
import type { JournalScheduleState } from './useJournalSchedule';

type JournalAction = 'save' | 'post' | 'cancel';

/**
 * Saving, posting (`postJournal`), and cancelling the journal being written.
 * A new journal is created as a draft first and opened (`onCreated`), so a
 * post that fails is retried on that draft rather than duplicated.
 */
export function useJournalActions({
  journalId,
  updatedAt,
  header,
  lines,
  accounts,
  inactive,
  decimals,
  schedule,
  onSaved,
  onCreated,
  onCancelled,
}: {
  readonly journalId: string;
  /** The saved journal's `updated_at`, guarding against overwriting a newer edit. */
  readonly updatedAt: string;
  readonly header: JournalHeader;
  readonly lines: readonly JournalLineDraft[];
  readonly accounts: ReadonlyMap<string, AccountRef>;
  readonly inactive: ReadonlySet<string>;
  readonly decimals: number;
  readonly schedule: JournalScheduleState;
  readonly onSaved: () => void;
  readonly onCreated: (id: string) => void;
  readonly onCancelled: () => void;
}) {
  const toast = useToast();
  // The version this hook last saved, until the journal read again catches up.
  const lastSaved = useRef<{ readonly read: string; readonly saved: string } | null>(null);
  const expectedAt = () =>
    (lastSaved.current?.read === updatedAt ? lastSaved.current.saved : updatedAt) || undefined;
  const remember = (record: Record<string, unknown>) => {
    const saved = record['updated_at'];
    lastSaved.current = typeof saved === 'string' && saved ? { read: updatedAt, saved } : null;
  };
  const [busy, setBusy] = useState<JournalAction | null>(null);
  const inFlight = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const postBlockers = postProblems(header, lines, decimals, inactive);

  const save = async (): Promise<string | null> => {
    const problems = [
      ...draftProblems(header, lines, decimals, inactive),
      ...Object.values(schedule.problems),
    ];
    if (problems.length > 0) {
      setError(problems.join(' '));
      return null;
    }
    const payload: Record<string, unknown> = {
      journal_date: header.journal_date,
      description: header.description.trim(),
      reference_number: header.reference_number.trim(),
      journal_type: header.type,
      entries: entriesPayload(lines, accounts, decimals),
      auto_reverse_on: schedule.schedule.reverseOn || null,
    };
    if (!journalId) {
      const created = await createEntity('JournalEntry', { ...payload, status: 'draft' });
      return typeof created.id === 'string' ? created.id : null;
    }
    remember(await updateEntity('JournalEntry', journalId, payload, expectedAt()));
    return journalId;
  };

  const run = async (kind: 'save' | 'post') => {
    if (inFlight.current) return;
    setError(null);
    if (kind === 'post' && postBlockers.length > 0) {
      setError(postBlockers.join(' '));
      return;
    }
    inFlight.current = true;
    setBusy(kind);
    try {
      const id = await save();
      if (!id) return;
      invalidateErpResources('entity:JournalEntry:');
      onSaved();
      if (id !== journalId) {
        schedule.adopt(id);
        onCreated(id);
      }
      await schedule.save(id, journalTotals(lines, decimals).debit, false);
      invalidateErpResources('entity:JournalEntry:');
      if (kind === 'post') {
        const result = await callErpFunction<Record<string, unknown>>('postJournal', {
          journal_id: id,
        });
        const pending = journalPostHeld(result);
        for (const prefix of LEDGER_CACHES) invalidateErpResources(prefix);
        toast.push(pending ? 'Journal sent for approval' : 'Journal posted', 'success');
      } else {
        toast.push('Draft saved', 'success');
      }
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The journal was not saved.');
    } finally {
      inFlight.current = false;
      setBusy(null);
    }
  };

  const cancelDraft = async () => {
    if (!journalId || inFlight.current) return;
    inFlight.current = true;
    setBusy('cancel');
    setError(null);
    try {
      remember(
        await updateEntity('JournalEntry', journalId, { status: 'cancelled' }, expectedAt()),
      );
      invalidateErpResources('entity:JournalEntry:');
      toast.push('Draft cancelled', 'success');
      onCancelled();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The draft was not cancelled.');
    } finally {
      inFlight.current = false;
      setBusy(null);
    }
  };

  return { busy, error, postBlockers, run, cancelDraft } as const;
}
