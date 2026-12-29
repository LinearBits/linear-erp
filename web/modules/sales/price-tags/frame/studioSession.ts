import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import {
  flushOnUnload,
  listProjects,
  loadInitialDoc,
  loadProject,
  startAutosave,
  type AutosaveHandle,
  type TabConflict,
} from '../store/persistence';
import type { ProjectDoc } from '../lib/types';
import { duplicateName } from '../store/projectActions';
import { docFromState, useProjectStore } from '../store/projectStore';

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

interface StudioSessionState {
  autosave: AutosaveHandle | null;
  booted: boolean;
  state: ConflictState;
  readonly listeners: Set<() => void>;
}

const INITIAL_CONFLICT: ConflictState = { conflict: null, keepFailed: false };
const STUDIO_SESSION_TOKEN = createRuntimeToken<StudioSessionState>(
  'erp:price-tags:studio-session',
);

function getSession(runtime: AppRuntime): StudioSessionState {
  return runtime.get(STUDIO_SESSION_TOKEN, (rt) => {
    const session: StudioSessionState = {
      autosave: null,
      booted: false,
      state: INITIAL_CONFLICT,
      listeners: new Set(),
    };
    rt.onAccountReset(() => {
      publish(session, INITIAL_CONFLICT);
    });
    return session;
  });
}

function publish(session: StudioSessionState, next: ConflictState): void {
  session.state = next;
  for (const listener of session.listeners) listener();
}

/**
 * Loads the last project and starts autosave the first time a studio page
 * renders. True only for that first call, the standalone app's fresh load.
 */
export function bootStudio(runtime: AppRuntime): boolean {
  const session = getSession(runtime);
  if (session.booted) return false;
  session.booted = true;
  useProjectStore.getState().loadDoc(loadInitialDoc(runtime));
  const handle = startAutosave(runtime);
  session.autosave = handle;
  // A clash the last visit left unresolved is raised before anyone listens.
  const raised = handle.conflict();
  if (raised) publish(session, { conflict: raised, keepFailed: false });
  handle.subscribeConflict((conflict) => publish(session, { conflict, keepFailed: false }));
  if (typeof window !== 'undefined' && typeof window.addEventListener === 'function') {
    window.addEventListener('beforeunload', (event) => flushOnUnload(handle, event));
    window.addEventListener('pagehide', () => handle.flush());
  }
  return true;
}

export function studioAutosave(runtime: AppRuntime): AutosaveHandle | null {
  return getSession(runtime).autosave;
}

export function conflictState(runtime: AppRuntime): ConflictState {
  return getSession(runtime).state;
}

export function subscribeConflictState(listener: () => void, runtime: AppRuntime): () => void {
  const { listeners } = getSession(runtime);
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * The tab-conflict banner's two ways out. `onGone` runs when the project was
 * deleted elsewhere and the dashboard should show instead.
 */
export function resolveConflict(
  choice: 'reload' | 'keep',
  onGone: () => void,
  runtime: AppRuntime,
): boolean {
  const session = getSession(runtime);
  const handle = session.autosave;
  if (!handle) return false;
  if (choice === 'reload') {
    if (!handle.reloadStored()) onGone();
    return true;
  }
  const conflict = session.state.conflict;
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
  if (!kept) publish(session, { ...session.state, keepFailed: true });
  return kept;
}

export function loadConflictPair(): { local: ProjectDoc; remote: ProjectDoc } | null {
  const local = docFromState(useProjectStore.getState());
  const remote = loadProject(local.meta.id);
  if (!remote) return null;
  return { local, remote };
}

export function applyMergedConflict(merged: ProjectDoc, runtime: AppRuntime): boolean {
  const session = getSession(runtime);
  const handle = session.autosave;
  if (!handle) return false;
  const ok = handle.applyMerged(merged);
  if (!ok) publish(session, { ...session.state, keepFailed: true });
  return ok;
}
