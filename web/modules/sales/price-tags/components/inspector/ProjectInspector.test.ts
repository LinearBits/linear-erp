import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { formatDateTime } from '@erp/kit/format';
import { STORAGE_BUDGET_BYTES, storageNote } from '../../lib/storage';
import { emptyDoc } from '../../store/defaults';
import { saveProject } from '../../store/persistence';
import type { ProjectState } from '../../store/projectStore';
import { MemoryStorage } from '../../test/memoryStorage';
import { SHORTCUT_GROUPS } from '../editor/editorChrome';
import { ProjectInspector, projectShortcutRows } from './ProjectInspector';

// renderToStaticMarkup reads zustand's initial state, so a test lays the
// fields it needs over that state.
const hoisted = vi.hoisted(() => ({
  state: {} as Partial<ProjectState>,
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const store = actual.useProjectStore;
  const hook = (selector: (state: ProjectState) => unknown) =>
    selector({ ...store.getInitialState(), ...hoisted.state });
  Object.assign(hook, store);
  return { ...actual, useProjectStore: hook };
});

describe('projectShortcutRows', () => {
  it('spells modifier keys out on Windows and Linux', () => {
    const keys = projectShortcutRows('other').flatMap((row) => row.keys);

    expect(keys.join(' ')).not.toMatch(/[⌘⇧⌥⌃]/);
    expect(keys).toContain('Ctrl+Z');
    expect(keys).toContain('Ctrl+Shift+Z');
    expect(keys).toContain('Ctrl+D');
    expect(keys).toContain('Ctrl+Shift+H');
    expect(keys).toContain('Ctrl+Alt+C');
  });

  it('uses the Mac glyphs on macOS', () => {
    const keys = projectShortcutRows('mac').flatMap((row) => row.keys);

    expect(keys).toContain('⌘Z');
    expect(keys).toContain('⇧⌘Z');
    expect(keys).toContain('⌘C');
    expect(keys).toContain('⌥⌘V');
    expect(keys.join(' ')).not.toContain('Ctrl');
  });

  it('lists every row of the shortcut dialog, style and drag modifiers included', () => {
    const rows = projectShortcutRows('mac');

    expect(rows.map((row) => row.label)).toEqual(
      SHORTCUT_GROUPS.flatMap((group) => group.entries.map((entry) => entry.label)),
    );
    expect(rows).toContainEqual({
      keys: ['⌥⌘C', '⌥⌘V'],
      label: 'Copy / paste style',
    });
    expect(rows).toContainEqual({
      keys: ['⌘Drag'],
      label: 'Move or resize without snapping',
    });
  });
});

describe('project switcher edit times', () => {
  const memory = new MemoryStorage();

  beforeAll(() => {
    (globalThis as { window?: unknown }).window = {
      localStorage: memory,
      dispatchEvent: () => true,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    };
  });

  afterAll(() => {
    delete (globalThis as { window?: unknown }).window;
  });

  beforeEach(() => memory.clear());

  afterEach(() => {
    hoisted.state = {};
  });

  const render = () => renderToStaticMarkup(createElement(ProjectInspector));

  it('words edit times like the dashboard, with the same tooltip', () => {
    const older = emptyDoc("Last month's offers");
    older.meta.updatedAt = new Date(Date.now() - 8 * 86_400_000).toISOString();
    expect(saveProject(older)).toBe(true);
    const html = render();
    expect(html).toContain('>last week</time>');
    expect(html).toContain(`title="${formatDateTime(older.meta.updatedAt)}"`);
  });

  it('words the storage note as the dashboard does', () => {
    const note = (html: string) => html.slice(html.indexOf('<p class="storage-card__note"'));
    expect(note(render())).toContain(`data-level="ok">${storageNote('ok')}`);
    memory.setItem('lb.erp.price-tags.photos', 'x'.repeat(STORAGE_BUDGET_BYTES * 0.75));
    expect(note(render())).toContain(
      `data-level="warn"><strong>75% used. </strong>${storageNote('warn')}`,
    );
  });

  it('points a failed save at a project file, as the storage note does', () => {
    expect(render()).not.toContain('class="project-alert"');
    hoisted.state = { saveFailed: true };
    const html = render();
    const start = html.indexOf('<div class="project-alert" role="alert">');
    expect(start).toBeGreaterThan(-1);
    const alert = html.slice(start, html.indexOf('</div>', start));
    expect(alert).toContain(
      'browser storage may be full. Export a project file or delete old projects to avoid losing work.',
    );
    expect(alert).not.toContain('JSON');
  });
});
