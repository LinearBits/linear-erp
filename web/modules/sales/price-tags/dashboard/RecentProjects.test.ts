import { createElement, isValidElement, type ComponentProps, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi, type Mock } from 'vitest';
import type { ProjectSummary } from '../lib/types';
import { ProjectCard } from './ProjectCard';
import { RecentProjects } from './RecentProjects';

type CardProps = ComponentProps<typeof ProjectCard>;
type ListProps = ComponentProps<typeof RecentProjects>;

const frames: Array<() => void> = [];
const media = { narrow: false };

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    requestAnimationFrame: (callback: () => void) => frames.push(callback),
    matchMedia: (query: string) => ({
      matches: media.narrow && query === '(max-width: 400px)',
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }),
  };
});

afterAll(() => {
  delete (globalThis as { window?: unknown }).window;
});

beforeEach(() => {
  frames.length = 0;
  media.narrow = false;
});

/** Runs what waited for the list to re-render. */
function nextFrame(): void {
  for (const callback of frames.splice(0)) callback();
}

function project(id: string, day: number): ProjectSummary {
  return {
    id,
    name: `Project ${id}`,
    updatedAt: `2026-09-${String(day).padStart(2, '0')}T10:00:00.000Z`,
    labelCount: 1,
    productCount: 0,
  };
}

const PROJECTS = [project('a', 3), project('b', 2), project('c', 1)];

function cardsIn(node: ReactNode, found: Map<string, CardProps>): void {
  if (Array.isArray(node)) {
    for (const child of node) cardsIn(child, found);
    return;
  }
  if (!isValidElement<{ children?: ReactNode | undefined }>(node)) return;
  if (node.type === ProjectCard) {
    const props = node.props as CardProps;
    found.set(props.summary.id, props);
    return;
  }
  cardsIn(node.props.children, found);
}

function listProps(handlers: Partial<ListProps> = {}): ListProps {
  return {
    projects: PROJECTS,
    currentId: 'none',
    liveDoc: null,
    now: Date.parse('2026-09-16T10:00:00.000Z'),
    highlightId: null,
    writable: true,
    searchRef: { current: null },
    onOpen: vi.fn(),
    onDuplicate: vi.fn(() => null),
    onExport: vi.fn(),
    onRename: vi.fn(),
    onDelete: vi.fn(),
    onNewProject: vi.fn(),
    onImport: vi.fn(),
    ...handlers,
  };
}

/**
 * The list's cards from a real render, each with a stand-in title button, as
 * a browser would have them once the list is on screen.
 */
function renderList(handlers: Partial<ListProps> = {}) {
  let tree: ReactNode = null;
  const props = listProps(handlers);
  const Probe = () => {
    tree = RecentProjects(props);
    return null;
  };
  renderToStaticMarkup(createElement(Probe));
  const cards = new Map<string, CardProps>();
  cardsIn(tree, cards);
  const buttons: Array<{ id: string; focus: Mock }> = [];
  const card = (id: string) => {
    const found = cards.get(id);
    if (!found) throw new Error(`No card for ${id}`);
    return found;
  };
  const mount = (id: string) => {
    const button = { id, focus: vi.fn() };
    card(id).registerOpen?.(button as unknown as HTMLButtonElement);
    buttons.push(button);
  };
  const unmount = (id: string) => card(id).registerOpen?.(null);
  for (const id of cards.keys()) mount(id);
  /** Every focus() call so far, in order, by card id. */
  const focused = () =>
    buttons
      .flatMap((button) =>
        button.focus.mock.invocationCallOrder.map((order) => ({
          id: button.id,
          order,
        })),
      )
      .sort((a, b) => a.order - b.order)
      .map((call) => call.id);
  return { card, mount, unmount, focused };
}

describe('RecentProjects focus after a card action', () => {
  it('hands focus to the next card after a delete, or the previous one', () => {
    const list = renderList({
      onDelete: (id: string) => list.unmount(id),
    });
    list.card('b').onDelete('b');
    expect(list.focused()).toEqual([]);
    nextFrame();
    expect(list.focused()).toEqual(['c']);

    const last = renderList({
      onDelete: (id: string) => last.unmount(id),
    });
    last.card('c').onDelete('c');
    nextFrame();
    expect(last.focused()).toEqual(['b']);
  });

  it('keeps focus on a card whose delete storage refused', () => {
    const list = renderList();
    list.card('b').onDelete('b');
    nextFrame();
    expect(list.focused()).toEqual(['b']);
  });

  it('moves focus to a copy once, and never again when cards re-render', () => {
    const list = renderList({
      projects: [project('copy', 4), ...PROJECTS],
      onDuplicate: () => 'copy',
    });
    // The copy's card appears in the render that follows the action.
    list.unmount('copy');
    list.card('a').onDuplicate('a');
    list.mount('copy');
    nextFrame();
    expect(list.focused()).toEqual(['copy']);

    // A search that empties and refills the list mounts every card again;
    // none of them may pull focus away from the search box.
    for (const id of ['a', 'b', 'c']) list.mount(id);
    nextFrame();
    expect(list.focused()).toEqual(['copy']);
  });

  it("leaves focus alone when the copy isn't on screen", () => {
    const list = renderList({ onDuplicate: () => 'copy' });
    list.card('a').onDuplicate('a');
    nextFrame();
    expect(list.focused()).toEqual([]);
  });

  it('only moves focus on open or rename when the card left the list', () => {
    let dropped = false;
    const leave = (id: string) => {
      if (dropped) list.unmount(id);
    };
    const list = renderList({ onOpen: leave, onRename: leave });
    list.card('a').onOpen('a');
    list.card('b').onRename('b', 'Renamed');
    nextFrame();
    expect(list.focused()).toEqual([]);

    // A project whose data had gone is reported and taken off the list.
    dropped = true;
    list.card('a').onOpen('a');
    nextFrame();
    expect(list.focused()).toEqual(['b']);
    list.card('c').onRename('c', 'No longer matches the search');
    nextFrame();
    expect(list.focused()).toEqual(['b', 'b']);
  });
});

const SEVEN = [...'defg'].map((id) => project(id, 1)).concat(PROJECTS);

describe('RecentProjects search field', () => {
  // The field appears once there are more than six projects.

  const field = () => {
    const html = renderToStaticMarkup(
      createElement(RecentProjects, listProps({ projects: SEVEN })),
    );
    return html.match(/<input[^>]*class="dash-search__input"[^>]*>/)?.[0];
  };

  it('lets an Arabic query set its own direction', () => {
    expect(field()).toContain('dir="auto"');
  });

  it('shortens its hint on the narrowest phones', () => {
    expect(field()).toContain('placeholder="Search projects"');
    media.narrow = true;
    expect(field()).toContain('placeholder="Search"');
    expect(field()).toContain('aria-label="Search projects"');
  });

  it('reads and filters by a search the page keeps', () => {
    const setQuery = vi.fn();
    const list = renderList({ projects: SEVEN, search: ['g', setQuery] });
    expect(() => list.card('g')).not.toThrow();
    expect(() => list.card('a')).toThrow();
    const html = renderToStaticMarkup(
      createElement(RecentProjects, listProps({ projects: SEVEN, search: ['g', setQuery] })),
    );
    expect(html).toContain('value="g"');
  });
});

describe('Project view', () => {
  it('keeps the same projects and sort controls in the compact project list', () => {
    const renderView = (mode: 'grid' | 'list') =>
      renderToStaticMarkup(
        createElement(RecentProjects, listProps({ projects: SEVEN, view: [mode, vi.fn()] })),
      );
    const grid = renderView('grid');
    const list = renderView('list');
    expect(grid).toContain('data-view="grid"');
    expect(list).toContain('data-view="list"');
    expect(list).toMatch(/aria-label="Project list"[^>]*aria-pressed="true"/);
    expect(list).toContain('aria-label="Sort projects"');
    expect(list.match(/class="dash-projects__item"/g)?.length).toBe(
      grid.match(/class="dash-projects__item"/g)?.length,
    );
  });
});
