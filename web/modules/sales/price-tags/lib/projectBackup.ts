import { exportProjectJson, listProjects, loadProject } from '../store/persistence';
import { docFromState, useProjectStore } from '../store/projectStore';
import { downloadText, slugify, timestampSuffix } from './download';

/**
 * The escape hatch on the crash screen. Whatever broke, the person should be
 * able to walk away with their project rather than trust a browser store they
 * can no longer see into.
 *
 * It reads the live store first, because that has the edits since the last
 * autosave. If the store is the thing that broke it falls back to what
 * storage holds, and then to the most recent project in the index. Nothing
 * here writes, clears or repairs storage — a crash is the worst moment to
 * start rewriting the only copy of someone's work.
 */

export interface ProjectBackup {
  json: string;
  fileName: string;
  /** Where the bytes came from, for the wording on the button's status line. */
  from: 'memory' | 'storage';
}

function backupFileName(name: unknown): string {
  const stem = slugify(typeof name === 'string' ? name : '', 'project');
  return `${stem}-backup-${timestampSuffix()}.pricetag.json`;
}

/** A doc-shaped value, as far as the file name and the JSON writer need. */
function docLike(value: unknown): { meta: { name?: unknown } } | null {
  if (typeof value !== 'object' || value === null) return null;
  const meta = (value as { meta?: unknown }).meta;
  if (typeof meta !== 'object' || meta === null) return null;
  return value as { meta: { name?: unknown } };
}

/**
 * Builds the backup without touching the DOM, so a test — and the crash
 * screen — can ask for it and find out whether there is anything to save.
 */
export function buildProjectBackup(): ProjectBackup | null {
  const write = (doc: unknown): string =>
    exportProjectJson(doc as Parameters<typeof exportProjectJson>[0]);

  try {
    const state = useProjectStore.getState();
    const doc = docLike(docFromState(state));
    if (doc) {
      return {
        json: write(doc),
        fileName: backupFileName(doc.meta.name),
        from: 'memory',
      };
    }
  } catch {
    // Fall through to storage: a store that can't describe itself is exactly
    // the case this fallback exists for.
  }

  let summaries: Array<{ id: string; name: string }> = [];
  try {
    summaries = listProjects();
  } catch {
    return null;
  }
  for (const summary of summaries) {
    try {
      const stored = docLike(loadProject(summary.id));
      if (!stored) continue;
      return {
        json: write(stored),
        fileName: backupFileName(stored.meta.name ?? summary.name),
        from: 'storage',
      };
    } catch {
      continue;
    }
  }
  return null;
}

export type BackupOutcome = 'saved' | 'empty' | 'failed';

/** Writes the backup to the person's downloads. Never throws. */
export function downloadProjectBackup(): BackupOutcome {
  let backup: ProjectBackup | null;
  try {
    backup = buildProjectBackup();
  } catch {
    return 'failed';
  }
  if (!backup) return 'empty';
  try {
    downloadText(backup.json, backup.fileName, 'application/json');
    return 'saved';
  } catch {
    return 'failed';
  }
}

export const BACKUP_OUTCOME_TEXT: Record<BackupOutcome, string> = {
  saved: 'Backup saved to your downloads.',
  empty: 'There was no project to back up.',
  failed: 'The backup couldn’t be saved. Try reloading, then export from the dashboard.',
};
