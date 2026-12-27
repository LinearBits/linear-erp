import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ConfirmOptions } from '@/lib/chrome/confirmDialogStore';
import { emptyDoc } from '../store/defaults';
import { exportProjectJson, listProjects, loadProject } from '../store/persistence';
import { useProjectStore } from '../store/projectStore';
import { MemoryStorage } from '../test/memoryStorage';
import type { LabelNodeShape } from '../lib/types';
import { importProjectFile } from './importProject';

const confirmMock = vi.hoisted(() => vi.fn<(options: ConfirmOptions) => Promise<boolean>>());
vi.mock('@/lib/chrome/confirmDialogStore', () => ({ requestConfirm: confirmMock }));

const memory = new MemoryStorage();

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    localStorage: memory,
    dispatchEvent: () => true,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  };
});

const node: LabelNodeShape = {
  id: 'label_1',
  type: 'label',
  position: { x: 0, y: 0 },
  data: {
    name: 'Shelf tag',
    templateId: null,
    size: { widthMm: 50, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  },
};

function projectFile(name = 'Imported'): File {
  return new File([exportProjectJson(emptyDoc(name))], 'project.json', {
    type: 'application/json',
  });
}

let currentId = '';

beforeEach(() => {
  memory.clear();
  memory.failKey = null;
  confirmMock.mockReset();
  const current = { ...emptyDoc('Current'), nodes: [node] };
  currentId = current.meta.id;
  useProjectStore.getState().loadDoc(current);
  useProjectStore.getState().renameProject('Current, edited');
});

describe('importProjectFile', () => {
  it('rejects files that are not projects', async () => {
    const notes = new File(['hello'], 'notes.txt', { type: 'text/plain' });
    expect(await importProjectFile(notes)).toMatchObject({ ok: false });
    const json = new File(['{}'], 'other.json', { type: 'application/json' });
    const result = await importProjectFile(json);
    expect(result.ok).toBe(false);
    expect(!result.ok && result.error).toMatch(/isn’t a PriceTag project/);
    expect(useProjectStore.getState().meta.id).toBe(currentId);
  });

  it('saves the open project before opening the import', async () => {
    expect(await importProjectFile(projectFile())).toEqual({
      ok: true,
      name: 'Imported',
    });
    expect(confirmMock).not.toHaveBeenCalled();
    expect(useProjectStore.getState().meta.name).toBe('Imported');
    expect(loadProject(currentId)?.meta.name).toBe('Current, edited');
    expect(
      listProjects()
        .map((summary) => summary.name)
        .sort(),
    ).toEqual(['Current, edited', 'Imported']);
  });

  it('renames an import whose name another project already has', async () => {
    expect(await importProjectFile(projectFile('Current, edited'))).toEqual({
      ok: true,
      name: 'Current, edited copy',
    });
    expect(await importProjectFile(projectFile('Imported'))).toMatchObject({
      name: 'Imported',
    });
    expect(await importProjectFile(projectFile('Imported'))).toMatchObject({
      name: 'Imported copy',
    });
    expect(useProjectStore.getState().meta.name).toBe('Imported copy');
    expect(
      listProjects()
        .map((summary) => summary.name)
        .sort(),
    ).toEqual(['Current, edited', 'Current, edited copy', 'Imported', 'Imported copy']);
  });

  it('asks before dropping unsaved work when that save fails', async () => {
    memory.failKey = `lb.erp.price-tags.project:${currentId}:v1`;
    confirmMock.mockResolvedValue(false);
    expect(await importProjectFile(projectFile())).toEqual({
      ok: false,
      error: null,
    });
    expect(confirmMock).toHaveBeenCalledWith(
      expect.objectContaining({ title: "Couldn't save the current project" }),
    );
    expect(useProjectStore.getState().meta.id).toBe(currentId);

    confirmMock.mockResolvedValue(true);
    expect(await importProjectFile(projectFile())).toMatchObject({ ok: true });
    expect(useProjectStore.getState().meta.name).toBe('Imported');
  });

  it('asks before dropping edits another tab keeps from being saved', async () => {
    useProjectStore.getState().setSavePaused(true);
    try {
      confirmMock.mockResolvedValue(false);
      expect(await importProjectFile(projectFile())).toEqual({ ok: false, error: null });
      expect(useProjectStore.getState().meta.id).toBe(currentId);
    } finally {
      useProjectStore.getState().setSavePaused(false);
    }
  });
});
