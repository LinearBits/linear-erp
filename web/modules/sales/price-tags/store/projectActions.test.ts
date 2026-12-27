import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ConfirmOptions } from '@/lib/chrome/confirmDialogStore';
import type { LabelNodeShape, ProjectDoc } from '../lib/types';
import { emptyDoc } from './defaults';
import { publishAccountSession, resetAccountSessionForTests } from '@/lib/session/accountSession';
import {
  listProjects,
  loadInitialDoc,
  loadProject,
  saveProject,
  startAutosave,
} from './persistence';
import { useProjectStore } from './projectStore';
import {
  cleanProjectName,
  currentProjectId,
  deleteProjectById,
  dropMissingProject,
  duplicateName,
  duplicateProjectById,
  openProjectById,
  renameProjectById,
  startNewProject,
  subscribeProjects,
} from './projectActions';
import { MemoryStorage } from '../test/memoryStorage';

const confirmMock = vi.hoisted(() => vi.fn<(options: ConfirmOptions) => Promise<boolean>>());
vi.mock('@/lib/chrome/confirmDialogStore', () => ({ requestConfirm: confirmMock }));

const memory = new MemoryStorage();
const listeners = new Map<string, Set<() => void>>();

const LAST_OPEN_KEY = 'lb.erp.price-tags.last-project:v1';

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    localStorage: memory,
    dispatchEvent: (event: Event) => {
      listeners.get(event.type)?.forEach((listener) => listener());
      return true;
    },
    addEventListener: (type: string, listener: () => void) => {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type)?.add(listener);
    },
    removeEventListener: (type: string, listener: () => void) => {
      listeners.get(type)?.delete(listener);
    },
  };
});

beforeEach(() => {
  memory.failWrites = false;
  memory.clear();
  listeners.clear();
  confirmMock.mockReset();
  useProjectStore.getState().loadDoc(emptyDoc('Current'));
});

function fakeNode(id: string): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name: id,
      size: { widthMm: 50, heightMm: 30 },
      background: { fill: '#ffffff' },
      elements: [],
    },
  } as unknown as LabelNodeShape;
}

function stored(name: string, updatedAt: string): ProjectDoc {
  const doc = emptyDoc(name);
  doc.meta.updatedAt = updatedAt;
  expect(saveProject(doc)).toBe(true);
  return doc;
}

function readLastOpen(): string | null {
  const raw = memory.getItem(LAST_OPEN_KEY);
  return raw === null ? null : (JSON.parse(raw) as string);
}

describe('openProjectById', () => {
  it('saves the open project and loads the target', async () => {
    const target = stored('Target', '2026-01-01T00:00:00.000Z');
    const before = currentProjectId();

    expect(await openProjectById(target.meta.id)).toBe(true);

    expect(currentProjectId()).toBe(target.meta.id);
    expect(useProjectStore.getState().meta.name).toBe('Target');
    expect(loadProject(before)?.meta.name).toBe('Current');
    expect(confirmMock).not.toHaveBeenCalled();
  });

  it('is a no-op success for the project that is already open', async () => {
    const id = currentProjectId();
    expect(await openProjectById(id)).toBe(true);
    expect(currentProjectId()).toBe(id);
    expect(loadProject(id)).toBeNull();
  });

  it('returns false for a missing project without prompting', async () => {
    const id = currentProjectId();
    expect(await openProjectById('proj_missing')).toBe(false);
    expect(currentProjectId()).toBe(id);
    expect(confirmMock).not.toHaveBeenCalled();
  });

  it('keeps the current project when the save fails and the user cancels', async () => {
    const target = stored('Target', '2026-01-01T00:00:00.000Z');
    const id = currentProjectId();
    memory.failWrites = true;
    confirmMock.mockResolvedValue(false);

    expect(await openProjectById(target.meta.id)).toBe(false);

    expect(confirmMock).toHaveBeenCalledTimes(1);
    expect(confirmMock.mock.calls[0]![0].title).toMatch(/Couldn't save/);
    expect(currentProjectId()).toBe(id);
  });

  it('switches anyway when the save fails and the user confirms', async () => {
    const target = stored('Target', '2026-01-01T00:00:00.000Z');
    memory.failWrites = true;
    confirmMock.mockResolvedValue(true);

    expect(await openProjectById(target.meta.id)).toBe(true);
    expect(currentProjectId()).toBe(target.meta.id);
  });
});

describe('startNewProject', () => {
  it('saves the current project and starts a fresh sample project', async () => {
    const before = currentProjectId();

    expect(await startNewProject()).toBe(true);

    const state = useProjectStore.getState();
    expect(state.meta.id).not.toBe(before);
    expect(state.productOrder.length).toBeGreaterThan(0);
    expect(loadProject(before)).not.toBeNull();
    expect(confirmMock).not.toHaveBeenCalled();
  });

  it('honours name and sample options', async () => {
    expect(await startNewProject({ name: '  Eid   offers ', sample: false })).toBe(true);
    const state = useProjectStore.getState();
    expect(state.meta.name).toBe('Eid offers');
    expect(state.productOrder).toEqual([]);
  });

  it('asks first when confirm is set and the project has designs', async () => {
    useProjectStore.getState().loadDoc({ ...emptyDoc('Busy'), nodes: [fakeNode('n1')] });
    const id = currentProjectId();
    confirmMock.mockResolvedValue(false);

    expect(await startNewProject({ confirm: true })).toBe(false);
    expect(confirmMock).toHaveBeenCalledTimes(1);
    expect(currentProjectId()).toBe(id);

    confirmMock.mockResolvedValue(true);
    expect(await startNewProject({ confirm: true })).toBe(true);
    expect(currentProjectId()).not.toBe(id);
  });

  it('does not ask for an empty project even with confirm set', async () => {
    expect(await startNewProject({ confirm: true })).toBe(true);
    expect(confirmMock).not.toHaveBeenCalled();
  });

  it('stops when the save fails and the user cancels', async () => {
    const id = currentProjectId();
    memory.failWrites = true;
    confirmMock.mockResolvedValue(false);

    expect(await startNewProject()).toBe(false);
    expect(confirmMock.mock.calls[0]![0].title).toMatch(/Couldn't save/);
    expect(currentProjectId()).toBe(id);
  });
});

describe('leaving a project another tab changed', () => {
  /** Edits the open project, then lets another tab save its own newer version. */
  function editThenLoseTheRace() {
    const doc = stored('Shared', '2026-01-01T00:00:00.000Z');
    useProjectStore.getState().loadDoc(doc);
    const autosave = startAutosave();
    useProjectStore.getState().renameProject('Edited here');
    const key = `lb.erp.price-tags.project:${doc.meta.id}:v1`;
    const newer = { ...doc.meta, name: 'Saved there', updatedAt: '2099-01-01T00:00:00.000Z' };
    memory.setItem(key, JSON.stringify({ ...doc, meta: newer }));
    const event = { key, newValue: memory.getItem(key), storageArea: memory };
    for (const listener of listeners.get('storage') ?? []) {
      (listener as unknown as (event: unknown) => void)(event);
    }
    expect(autosave.conflict()?.kind).toBe('changed');
    return { id: doc.meta.id, autosave };
  }

  it('asks before this tab’s unsaved edits are replaced, and stays when cancelled', async () => {
    const target = stored('Target', '2026-01-01T00:00:00.000Z');
    const { id, autosave } = editThenLoseTheRace();
    try {
      confirmMock.mockResolvedValue(false);
      expect(await openProjectById(target.meta.id)).toBe(false);
      expect(await startNewProject()).toBe(false);
      expect(confirmMock).toHaveBeenCalledTimes(2);
      expect(confirmMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ body: expect.stringContaining('Keep mine') }),
      );
      expect(currentProjectId()).toBe(id);
      expect(useProjectStore.getState().meta.name).toBe('Edited here');

      confirmMock.mockResolvedValue(true);
      expect(await openProjectById(target.meta.id)).toBe(true);
      expect(loadProject(id)?.meta.name).toBe('Saved there');
    } finally {
      autosave.stop();
    }
  });
});

describe('duplicateProjectById', () => {
  it("copies a stored project under a new id and a 'copy' name", () => {
    const source = stored('Weekly offers', '2026-01-01T00:00:00.000Z');
    source.nodes = [fakeNode('n1')];
    saveProject(source);
    saveProject(docFromCurrent());

    const id = duplicateProjectById(source.meta.id);

    expect(id).not.toBeNull();
    expect(id).not.toBe(source.meta.id);
    const copy = loadProject(id as string);
    expect(copy?.meta.name).toBe('Weekly offers copy');
    expect(copy?.nodes).toHaveLength(1);
    expect(copy?.meta.createdAt).not.toBe(source.meta.createdAt);
  });

  it('numbers further copies and never re-suffixes a copy', () => {
    const source = stored('Promo', '2026-01-01T00:00:00.000Z');
    const first = duplicateProjectById(source.meta.id) as string;
    const second = duplicateProjectById(source.meta.id) as string;
    const third = duplicateProjectById(first) as string;

    expect(loadProject(first)?.meta.name).toBe('Promo copy');
    expect(loadProject(second)?.meta.name).toBe('Promo copy 2');
    expect(loadProject(third)?.meta.name).toBe('Promo copy 3');
  });

  it('duplicates the open project from memory, including unsaved edits', () => {
    useProjectStore.getState().renameProject('Unsaved name');
    const id = duplicateProjectById(currentProjectId());
    expect(loadProject(id as string)?.meta.name).toBe('Unsaved name copy');
  });

  it('does not steal the last-opened pointer or open the copy', () => {
    const source = stored('Promo', '2026-01-01T00:00:00.000Z');
    saveProject(docFromCurrent());
    const current = currentProjectId();

    duplicateProjectById(source.meta.id);

    expect(readLastOpen()).toBe(current);
    expect(currentProjectId()).toBe(current);
  });

  it('returns null for a missing project or a failed save', () => {
    expect(duplicateProjectById('proj_missing')).toBeNull();
    const source = stored('Promo', '2026-01-01T00:00:00.000Z');
    memory.failWrites = true;
    expect(duplicateProjectById(source.meta.id)).toBeNull();
  });
});

describe('renameProjectById', () => {
  it('renames the open project through the store and persists it', () => {
    renameProjectById(currentProjectId(), '  Ramadan   campaign ');
    expect(useProjectStore.getState().meta.name).toBe('Ramadan campaign');
    expect(loadProject(currentProjectId())?.meta.name).toBe('Ramadan campaign');
  });

  it('renames a stored project without touching the open one', () => {
    const other = stored('Old name', '2026-01-01T00:00:00.000Z');
    saveProject(docFromCurrent());
    const current = currentProjectId();

    renameProjectById(other.meta.id, 'New name');

    expect(loadProject(other.meta.id)?.meta.name).toBe('New name');
    const summary = listProjects().find((entry) => entry.id === other.meta.id);
    expect(summary?.name).toBe('New name');
    expect(useProjectStore.getState().meta.name).toBe('Current');
    expect(readLastOpen()).toBe(current);
  });

  it('counts a rename as an edit, for stored and open projects alike', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      vi.setSystemTime(new Date('2030-01-01T09:00:00.000Z'));
      const other = stored('Old name', '2026-01-01T00:00:00.000Z');
      saveProject(docFromCurrent());

      vi.setSystemTime(new Date('2030-01-01T10:00:00.000Z'));
      renameProjectById(other.meta.id, 'New name');
      expect(loadProject(other.meta.id)?.meta.updatedAt).toBe('2030-01-01T10:00:00.000Z');
      expect(listProjects()[0]?.id).toBe(other.meta.id);

      vi.setSystemTime(new Date('2030-01-01T11:00:00.000Z'));
      renameProjectById(currentProjectId(), 'Renamed current');
      expect(listProjects()[0]).toMatchObject({
        id: currentProjectId(),
        updatedAt: '2030-01-01T11:00:00.000Z',
      });
    } finally {
      vi.useRealTimers();
    }
  });

  it('ignores blank names and unknown ids', () => {
    expect(renameProjectById(currentProjectId(), '   ')).toBe(true);
    expect(useProjectStore.getState().meta.name).toBe('Current');
    expect(renameProjectById('proj_missing', 'Name')).toBe(false);
  });

  it('reports a name storage refused, keeping the stored one', () => {
    const other = stored('Old name', '2026-01-01T00:00:00.000Z');
    expect(renameProjectById(other.meta.id, 'Old name')).toBe(true);
    memory.failWrites = true;

    expect(renameProjectById(other.meta.id, 'New name')).toBe(false);
    expect(loadProject(other.meta.id)?.meta.name).toBe('Old name');

    // The open project keeps the new name unsaved, as any other edit would.
    expect(renameProjectById(currentProjectId(), 'Renamed current')).toBe(false);
    expect(useProjectStore.getState().meta.name).toBe('Renamed current');
    expect(loadProject(currentProjectId())).toBeNull();
  });
});

describe('deleteProjectById', () => {
  it('deletes a stored project and leaves the open one alone', () => {
    const other = stored('Other', '2026-01-01T00:00:00.000Z');
    const current = currentProjectId();

    expect(deleteProjectById(other.meta.id)).toBe(true);

    expect(loadProject(other.meta.id)).toBeNull();
    expect(listProjects().map((entry) => entry.id)).not.toContain(other.meta.id);
    expect(currentProjectId()).toBe(current);
  });

  it('loads the next most recent project after deleting the open one', () => {
    stored('Older', '2026-01-01T00:00:00.000Z');
    const newer = stored('Newer', '2026-03-01T00:00:00.000Z');
    saveProject(docFromCurrent());
    const current = currentProjectId();

    deleteProjectById(current);

    expect(loadProject(current)).toBeNull();
    expect(currentProjectId()).toBe(newer.meta.id);
    expect(useProjectStore.getState().meta.name).toBe('Newer');
  });

  it('falls back to a fresh sample project when nothing else is saved', () => {
    saveProject(docFromCurrent());
    const current = currentProjectId();

    deleteProjectById(current);

    expect(currentProjectId()).not.toBe(current);
    expect(useProjectStore.getState().productOrder.length).toBeGreaterThan(0);
    expect(listProjects()).toEqual([]);
  });

  it('keeps the fallback project unsaved under autosave until it is edited', () => {
    vi.useFakeTimers();
    const handle = startAutosave();
    try {
      saveProject(docFromCurrent());
      deleteProjectById(currentProjectId());
      vi.advanceTimersByTime(600);
      handle.flush();
      expect(listProjects()).toEqual([]);

      useProjectStore.getState().renameProject('Edited scratch');
      vi.advanceTimersByTime(600);
      expect(listProjects().map((entry) => entry.name)).toEqual(['Edited scratch']);
    } finally {
      handle.stop();
      vi.useRealTimers();
    }
  });

  it('leaves every project in place when storage refuses the delete', () => {
    const other = stored('Other', '2026-01-01T00:00:00.000Z');
    saveProject(docFromCurrent());
    const current = currentProjectId();
    memory.failWrites = true;

    expect(deleteProjectById(other.meta.id)).toBe(false);
    expect(deleteProjectById(current)).toBe(false);

    expect(currentProjectId()).toBe(current);
    expect(loadProject(other.meta.id)?.meta.name).toBe('Other');
    expect(listProjects().map((entry) => entry.id)).toEqual([current, other.meta.id]);
  });

  it('does not reopen a deleted project from the copy it had before sign-in', async () => {
    saveProject(docFromCurrent());
    const guestMade = currentProjectId();
    publishAccountSession({ id: 'account-a', anonymous: false });
    // Deleting while signed in also reads, then deletes, the account's cloud copy,
    // and reads the cloud's list for what other devices added.
    const cloud = vi.fn(async () => ({ ok: true }));
    vi.stubGlobal('fetch', cloud);
    try {
      expect(deleteProjectById(guestMade)).toBe(true);
      expect(loadInitialDoc().meta.id).not.toBe(guestMade);
      await vi.waitFor(() => expect(cloud).toHaveBeenCalledTimes(3));
    } finally {
      vi.unstubAllGlobals();
      resetAccountSessionForTests();
    }
  });

  it('does not store the untouched fallback when a new project starts', async () => {
    saveProject(docFromCurrent());
    deleteProjectById(currentProjectId());
    const scratch = currentProjectId();

    expect(await startNewProject()).toBe(true);

    expect(currentProjectId()).not.toBe(scratch);
    expect(loadProject(scratch)).toBeNull();
    expect(listProjects()).toEqual([]);
  });
});

describe('dropMissingProject', () => {
  it('unlists a project whose data is gone, and nothing else', () => {
    const kept = stored('Kept', '2026-01-01T00:00:00.000Z');
    const gone = stored('Gone', '2026-02-01T00:00:00.000Z');
    memory.removeItem(`lb.erp.price-tags.project:${gone.meta.id}:v1`);

    expect(dropMissingProject(kept.meta.id)).toBe(false);
    // The open project lives in memory until its first save.
    expect(dropMissingProject(currentProjectId())).toBe(false);
    expect(dropMissingProject(gone.meta.id)).toBe(true);

    expect(listProjects().map((entry) => entry.id)).toEqual([kept.meta.id]);
  });

  it("still reports a missing project when storage won't unlist it", () => {
    const gone = stored('Gone', '2026-02-01T00:00:00.000Z');
    memory.removeItem(`lb.erp.price-tags.project:${gone.meta.id}:v1`);
    memory.failWrites = true;

    expect(dropMissingProject(gone.meta.id)).toBe(true);
    expect(listProjects().map((entry) => entry.id)).toEqual([gone.meta.id]);
  });
});

describe('subscribeProjects', () => {
  it('fires when the project index is written and stops after unsubscribe', () => {
    const handler = vi.fn();
    const unsubscribe = subscribeProjects(handler);
    stored('A', '2026-01-01T00:00:00.000Z');
    expect(handler).toHaveBeenCalled();

    handler.mockClear();
    unsubscribe();
    stored('B', '2026-01-01T00:00:00.000Z');
    expect(handler).not.toHaveBeenCalled();
  });
});

describe('duplicateName', () => {
  it('appends copy, then the next free number', () => {
    expect(duplicateName('Promo', [])).toBe('Promo copy');
    expect(duplicateName('Promo', ['Promo copy'])).toBe('Promo copy 2');
    expect(duplicateName('Promo', ['promo COPY', 'Promo copy 2'])).toBe('Promo copy 3');
  });

  it('strips an existing copy suffix before numbering', () => {
    expect(duplicateName('Promo copy 4', ['Promo copy'])).toBe('Promo copy 2');
    expect(duplicateName('   ', [])).toBe('Untitled copy');
  });
});

describe('cleanProjectName', () => {
  it('collapses whitespace and caps the length', () => {
    expect(cleanProjectName('  a \n b  ')).toBe('a b');
    expect(cleanProjectName('x'.repeat(500))).toHaveLength(120);
  });
});

function docFromCurrent(): ProjectDoc {
  const state = useProjectStore.getState();
  return {
    meta: state.meta,
    nodes: state.nodes,
    products: state.products,
    productOrder: state.productOrder,
    sheet: state.sheet,
    settings: state.settings,
  };
}
