import { useEffect, useRef } from 'react';
import type { DecisionTableRow } from '../lib/logicStudio';
import type { TableDraft } from './useTableDraft';

/**
 * Keeps the editor on the table as it is stored: opened when the page opens,
 * and again when somebody else saved it or an earlier version was put back.
 * Work that is not saved is left alone; saving it then says what happened.
 */
export function useStoredTable(
  draft: TableDraft,
  stored: DecisionTableRow | undefined,
  editable: boolean,
): void {
  const seen = useRef<DecisionTableRow | undefined>(undefined);
  useEffect(() => {
    if (!editable || seen.current === stored) return;
    seen.current = stored;
    if (draft.open && (draft.dirty || draft.id === '')) return;
    if (!stored) draft.close();
    else if (draft.id !== stored.id || draft.version !== stored.version) draft.edit(stored);
  }, [draft, stored, editable]);
}
