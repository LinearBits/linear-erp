import { useMemo, useState } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { draftFromPromotion, sameRules, type RulesDraft } from '../lib/promotionRules';

/** A read of the promotion from after `saved`: another record whose `updated_at` moved on (or is unknown). */
function readSince(record: ErpRecord | undefined, saved: ErpRecord): boolean {
  if (record === saved) return false;
  const at = record?.['updated_at'];
  return at === undefined || at === null || at !== saved['updated_at'];
}

/**
 * The rules being edited over the stored promotion. A saved draft stays on
 * screen until the promotion is read again after the save (a new
 * `updated_at`), so the editor never shows the rules from before the save
 * while the new ones load, even when a read started before the save lands
 * during it. An edit made while the save was in flight is kept and stays
 * unsaved. `dirty` compares the draft with the stored rules, so an edit put
 * back by hand is not a change.
 */
export function useRulesDraft(record: ErpRecord | undefined) {
  const stored = useMemo(() => (record ? draftFromPromotion(record) : null), [record]);
  const [draft, setDraft] = useState<RulesDraft | null>(null);
  const [savedOver, setSavedOver] = useState<{
    readonly record: ErpRecord;
    readonly draft: RulesDraft;
  } | null>(null);
  if (savedOver !== null && readSince(record, savedOver.record)) {
    setSavedOver(null);
    if (draft === savedOver.draft) setDraft(null);
  }
  const holding = savedOver !== null && draft === savedOver.draft;
  return {
    current: draft ?? stored,
    dirty: draft !== null && !holding && (stored === null || !sameRules(draft, stored)),
    edit: (next: RulesDraft) => {
      setDraft(next);
      setSavedOver(null);
    },
    discard: () => {
      setDraft(null);
      setSavedOver(null);
    },
    /** The save of `sent` over the promotion as read (`over`) went through. */
    saved: (over: ErpRecord, sent: RulesDraft) => setSavedOver({ record: over, draft: sent }),
  };
}
