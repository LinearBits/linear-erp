import type { ProjectDoc } from '../lib/types';
import { cleanName as cleanProjectName, duplicateName } from '../lib/names';
import { requestConfirm } from '@/lib/chrome/confirmDialogStore';
import { subscribeAccountSession } from '@/lib/session/accountSession';
import { subscribeKey, writeJson } from '../lib/storage';
import { makeMeta } from './defaults';
import {
  deleteProject,
  forgetProject,
  hasStoredProject,
  isUntouchedScratch,
  lastOpenProjectKey,
  listProjects,
  loadProject,
  markScratchDoc,
  projectIndexKey,
  readLastOpenProjectId,
  saveProject,
} from './persistence';
import { docFromState, useProjectStore } from './projectStore';

// Projects and designs name their copies the same way.
export { cleanProjectName, duplicateName };

/** Edits the save guard holds back while another tab's version of the project stands. */
export function hasPausedEdits(): boolean {
  const { savePaused, dirty } = useProjectStore.getState();
  return savePaused && dirty > 0;
}

/** Asks before the open project, whose changes are not saved, is replaced. */
export function confirmLosingUnsaved(confirmLabel: string): Promise<boolean> {
  return requestConfirm({
    title: "Couldn't save the current project",
    body: hasPausedEdits()
      ? 'It was changed or deleted somewhere else. If you go on, your changes here are lost. To keep them, choose Keep mine first.'
      : 'Browser storage may be full. If you go on, its unsaved changes are lost.',
    confirmLabel,
    cancelLabel: 'Keep editing',
  });
}

function saveCurrent(): boolean {
  const state = useProjectStore.getState();
  if (isUntouchedScratch(state)) return true;
  return saveProject(docFromState(state));
}

async function mayLeaveCurrent(confirmLabel: string): Promise<boolean> {
  return (!hasPausedEdits() && saveCurrent()) || confirmLosingUnsaved(confirmLabel);
}

/** saveProject also marks the doc as last-opened; keep that pointer put. */
function saveInBackground(doc: ProjectDoc): boolean {
  const lastOpen = readLastOpenProjectId();
  const saved = saveProject(doc);
  if (saved && lastOpen && lastOpen !== doc.meta.id) {
    writeJson(lastOpenProjectKey(), lastOpen);
  }
  return saved;
}

function cloneDoc(doc: ProjectDoc): ProjectDoc {
  return structuredClone(doc);
}

export function currentProjectId(): string {
  return useProjectStore.getState().meta.id;
}

/**
 * Saves the open project, then loads `id`. If the save fails the user must
 * confirm losing unsaved work. False when cancelled or `id` is missing.
 */
export async function openProjectById(id: string): Promise<boolean> {
  if (id === currentProjectId()) return true;
  const target = loadProject(id);
  if (!target) return false;
  if (!(await mayLeaveCurrent('Switch anyway'))) return false;
  useProjectStore.getState().loadDoc(target);
  return true;
}

export async function startNewProject(options?: {
  sample?: boolean | undefined;
  name?: string | undefined;
  confirm?: boolean | undefined;
}): Promise<boolean> {
  const state = useProjectStore.getState();
  if (
    options?.confirm &&
    state.nodes.length > 0 &&
    !(await requestConfirm({
      title: 'Start a new project?',
      body: 'The current one stays saved in this browser.',
      confirmLabel: 'Start new project',
      tone: 'primary',
    }))
  ) {
    return false;
  }
  if (!(await mayLeaveCurrent('Start new anyway'))) return false;
  const name = options?.name ? cleanProjectName(options.name) : '';
  useProjectStore.getState().newProject({
    sample: options?.sample,
    name: name || undefined,
  });
  return true;
}

export function duplicateProjectById(id: string): string | null {
  const isCurrent = id === currentProjectId();
  const source = isCurrent ? docFromState(useProjectStore.getState()) : loadProject(id);
  if (!source) return null;
  const names = listProjects().map((summary) => summary.name);
  if (!isCurrent) names.push(useProjectStore.getState().meta.name);
  const copy: ProjectDoc = {
    ...cloneDoc(source),
    meta: makeMeta(duplicateName(source.meta.name, names)),
  };
  return saveInBackground(copy) ? copy.meta.id : null;
}

/**
 * False when the new name couldn't be stored: a stored project keeps its old
 * name, and the open one keeps the new name unsaved, as any edit would.
 */
export function renameProjectById(id: string, name: string): boolean {
  const next = cleanProjectName(name);
  if (!next) return true;
  if (id === currentProjectId()) {
    if (useProjectStore.getState().meta.name === next) return true;
    useProjectStore.getState().renameProject(next);
    return saveCurrent();
  }
  const doc = loadProject(id);
  if (!doc) return false;
  if (doc.meta.name === next) return true;
  // A rename is an edit, as it is for the open project through the store.
  return saveInBackground({
    ...doc,
    meta: { ...doc.meta, name: next, updatedAt: new Date().toISOString() },
  });
}

/**
 * Deleting the open project loads the next most recent, or an unsaved
 * sample that is only stored once it is edited. False when storage refused
 * the delete; the project is then left as it was.
 */
export function deleteProjectById(id: string): boolean {
  const isCurrent = id === currentProjectId();
  if (!deleteProject(id)) return false;
  // A project carried over from before sign-in still has its guest copy to reopen.
  if (readLastOpenProjectId() === id) writeJson(lastOpenProjectKey(), '');
  if (!isCurrent) return true;
  for (const summary of listProjects()) {
    const doc = loadProject(summary.id);
    if (doc) {
      useProjectStore.getState().loadDoc(doc);
      return true;
    }
  }
  useProjectStore.getState().newProject();
  markScratchDoc(currentProjectId());
  return true;
}

/**
 * Unlists a project whose data is gone, so its card stops offering it. True
 * when `id` had nothing stored; storage may still refuse to unlist it.
 */
export function dropMissingProject(id: string): boolean {
  if (id === currentProjectId() || hasStoredProject(id)) return false;
  forgetProject(id);
  return true;
}

/** Fires whenever the saved-project index changes, in this tab or another. */
export function subscribeProjects(handler: () => void): () => void {
  let stopKey = subscribeKey(projectIndexKey(), handler);
  const stopAccount = subscribeAccountSession(() => {
    stopKey();
    stopKey = subscribeKey(projectIndexKey(), handler);
    handler();
  });
  return () => {
    stopAccount();
    stopKey();
  };
}

export { storageLevel } from '../lib/storage';
