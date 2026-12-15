import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { TabConflict } from '../store/persistence';

const autosave = vi.hoisted(() => ({
  listener: null as ((conflict: TabConflict | null) => void) | null,
  raised: null as TabConflict | null,
  reloadStored: vi.fn(() => true),
  keepMine: vi.fn((_name?: string) => true),
}));

vi.mock('../store/persistence', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../store/persistence')>()),
  listProjects: () => [{ id: 'a', name: 'Summer sale' }],
  startAutosave: () => ({
    stop: () => undefined,
    flush: () => undefined,
    conflict: () => autosave.raised,
    isClean: () => true,
    reloadStored: autosave.reloadStored,
    keepMine: autosave.keepMine,
    subscribeConflict(listener: (conflict: TabConflict | null) => void) {
      autosave.listener = listener;
      return () => undefined;
    },
  }),
}));

const { bootStudio, conflictState, resolveConflict, subscribeConflictState } =
  await import('./studioSession');
const { useProjectStore } = await import('../store/projectStore');

beforeAll(() => {
  (globalThis as { window?: unknown }).window ??= {
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  };
});

beforeEach(() => {
  autosave.reloadStored.mockReset().mockReturnValue(true);
  autosave.keepMine.mockReset().mockReturnValue(true);
});

describe('studio session', () => {
  it("boots once, the first studio page's fresh load", () => {
    expect(bootStudio()).toBe(true);
    expect(bootStudio()).toBe(false);
  });

  it("reports another tab's clash to every page", () => {
    const seen = vi.fn();
    const stop = subscribeConflictState(seen);
    autosave.listener?.({ kind: 'changed' } as TabConflict);
    expect(seen).toHaveBeenCalled();
    expect(conflictState().conflict?.kind).toBe('changed');
    stop();
  });

  it("keeps this tab's version as a numbered copy when the project changed", () => {
    useProjectStore.setState({
      meta: { ...useProjectStore.getState().meta, name: 'Summer sale' },
    });
    autosave.listener?.({ kind: 'changed' } as TabConflict);
    expect(resolveConflict('keep', () => undefined)).toBe(true);
    expect(autosave.keepMine).toHaveBeenCalledWith('Summer sale copy');
  });

  it('flags a copy that could not be saved', () => {
    autosave.keepMine.mockReturnValue(false);
    autosave.listener?.({ kind: 'deleted' } as TabConflict);
    expect(resolveConflict('keep', () => undefined)).toBe(false);
    expect(autosave.keepMine).toHaveBeenCalledWith('Summer sale');
    expect(conflictState().keepFailed).toBe(true);
  });

  it('shows a clash the last visit left unresolved', async () => {
    vi.resetModules();
    autosave.raised = { kind: 'changed' } as TabConflict;
    try {
      const reopened = await import('./studioSession');
      expect(reopened.conflictState().conflict).toBeNull();
      reopened.bootStudio();
      expect(reopened.conflictState()).toEqual({ conflict: autosave.raised, keepFailed: false });
    } finally {
      autosave.raised = null;
    }
  });

  it('goes to the dashboard when the reloaded project is gone', () => {
    const onGone = vi.fn();
    autosave.reloadStored.mockReturnValue(false);
    resolveConflict('reload', onGone);
    expect(onGone).toHaveBeenCalledOnce();
  });
});
