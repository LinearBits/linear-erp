import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { emptyDoc } from '../store/defaults';
import { saveProject } from '../store/persistence';
import { useProjectStore } from '../store/projectStore';
import { MemoryStorage } from '../test/memoryStorage';
import { BACKUP_OUTCOME_TEXT, buildProjectBackup, downloadProjectBackup } from './projectBackup';

const memory = new MemoryStorage();
const clicked: Array<{ download: string }> = [];

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    localStorage: memory,
    dispatchEvent: () => true,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  };
  (globalThis as { URL?: unknown }).URL = {
    createObjectURL: () => 'blob:backup',
    revokeObjectURL: () => undefined,
  };
  (globalThis as { document?: unknown }).document = {
    body: { appendChild: () => undefined },
    createElement: () => {
      const anchor = {
        href: '',
        download: '',
        rel: '',
        style: { display: '' },
        click: () => clicked.push({ download: anchor.download }),
        remove: () => undefined,
      };
      return anchor;
    },
  };
});

beforeEach(() => {
  memory.clear();
  clicked.length = 0;
  useProjectStore.getState().loadDoc(emptyDoc('Ramadan shelf tags'));
});

describe('buildProjectBackup', () => {
  it('writes the live project, edits and all, as an importable file', () => {
    useProjectStore.getState().renameProject('Eid offers');

    const backup = buildProjectBackup();

    expect(backup?.from).toBe('memory');
    expect(backup?.fileName).toMatch(/^eid-offers-backup-\d{8}-\d{4}\.pricetag\.json$/);
    const parsed = JSON.parse(backup?.json ?? '{}') as {
      app: string;
      project: { meta: { name: string } };
    };
    expect(parsed.app).toBe('pricetag-studio');
    expect(parsed.project.meta.name).toBe('Eid offers');
  });

  it('falls back to what storage holds when the store itself is broken', () => {
    const stored = emptyDoc('Stored copy');
    saveProject(stored);
    const getState = vi.spyOn(useProjectStore, 'getState').mockImplementation(() => {
      throw new Error('store is gone');
    });

    try {
      const backup = buildProjectBackup();
      expect(backup?.from).toBe('storage');
      expect(backup?.fileName).toContain('stored-copy');
    } finally {
      getState.mockRestore();
    }
  });

  it('reports that there is nothing to save rather than throwing', () => {
    const getState = vi.spyOn(useProjectStore, 'getState').mockImplementation(() => {
      throw new Error('store is gone');
    });

    try {
      expect(buildProjectBackup()).toBeNull();
    } finally {
      getState.mockRestore();
    }
  });
});

describe('downloadProjectBackup', () => {
  it('saves the file and says so', () => {
    expect(downloadProjectBackup()).toBe('saved');
    expect(clicked).toHaveLength(1);
    expect(clicked[0]!.download).toContain('ramadan-shelf-tags-backup-');
  });

  it('never throws, whatever is wrong underneath', () => {
    const getState = vi.spyOn(useProjectStore, 'getState').mockImplementation(() => {
      throw new Error('store is gone');
    });

    try {
      expect(downloadProjectBackup()).toBe('empty');
    } finally {
      getState.mockRestore();
    }
    expect(BACKUP_OUTCOME_TEXT.empty).toBe('There was no project to back up.');
  });
});
