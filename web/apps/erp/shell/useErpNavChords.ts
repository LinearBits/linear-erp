import { useMemo } from 'react';
import { availableNavChords, type ErpNavChord } from '@erp/kit/navChords';
import { useNavChords, type NavChordState } from './useNavChords';

export interface ErpNavChordState extends NavChordState {
  readonly chords: readonly ErpNavChord[];
}

/** `g` + letter navigation to the ERP screens this viewer can open. */
export function useErpNavChords(
  visibleModuleIds: ReadonlySet<string> | null,
  enabled: boolean = true,
): ErpNavChordState {
  const chords = useMemo(() => availableNavChords(visibleModuleIds), [visibleModuleIds]);
  const state = useNavChords(chords, enabled);
  return { ...state, chords };
}
