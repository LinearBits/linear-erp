import {
  flushOnUnload,
  listProjects,
  loadInitialDoc,
  startAutosave,
  type AutosaveHandle,
  type TabConflict,
} from '../store/persistence';
import { duplicateName } from '../store/projectActions';
import { useProjectStore } from '../store/projectStore';

/**
 * The studio's lifetime state, shared by every studio page: the open project
 * loads once, autosave runs from then until the tab closes (as it did in the
 * standalone app), and a clash with another tab is reported to whichever
 * page is showing.
 */

export interface ConflictState {
  readonly conflict: TabConflict | null;
  readonly keepFailed: boolean;
}

let autosave: AutosaveHandle | null = null;
let booted = false;
let state: ConflictState = { conflict: null, keepFailed: false };
const listeners = new Set<() => void>();

function publish(next: ConflictState): void {
  state = next;
  for (const listener of listeners) listener();
}

/**
 * Loads the last project and starts autosave the first time a studio page
 * renders. True only for that first call, the standalone app's fresh load.
 */
export function bootStudio(): boolean {
  if (booted) return false;
  booted = true;
  useProjectStore.getState().loadDoc(loadInitialDoc());
  const handle = startAutosave();
  autosave = handle;
  // A clash the last visit left unresolved is raised before anyone listens.
  const raised = handle.conflict();
  if (raised) publish({ conflict: raised, keepFailed: false });
  handle.subscribeConflict((conflict) => publish({ conflict, keepFailed: false }));
  window.addEventListener('beforeunload', (event) => flushOnUnload(handle, event));
  window.addEventListener('pagehide', () => handle.flush());
  return true;
}

export function studioAutosave(): AutosaveHandle | null {
  return autosave;
}

export function conflictState(): ConflictState {
  return state;
}

export function subscribeConflictState(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * The tab-conflict banner's two ways out. `onGone` runs when the project was
 * deleted elsewhere and the dashboard should show instead.
 */
export function resolveConflict(choice: 'reload' | 'keep', onGone: () => void): boolean {
  const handle = autosave;
  if (!handle) return false;
  if (choice === 'reload') {
    if (!handle.reloadStored()) onGone();
    return true;
  }
  const conflict = state.conflict;
  if (!conflict) return false;
  const { name } = useProjectStore.getState().meta;
  const copyName =
    conflict.kind === 'changed'
      ? duplicateName(
          name,
          listProjects().map((summary) => summary.name),
        )
      : name;
  const kept = handle.keepMine(copyName);
  if (!kept) publish({ ...state, keepFailed: true });
  return kept;
}
