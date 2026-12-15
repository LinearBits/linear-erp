import { duplicateName } from '../lib/names';
import { importProjectJson, listProjects, saveProject } from '../store/persistence';
import { docFromState, useProjectStore } from '../store/projectStore';
import { validateProjectFile } from './dashboardData';

export type ImportResult = { ok: true; name: string } | { ok: false; error: string | null };

export async function importProjectFile(file: File): Promise<ImportResult> {
  const invalid = validateProjectFile(file);
  if (invalid) return { ok: false, error: invalid };

  let text: string;
  try {
    text = await file.text();
  } catch {
    return { ok: false, error: 'This browser couldn’t read that file.' };
  }

  const doc = importProjectJson(text);
  if (!doc) {
    return {
      ok: false,
      error:
        'That file isn’t a PriceTag project. In the studio, export the project as a .json file, then drop it here.',
    };
  }

  const state = useProjectStore.getState();
  const keepsCurrent =
    state.nodes.length > 0 || listProjects().some((summary) => summary.id === state.meta.id);
  if (
    keepsCurrent &&
    !saveProject(docFromState(state)) &&
    !window.confirm(
      "Couldn't save the current project — storage may be full. Open the imported project anyway and lose unsaved changes?",
    )
  ) {
    return { ok: false, error: null };
  }

  // Like Duplicate and Keep mine, a second project never shares a name.
  const names = listProjects().map((summary) => summary.name);
  const name = names.includes(doc.meta.name) ? duplicateName(doc.meta.name, names) : doc.meta.name;
  const imported = { ...doc, meta: { ...doc.meta, name } };
  state.loadDoc(imported);
  saveProject(imported);
  return { ok: true, name };
}
