import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';

// renderToStaticMarkup reads zustand's server snapshot, so state is fed directly.
const hoisted = vi.hoisted(() => ({
  state: null as unknown as ProjectState,
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const hook = (selector: (state: ProjectState) => unknown) => selector(hoisted.state);
  Object.assign(hook, actual.useProjectStore);
  return { ...actual, useProjectStore: hook };
});

const { useProjectStore } = await import('../../store/projectStore');
const { PALETTE_RETURN_FOCUS } = await import('./editorChrome');
const { Toolbar } = await import('./Toolbar');

beforeEach(() => {
  hoisted.state = useProjectStore.getState();
});

const noop = () => {};

function renderToolbar(): string {
  return renderToStaticMarkup(
    createElement(Toolbar, {
      view: 'design',
      onViewChange: noop,
      onOpenExport: noop,
      onOpenTemplates: noop,
      onOpenCommand: noop,
      onOpenPreflight: noop,
      onOpenSettings: noop,
      onGoHome: noop,
      focusMode: false,
      onToggleFocus: noop,
      mobilePanel: null,
      onToggleMobilePanel: noop,
    }),
  );
}

describe('Toolbar project name', () => {
  it('takes its direction from the name, so Arabic names read right to left', () => {
    expect(renderToolbar()).toMatch(
      /<input class="toolbar__name" dir="auto"[^>]*aria-label="Project name"/,
    );
  });

  it('names the project in its tooltip, since narrow toolbars cut it short', () => {
    hoisted.state = {
      ...useProjectStore.getState(),
      meta: {
        ...useProjectStore.getState().meta,
        name: 'Ramadan weekend offers for all branches',
      },
    };
    expect(renderToolbar()).toMatch(
      /<input class="toolbar__name"[^>]*data-tip="Rename “Ramadan weekend offers for all branches”"/,
    );

    hoisted.state = {
      ...hoisted.state,
      meta: { ...hoisted.state.meta, name: '  ' },
    };
    expect(renderToolbar()).toMatch(/<input class="toolbar__name"[^>]*data-tip="Rename project"/);
  });
});

describe('Toolbar focus targets', () => {
  it('has the controls that take focus back from dialogs opened in Quick actions', () => {
    const markup = renderToolbar();
    expect(markup.startsWith('<header class="toolbar"')).toBe(true);
    const toolbarTargets = Object.values(PALETTE_RETURN_FOCUS).filter((selector) =>
      selector.startsWith('.toolbar '),
    );
    expect(toolbarTargets).toHaveLength(6);
    const buttons = [...markup.matchAll(/<button [^>]*>/g)].map((match) => match[0]);
    for (const selector of toolbarTargets) {
      const label = /^\.toolbar \[aria-label="([^"]+)"\]$/.exec(selector)?.[1];
      expect(label, selector).toBeDefined();
      expect(
        buttons.filter((tag) => tag.includes(`aria-label="${label}"`)),
        selector,
      ).toHaveLength(1);
    }
  });
});

describe('Toolbar save status', () => {
  it('keeps a readable status when narrow layouts hide the label', () => {
    const markup = renderToolbar();
    const from = markup.indexOf('class="toolbar__save-status"');
    // Everything up to the failure announcement that follows the status.
    const status = markup.slice(from, markup.indexOf('role="status"', from));
    expect(status).toContain('<span class="toolbar__save-label" aria-hidden="true">Saved</span>');
    expect(status).toContain('<span class="sr-only">Saved</span>');
  });

  it("says saving is paused while another tab's change holds it", () => {
    hoisted.state = {
      ...useProjectStore.getState(),
      savePaused: true,
      saveFailed: true,
    };
    const markup = renderToolbar();
    const from = markup.indexOf('class="toolbar__save-status"');
    const status = markup.slice(from, markup.indexOf('role="status"', from));
    expect(status).toContain('data-state="paused"');
    expect(status).toMatch(/data-tip="[^"]*in another tab, so changes[^"]*"/);
    expect(status).toContain('>Saving paused</span>');
    expect(status).not.toContain('>Saved<');
  });
});

describe('Toolbar tooltips', () => {
  it('uses the shared tooltip everywhere', () => {
    const markup = renderToolbar();
    expect(markup).toContain('<header class="toolbar" data-tip-group="">');
    expect(markup).toMatch(
      /data-tip="Undo" data-tip-shortcut="(⌘Z|Ctrl\+Z)" aria-keyshortcuts="(Meta|Control)\+Z"/,
    );
    expect(markup).not.toContain('title=');
    // The page renders the one tooltip; the toolbar no longer renders its own.
    expect(markup).not.toContain('class="tooltip"');
  });
});

describe('Toolbar view tabs', () => {
  it('names the print sheet tab even where only its short label shows', () => {
    const markup = renderToolbar();
    const tab = markup.match(/<button[^>]*data-view="sheet"[^>]*>/)?.[0];
    expect(tab).toContain('aria-label="Print sheet"');
    expect(tab).toContain('role="tab"');
    // The compact "Print" is decoration; the name comes from the label.
    expect(markup).toContain(
      '<span class="toolbar__view-label--compact" aria-hidden="true">Print</span>',
    );
  });
});
