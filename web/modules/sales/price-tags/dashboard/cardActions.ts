import { exportFileName } from '../components/export/exportDialogModel';
import { downloadBlob, timestampSuffix } from '../lib/download';
import { exportProjectJson, listProjects, loadProject } from '../store/persistence';
import {
  deleteProjectById,
  dropMissingProject,
  duplicateProjectById,
  openProjectById,
  renameProjectById,
} from '../store/projectActions';
import { docFromState, useProjectStore } from '../store/projectStore';

export type ToastTone = 'success' | 'error';

export interface DashboardToast {
  tone: ToastTone;
  message: string;
}

/** A card whose project data is gone says so, and is no longer listed. */
function missingProjectToast(id: string, action: string): DashboardToast | null {
  if (!dropMissingProject(id)) return null;
  return {
    tone: 'error',
    message: `Couldn’t ${action} — that project is no longer in this browser.`,
  };
}

/** Opens a project from its card. A cancelled switch says nothing. */
export async function openFromCard(id: string): Promise<{
  opened: boolean;
  toast: DashboardToast | null;
}> {
  if (await openProjectById(id)) return { opened: true, toast: null };
  return { opened: false, toast: missingProjectToast(id, 'open') };
}

/** Renames a project from its card; null once the new name is stored. */
export function renameFromCard(id: string, name: string): DashboardToast | null {
  if (renameProjectById(id, name)) return null;
  return (
    missingProjectToast(id, 'rename') ?? {
      tone: 'error',
      message: 'Couldn’t save the new name — browser storage may be full.',
    }
  );
}

/** Deletes a project from its card; one storage won't delete stays listed. */
export function deleteFromCard(
  id: string,
  name?: string,
): { deleted: boolean; toast: DashboardToast } {
  if (!deleteProjectById(id)) {
    return {
      deleted: false,
      toast: {
        tone: 'error',
        message: 'Couldn’t delete — this browser can’t save changes right now.',
      },
    };
  }
  return {
    deleted: true,
    toast: {
      tone: 'success',
      message: name ? `Deleted “${name}”` : 'Project deleted',
    },
  };
}

/** Duplicates a project from its card; the toast names the copy, as the studio does. */
export function duplicateFromCard(id: string): {
  copyId: string | null;
  toast: DashboardToast;
} {
  const copyId = duplicateProjectById(id);
  if (!copyId) {
    return {
      copyId,
      toast: {
        tone: 'error',
        message: 'Couldn’t duplicate — browser storage may be full.',
      },
    };
  }
  const copy = listProjects().find((summary) => summary.id === copyId);
  return {
    copyId,
    toast: {
      tone: 'success',
      message: copy ? `Duplicated as “${copy.name}”` : 'Project duplicated',
    },
  };
}

/**
 * Downloads a project file named like the studio's JSON export. The open
 * project goes out with its unsaved edits, as it does from the studio.
 */
export function exportFromCard(
  id: string,
  download: (blob: Blob, fileName: string) => void = downloadBlob,
  now = new Date(),
): DashboardToast {
  const state = useProjectStore.getState();
  const doc = id === state.meta.id ? docFromState(state) : loadProject(id);
  if (!doc) {
    return {
      tone: 'error',
      message: 'Couldn’t export — that project is no longer in this browser.',
    };
  }
  const fileName = exportFileName({
    format: 'json',
    projectName: doc.meta.name,
    stamp: timestampSuffix(now),
  });
  try {
    download(new Blob([exportProjectJson(doc)], { type: 'application/json' }), fileName);
  } catch {
    return { tone: 'error', message: 'Couldn’t export that project.' };
  }
  return { tone: 'success', message: `Exported “${doc.meta.name}”` };
}
