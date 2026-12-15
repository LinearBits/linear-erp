import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';

const hoisted = vi.hoisted(() => ({
  state: null as unknown as ProjectState,
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const hook = (selector: (state: ProjectState) => unknown) => selector(hoisted.state);
  Object.assign(hook, actual.useProjectStore);
  return { ...actual, useProjectStore: hook };
});

const { emptyDoc } = await import('../../store/defaults');
const { useProjectStore } = await import('../../store/projectStore');
const { ProjectSettingsDialog } = await import('./ProjectSettingsDialog');

function renderDialog(
  open = true,
  initialTab: 'general' | 'variables' | 'storage' | 'shortcuts' = 'general',
): string {
  return renderToStaticMarkup(
    createElement(ProjectSettingsDialog, {
      open,
      onClose: () => {},
      initialTab,
    }),
  );
}

beforeEach(() => {
  const doc = emptyDoc('Project Settings Test');
  hoisted.state = {
    ...useProjectStore.getState(),
    ...doc,
    settings: {
      ...doc.settings,
      currency: 'USD',
      locale: 'en-US',
      storeName: 'SuperMart',
      vatRate: 0.15,
      charmEnding: '0.99',
      unitPriceBasis: '100g',
    },
  };
});

describe('ProjectSettingsDialog', () => {
  it('renders nothing when closed', () => {
    expect(renderDialog(false)).toBe('');
  });

  it('renders accessible modal with tablist and general project settings', () => {
    const html = renderDialog(true, 'general');
    expect(html).toContain('role="dialog"');
    expect(html).toContain('aria-modal="true"');
    expect(html).toContain('Project Settings');
    expect(html).toContain('General &amp; Pricing');
    expect(html).toContain('Dynamic Variables');
    expect(html).toContain('Storage &amp; Backups');
    expect(html).toContain('Shortcuts');
    expect(html).toContain('Store Name (printed on badges/tags)');
    expect(html).toContain('Charm Pricing Ending');
    expect(html).toContain('Default VAT / Sales Tax Rate');
    expect(html).toContain('Done');
  });

  it('renders storage tab with quota and download action', () => {
    const html = renderDialog(true, 'storage');
    expect(html).toContain('Browser Storage Quota');
    expect(html).toContain('Download JSON Backup');
  });

  it('renders shortcuts tab with key bindings', () => {
    const html = renderDialog(true, 'shortcuts');
    expect(html).toContain('project-settings-dialog__shortcuts-grid');
    expect(html).toContain('<kbd>');
  });
});
