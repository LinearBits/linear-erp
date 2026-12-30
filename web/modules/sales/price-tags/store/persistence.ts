import type { ProjectDoc, ProjectSummary } from '../lib/types';
import { accountLocalKey, readAccountLocalItem } from '@/lib/persistence/moduleState';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';
import { removeKey, storageAvailable, writeJson } from '../lib/storage';
import { duplicateName } from '../lib/names';
import { emptyDoc, makeMeta, withSampleProducts } from './defaults';
import { isString, record } from './persistenceElements';
import { normalizeDoc, normalizeIndex } from './persistenceNormalize';
import {
  eraseCloudProject,
  flushCloudUploads,
  hydrateCloudProjects,
  summaryOf,
  unlistCloudProject,
  uploadProject,
} from './projectCloud';
import { dropReplaced, keepReplaced, readReplaced } from './replacedCopy';
import { docFromState, useProjectStore } from './projectStore';

export { normalizeElements } from './persistenceElements';
export { normalizeDoc } from './persistenceNormalize';

const INDEX_KEY = 'lb.erp.price-tags.projects:v1';
const LAST_OPEN_KEY = 'lb.erp.price-tags.last-project:v1';
const SAVE_DEBOUNCE_MS = 500;

function projectKey(id: string): string {
  return `lb.erp.price-tags.project:${id}:v1`;
}

/** The saved-project index's browser key for the signed-in account (the base key for guests). */
export function projectIndexKey(accountId?: string | null): string {
  return accountLocalKey(INDEX_KEY, accountId);
}

export function lastOpenProjectKey(accountId?: string | null): string {
  return accountLocalKey(LAST_OPEN_KEY, accountId);
}

function readStored(baseKey: string, accountId?: string | null): string | null {
  return storageAvailable() ? readAccountLocalItem(window.localStorage, baseKey, accountId) : null;
}

function readStoredJson<T>(
  baseKey: string,
  normalize: (raw: unknown) => T,
  accountId?: string | null,
): T {
  let parsed: unknown;
  try {
    const raw = readStored(baseKey, accountId);
    parsed = raw === null ? undefined : JSON.parse(raw);
  } catch {
    parsed = undefined;
  }
  return normalize(parsed);
}

export function readLastOpenProjectId(): string {
  return readStoredJson(LAST_OPEN_KEY, (raw) => (typeof raw === 'string' ? raw : ''));
}

export function listProjects(accountId?: string | null): ProjectSummary[] {
  return readStoredJson(INDEX_KEY, normalizeIndex, accountId).sort((a, b) =>
    b.updatedAt.localeCompare(a.updatedAt),
  );
}

export function loadProject(id: string): ProjectDoc | null {
  return readStoredJson(projectKey(id), normalizeDoc);
}

interface StoredVersion {
  updatedAt: string;
  name: string;
}

interface PersistenceState {
  /** The version of each project this tab last loaded or wrote. */
  readonly localVersions: Map<string, StoredVersion>;
  /** Set while another tab's delete or newer save of the open project stands. */
  pausedProjectId: string | null;
  scratchDocId: string | null;
  unresolvedId: string | null;
}

const PERSISTENCE_TOKEN = createRuntimeToken<PersistenceState>('erp:price-tags:persistence');

function getPersistenceState(runtime: AppRuntime): PersistenceState {
  return runtime.get(PERSISTENCE_TOKEN, (rt) => {
    const state: PersistenceState = {
      localVersions: new Map(),
      pausedProjectId: null,
      scratchDocId: null,
      unresolvedId: null,
    };
    rt.onAccountReset(() => {
      state.localVersions.clear();
      state.pausedProjectId = null;
      state.scratchDocId = null;
      state.unresolvedId = null;
    });
    return state;
  });
}

function readRaw(key: string): string | null {
  if (!storageAvailable()) return null;
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function parseVersion(raw: string): StoredVersion | null {
  try {
    const meta = record(record(JSON.parse(raw)).meta);
    return isString(meta.updatedAt)
      ? {
          updatedAt: meta.updatedAt,
          name: isString(meta.name) ? meta.name : '',
        }
      : null;
  } catch {
    return null;
  }
}

export function saveProject(doc: ProjectDoc, runtime: AppRuntime = currentAppRuntime()): boolean {
  const persistence = getPersistenceState(runtime);
  // The other tab's stored copy wins until the user picks Reload or Keep mine,
  // so no save path may resurrect or overwrite it meanwhile.
  if (persistence && doc.meta.id === persistence.pausedProjectId) return true;
  const base = currentAccountSession().accountId ? loadProject(doc.meta.id) : null;
  const saved = writeJson(accountLocalKey(projectKey(doc.meta.id)), doc);
  if (!saved) return false;
  persistence?.localVersions.set(doc.meta.id, {
    updatedAt: doc.meta.updatedAt,
    name: doc.meta.name,
  });

  const listed = listProjects();
  const nextIndex = [summaryOf(doc), ...listed.filter((entry) => entry.id !== doc.meta.id)];
  // Unlisted, the project would be invisible, so a full index is a failure.
  const indexed = writeJson(projectIndexKey(), nextIndex);
  writeJson(lastOpenProjectKey(), doc.meta.id);
  // Saving it again settles a clash with a cloud copy that was left unanswered.
  dropReplaced(doc.meta.id);
  const { accountId } = currentAccountSession();
  const stillListed = () => listProjects(accountId).some((entry) => entry.id === doc.meta.id);
  if (indexed) uploadProject(doc, listed, stillListed, runtime, base);
  return indexed;
}

/** Unlists a project and leaves its data. False when the index can't be written. */
export function forgetProject(id: string): boolean {
  const listed = listProjects();
  const ok = writeJson(
    projectIndexKey(),
    listed.filter((entry) => entry.id !== id),
  );
  if (ok) unlistCloudProject(id, listed);
  return ok;
}

/**
 * The index goes first: a project that storage won't unlist stays whole and
 * openable, rather than leaving a card whose data is already gone.
 */
export function deleteProject(id: string, runtime: AppRuntime = currentAppRuntime()): boolean {
  if (!forgetProject(id)) return false;
  removeKey(accountLocalKey(projectKey(id)));
  dropReplaced(id);
  eraseCloudProject(id, runtime);
  return true;
}

/** Whether anything is stored under a project's id, readable or not. */
export function hasStoredProject(id: string): boolean {
  return readStored(projectKey(id)) !== null;
}

export function loadInitialDoc(runtime: AppRuntime = currentAppRuntime()): ProjectDoc {
  const persistence = getPersistenceState(runtime);
  if (storageAvailable()) {
    const lastId = readLastOpenProjectId();
    if (lastId) {
      const doc = loadProject(lastId);
      // Closed before choosing between this browser's copy and a newer cloud one: back to that.
      const mine = doc && normalizeDoc(readReplaced(lastId));
      if (mine && persistence) persistence.unresolvedId = lastId;
      if (doc) return mine || doc;
    }
    const [latest] = listProjects();
    if (latest) {
      const doc = loadProject(latest.id);
      if (doc) return doc;
    }
  }
  // A first visit's sample stays unsaved until it is edited, so starting a
  // new project from it does not leave an empty project behind.
  const doc = withSampleProducts(emptyDoc());
  markScratchDoc(doc.meta.id, runtime);
  return doc;
}

/** The doc with this id stays unsaved until its first edit. */
export function markScratchDoc(id: string, runtime: AppRuntime = currentAppRuntime()): void {
  if (runtime) getPersistenceState(runtime).scratchDocId = id;
}

export function isUntouchedScratch(
  state: { meta: { id: string }; dirty: number },
  runtime: AppRuntime = currentAppRuntime(),
): boolean {
  return (
    runtime !== undefined &&
    state.meta.id === getPersistenceState(runtime).scratchDocId &&
    state.dirty === 0
  );
}

export type TabConflictKind = 'deleted' | 'changed';

export interface TabConflict {
  projectId: string;
  kind: TabConflictKind;
}

export interface AutosaveHandle {
  stop(): void;
  flush(): void;
  conflict(): TabConflict | null;
  subscribeConflict(listener: (conflict: TabConflict | null) => void): () => void;
  /** Nothing in this tab is newer than what it last loaded or saved. */
  isClean(): boolean;
  /**
   * Loads the stored copy and resumes autosave. False when the project is
   * gone; the most recent other project, or a fresh sample, opens instead.
   */
  reloadStored(): boolean;
  /** Saves this tab's version under a new id and resumes autosave on it. */
  keepMine(name?: string): boolean;
  /** Replaces the stored copy with an object-level merged document and resumes autosave. */
  applyMerged(doc: ProjectDoc): boolean;
}

function firstStoredProject(excludeId: string): ProjectDoc | null {
  for (const summary of listProjects()) {
    if (summary.id === excludeId) continue;
    const doc = loadProject(summary.id);
    if (doc) return doc;
  }
  return null;
}

function rememberOpenedDoc(
  meta: { id: string; name: string; updatedAt: string },
  persistence: PersistenceState | null,
): void {
  if (!persistence) return;
  if (!hasStoredProject(meta.id)) persistence.localVersions.delete(meta.id);
  else persistence.localVersions.set(meta.id, { updatedAt: meta.updatedAt, name: meta.name });
}

/**
 * Debounced autosave driven by the store's dirty counter. It also watches
 * other tabs: storage events never reach the tab that wrote, so when one
 * arrives for the open project another tab deleted or re-saved it, and
 * saving pauses until the user resolves the clash.
 */
export function startAutosave(runtime: AppRuntime = currentAppRuntime()): AutosaveHandle {
  const persistence = getPersistenceState(runtime);
  let timer: ReturnType<typeof setTimeout> | null = null;
  let lastSaved = useProjectStore.getState().dirty;
  let lastSavedDocId = useProjectStore.getState().meta.id;
  let trackedId = lastSavedDocId;
  let conflict: TabConflict | null = null;
  const listeners = new Set<(conflict: TabConflict | null) => void>();
  rememberOpenedDoc(useProjectStore.getState().meta, persistence);

  const isSaved = (state: { meta: { id: string }; dirty: number }): boolean =>
    isUntouchedScratch(state, runtime) ||
    (state.meta.id === lastSavedDocId && state.dirty === lastSaved);

  const setConflict = (next: TabConflict | null, chosen = false) => {
    if (chosen && conflict) dropReplaced(conflict.projectId);
    conflict = next;
    if (persistence) persistence.pausedProjectId = next?.projectId ?? null;
    if (next && timer) {
      clearTimeout(timer);
      timer = null;
    }
    useProjectStore.getState().setSavePaused(next !== null);
    for (const listener of listeners) listener(next);
  };

  const save = () => {
    timer = null;
    const state = useProjectStore.getState();
    if (conflict || isSaved(state)) return;
    const ok = saveProject(docFromState(state), runtime);
    if (ok) {
      lastSavedDocId = state.meta.id;
      lastSaved = state.dirty;
    }
    useProjectStore.getState().setSaveFailed(!ok);
  };

  const schedule = () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(save, SAVE_DEBOUNCE_MS);
  };

  const unsubscribe = useProjectStore.subscribe((state) => {
    if (state.meta.id !== trackedId) {
      trackedId = state.meta.id;
      if (conflict) setConflict(null);
      rememberOpenedDoc(state.meta, persistence);
    }
    if (conflict || isSaved(state)) return;
    schedule();
  });

  const onStorage = (event: StorageEvent) => {
    if (conflict) return;
    const id = useProjectStore.getState().meta.id;
    const key = accountLocalKey(projectKey(id));
    const indexKey = projectIndexKey();
    if (event.key !== null && event.key !== key && event.key !== indexKey) return;
    try {
      if (event.storageArea && event.storageArea !== window.localStorage) return;
    } catch {
      return;
    }
    const local = persistence?.localVersions.get(id);
    if (!local) return;
    const raw = event.key === key ? event.newValue : readStored(projectKey(id));
    if (raw === null) {
      setConflict({ projectId: id, kind: 'deleted' });
      return;
    }
    if (event.key === indexKey) return;
    const stored = parseVersion(raw);
    if (!stored) return;
    if (
      stored.updatedAt > local.updatedAt ||
      (stored.updatedAt === local.updatedAt && stored.name !== local.name)
    ) {
      setConflict({ projectId: id, kind: 'changed' });
    } else if (stored.updatedAt < local.updatedAt) {
      // A tab that missed this tab's save wrote an older copy; put ours back.
      lastSaved = Number.NaN;
      schedule();
    }
  };

  const watching = typeof window !== 'undefined' && typeof window.addEventListener === 'function';
  if (watching) window.addEventListener('storage', onStorage);

  const resumeClash = () => {
    if (!persistence) return;
    const { id } = useProjectStore.getState().meta;
    if (persistence.unresolvedId !== id) return;
    persistence.unresolvedId = null;
    // This tab's copy is stored only beside the newer one, so it does not count as saved.
    lastSaved = Number.NaN;
    setConflict({ projectId: id, kind: 'changed' });
  };
  resumeClash();

  // A departing account's open project must not autosave into the next one's storage.
  let departures = currentAccountSession().departureCount;
  const stopAccountWatch = subscribeAccountSession(() => {
    const { departureCount } = currentAccountSession();
    if (departureCount === departures) return;
    departures = departureCount;
    if (timer) clearTimeout(timer);
    timer = null;
    persistence?.localVersions.clear();
    if (conflict) setConflict(null);
    const next = loadInitialDoc(runtime);
    rememberOpenedDoc(next.meta, persistence);
    lastSavedDocId = next.meta.id;
    lastSaved = 0;
    useProjectStore.getState().loadDoc(next);
    resumeClash();
  });

  const stopCloudHydration = hydrateCloudProjects(
    {
      normalizeIndex,
      normalizeDoc,
      listProjects,
      load: (id, accountId) => readStoredJson(projectKey(id), normalizeDoc, accountId),
      storedAt(id, accountId) {
        const raw = readRaw(accountLocalKey(projectKey(id), accountId));
        return raw === null ? null : (parseVersion(raw)?.updatedAt ?? '');
      },
      adopt(doc, accountId, pending, divergent) {
        const { id } = doc.meta;
        const key = accountLocalKey(projectKey(id), accountId);
        const replaced = readRaw(key);
        // The open project's copy is kept until the user has picked between the two.
        const open = replaced !== null && !conflict && useProjectStore.getState().meta.id === id;
        if (open && !keepReplaced(id, replaced ?? '', accountId)) return false;
        if (!open && pending && replaced !== null) {
          const local = readStoredJson(projectKey(id), normalizeDoc, accountId);
          if (!local) return false;
          const listed = listProjects(accountId);
          const name = duplicateName(
            local.meta.name,
            listed.map((entry) => entry.name),
          );
          const copy = { ...local, meta: makeMeta(name) };
          const copyKey = accountLocalKey(projectKey(copy.meta.id), accountId);
          if (!writeJson(copyKey, copy)) return false;
          if (!writeJson(projectIndexKey(accountId), [summaryOf(copy), ...listed])) {
            removeKey(copyKey);
            return false;
          }
          if (!writeJson(key, doc)) {
            if (writeJson(projectIndexKey(accountId), listed)) removeKey(copyKey);
            return false;
          }
          uploadProject(
            copy,
            listed,
            () => listProjects(accountId).some((entry) => entry.id === copy.meta.id),
            runtime,
          );
          return true;
        }
        const written = writeJson(key, doc);
        // No storage event reaches the tab that wrote, so the open project hears of it here.
        if (written && open && divergent) {
          lastSaved = Number.NaN;
          setConflict({ projectId: id, kind: 'changed' });
        } else if (written) {
          onStorage({ key, newValue: readRaw(key), storageArea: null } as StorageEvent);
        }
        if (open && conflict?.projectId !== id) dropReplaced(id, accountId);
        return written;
      },
      writeIndex: (entries, accountId) => void writeJson(projectIndexKey(accountId), entries),
    },
    runtime,
  );

  return {
    stop() {
      unsubscribe();
      stopAccountWatch();
      stopCloudHydration();
      if (watching) window.removeEventListener('storage', onStorage);
      if (timer) clearTimeout(timer);
      if (conflict && persistence && persistence.pausedProjectId === conflict.projectId) {
        persistence.pausedProjectId = null;
      }
      if (conflict) useProjectStore.getState().setSavePaused(false);
      listeners.clear();
    },
    flush() {
      if (timer) clearTimeout(timer);
      save();
      flushCloudUploads(runtime);
    },
    conflict: () => conflict,
    subscribeConflict(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    isClean: () => isSaved(useProjectStore.getState()),
    reloadStored() {
      if (timer) clearTimeout(timer);
      timer = null;
      const openId = useProjectStore.getState().meta.id;
      const stored = loadProject(openId);
      const next = stored ?? firstStoredProject(openId);
      setConflict(null, true);
      if (next) {
        rememberOpenedDoc(next.meta, persistence);
        lastSavedDocId = next.meta.id;
        lastSaved = 0;
        useProjectStore.getState().loadDoc(next);
      } else {
        useProjectStore.getState().newProject();
        markScratchDoc(useProjectStore.getState().meta.id, runtime);
      }
      return stored !== null;
    },
    keepMine(name) {
      const state = useProjectStore.getState();
      const meta = makeMeta(name || state.meta.name);
      const ok = saveProject({ ...docFromState(state), meta }, runtime);
      useProjectStore.getState().setSaveFailed(!ok);
      if (!ok) return false;
      if (timer) clearTimeout(timer);
      timer = null;
      lastSavedDocId = meta.id;
      lastSaved = state.dirty;
      setConflict(null, true);
      useProjectStore.setState({ meta });
      return true;
    },
    applyMerged(merged) {
      const state = useProjectStore.getState();
      const wasPausedId = persistence?.pausedProjectId ?? null;
      if (persistence) persistence.pausedProjectId = null;
      const ok = saveProject(merged, runtime);
      useProjectStore.getState().setSaveFailed(!ok);
      if (!ok) {
        if (persistence) persistence.pausedProjectId = wasPausedId;
        return false;
      }
      if (timer) clearTimeout(timer);
      timer = null;
      rememberOpenedDoc(merged.meta, persistence);
      lastSavedDocId = merged.meta.id;
      lastSaved = state.dirty;
      setConflict(null, true);
      useProjectStore.getState().loadDoc(merged);
      lastSaved = useProjectStore.getState().dirty;
      return true;
    },
  };
}

/** Saves pending edits; if some still are not stored, asks before leaving. */
export function flushOnUnload(
  autosave: AutosaveHandle,
  event: Pick<BeforeUnloadEvent, 'preventDefault' | 'returnValue'>,
): void {
  autosave.flush();
  if (autosave.isClean()) return;
  event.preventDefault();
  event.returnValue = true;
}

export function exportProjectJson(doc: ProjectDoc): string {
  return JSON.stringify({ app: 'pricetag-studio', version: 1, project: doc }, null, 2);
}

export function importProjectJson(text: string): ProjectDoc | null {
  try {
    const parsed = JSON.parse(text) as { project?: unknown } | ProjectDoc;
    const candidate = 'project' in parsed && parsed.project ? parsed.project : parsed;
    const doc = normalizeDoc(candidate);
    if (!doc) return null;
    const { id, updatedAt } = makeMeta(doc.meta.name);
    return { ...doc, meta: { ...doc.meta, id, updatedAt } };
  } catch {
    return null;
  }
}
