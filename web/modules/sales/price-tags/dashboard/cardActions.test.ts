import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LabelNodeShape } from '../lib/types';
import { emptyDoc } from '../store/defaults';
import { importProjectJson, listProjects, loadProject, saveProject } from '../store/persistence';
import { useProjectStore } from '../store/projectStore';
import { MemoryStorage } from '../test/memoryStorage';
import {
  deleteFromCard,
  duplicateFromCard,
  exportFromCard,
  openFromCard,
  renameFromCard,
} from './cardActions';

const memory = new MemoryStorage();

const confirmSwitch = vi.hoisted(() => vi.fn(() => Promise.resolve(false)));
vi.mock('@/lib/chrome/confirmDialogStore', () => ({ requestConfirm: confirmSwitch }));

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

function stored(name: string) {
  const doc = { ...emptyDoc(name), nodes: [node] };
  expect(saveProject(doc)).toBe(true);
  return doc;
}

beforeEach(() => {
  memory.clear();
  memory.failWrites = false;
  confirmSwitch.mockClear();
  useProjectStore.getState().loadDoc(emptyDoc('Current'));
});

/** A listed project whose data was removed, as an interrupted delete left it. */
function orphaned(name: string) {
  const doc = stored(name);
  memory.removeItem(`lb.erp.price-tags.project:${doc.meta.id}:v1`);
  return doc;
}

const listedIds = () => listProjects().map((entry) => entry.id);

describe('openFromCard', () => {
  it('opens a stored project quietly', async () => {
    const source = stored('Weekly offers');
    expect(await openFromCard(source.meta.id)).toEqual({ opened: true, toast: null });
    expect(useProjectStore.getState().meta.id).toBe(source.meta.id);
  });

  it('reports a project whose data is gone and stops listing it', async () => {
    const gone = orphaned('Weekly offers');
    expect(await openFromCard(gone.meta.id)).toEqual({
      opened: false,
      toast: {
        tone: 'error',
        message: 'Couldn’t open — that project is no longer in this browser.',
      },
    });
    expect(listedIds()).not.toContain(gone.meta.id);
  });

  it('says nothing when the user keeps the unsaved project open', async () => {
    const source = stored('Weekly offers');
    useProjectStore.getState().renameProject('Unsaved');
    memory.failWrites = true;
    expect(await openFromCard(source.meta.id)).toEqual({
      opened: false,
      toast: null,
    });
    expect(confirmSwitch).toHaveBeenCalledOnce();
    expect(listedIds()).toContain(source.meta.id);
  });
});

describe('renameFromCard', () => {
  it('stores the new name without a message', () => {
    const source = stored('Weekly offers');
    expect(renameFromCard(source.meta.id, 'Eid offers')).toBeNull();
    expect(loadProject(source.meta.id)?.meta.name).toBe('Eid offers');
  });

  it('reports a name storage refused, as a failed duplicate does', () => {
    const source = stored('Weekly offers');
    memory.failWrites = true;
    expect(renameFromCard(source.meta.id, 'Eid offers')).toEqual({
      tone: 'error',
      message: 'Couldn’t save the new name — browser storage may be full.',
    });
    expect(listProjects()[0]?.name).toBe('Weekly offers');
  });

  it('reports a project whose data is gone', () => {
    const gone = orphaned('Weekly offers');
    expect(renameFromCard(gone.meta.id, 'Eid offers')).toEqual({
      tone: 'error',
      message: 'Couldn’t rename — that project is no longer in this browser.',
    });
    expect(listedIds()).not.toContain(gone.meta.id);
  });
});

describe('deleteFromCard', () => {
  it('names what it deleted', () => {
    const source = stored('Weekly offers');
    expect(deleteFromCard(source.meta.id, 'Weekly offers')).toEqual({
      deleted: true,
      toast: { tone: 'success', message: 'Deleted “Weekly offers”' },
    });
    expect(listedIds()).toEqual([]);
    expect(deleteFromCard(stored('Other').meta.id).toast.message).toBe('Project deleted');
  });

  it('reports a delete storage refused and leaves the project openable', async () => {
    const source = stored('Weekly offers');
    memory.failWrites = true;
    expect(deleteFromCard(source.meta.id, 'Weekly offers')).toEqual({
      deleted: false,
      toast: {
        tone: 'error',
        message: 'Couldn’t delete — this browser can’t save changes right now.',
      },
    });
    expect(listedIds()).toEqual([source.meta.id]);
    memory.failWrites = false;
    expect((await openFromCard(source.meta.id)).opened).toBe(true);
  });

  it('clears a card whose data is already gone', () => {
    const gone = orphaned('Weekly offers');
    expect(deleteFromCard(gone.meta.id, 'Weekly offers').deleted).toBe(true);
    expect(listedIds()).toEqual([]);
  });
});

describe('duplicateFromCard', () => {
  it('names the copy it made, like the studio does', () => {
    const source = stored('Weekly offers');
    const { copyId, toast } = duplicateFromCard(source.meta.id);
    expect(copyId).not.toBeNull();
    expect(listProjects().find((entry) => entry.id === copyId)?.name).toBe('Weekly offers copy');
    expect(toast).toEqual({
      tone: 'success',
      message: 'Duplicated as “Weekly offers copy”',
    });
  });

  it('reports a failed save as an error', () => {
    const source = stored('Weekly offers');
    memory.failWrites = true;
    expect(duplicateFromCard(source.meta.id)).toEqual({
      copyId: null,
      toast: {
        tone: 'error',
        message: 'Couldn’t duplicate — browser storage may be full.',
      },
    });
  });
});

describe('exportFromCard', () => {
  const at = new Date(2026, 8, 16, 9, 5);

  it("downloads a stored project as the studio's project file", async () => {
    const source = stored('Weekly offers');
    const download = vi.fn<(blob: Blob, fileName: string) => void>();

    expect(exportFromCard(source.meta.id, download, at)).toEqual({
      tone: 'success',
      message: 'Exported “Weekly offers”',
    });
    expect(download).toHaveBeenCalledTimes(1);
    const [blob, fileName] = download.mock.calls[0]!;
    expect(fileName).toBe('weekly-offers-project-20260916-0905.json');
    expect(blob.type).toBe('application/json');
    const restored = importProjectJson(await blob.text());
    expect(restored?.meta.name).toBe('Weekly offers');
    expect(restored?.nodes).toHaveLength(1);
  });

  it('exports the open project with its unsaved edits', async () => {
    saveProject({
      ...emptyDoc('Current'),
      meta: useProjectStore.getState().meta,
    });
    useProjectStore.getState().renameProject('Renamed, not saved yet');
    const download = vi.fn<(blob: Blob, fileName: string) => void>();

    exportFromCard(useProjectStore.getState().meta.id, download, at);

    const [blob, fileName] = download.mock.calls[0]!;
    expect(fileName).toBe('renamed-not-saved-yet-project-20260916-0905.json');
    expect(importProjectJson(await blob.text())?.meta.name).toBe('Renamed, not saved yet');
  });

  it('reports a missing project or a failed download as an error', () => {
    const download = vi.fn<(blob: Blob, fileName: string) => void>();
    expect(exportFromCard('proj_missing', download, at).tone).toBe('error');
    expect(download).not.toHaveBeenCalled();

    const source = stored('Weekly offers');
    const failing = () => {
      throw new Error('blocked');
    };
    expect(exportFromCard(source.meta.id, failing, at)).toEqual({
      tone: 'error',
      message: 'Couldn’t export that project.',
    });
  });
});
