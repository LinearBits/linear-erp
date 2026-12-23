import { createElement, isValidElement, type ReactElement, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ProjectCard } from './ProjectCard';

const noop = () => undefined;

function renderCard(name: string): string {
  return renderToStaticMarkup(
    createElement(ProjectCard, {
      summary: {
        id: 'proj_1',
        name,
        updatedAt: '2026-09-01T10:00:00.000Z',
        labelCount: 3,
        productCount: 12,
      },
      isCurrent: false,
      liveDoc: null,
      now: Date.parse('2026-09-16T10:00:00.000Z'),
      highlight: false,
      onOpen: noop,
      onDuplicate: noop,
      onExport: noop,
      onRename: noop,
      onDelete: noop,
    }),
  );
}

describe('ProjectCard', () => {
  it('names the whole project in the tooltip of its ellipsised title', () => {
    const name = 'Ramadan weekly offers — every branch, every aisle, all month';
    const html = renderCard(name);
    expect(html).toContain(`title="Open “${name}” in the studio · F2 to rename"`);
    // The icon-only menu button uses the shared tooltip instead.
    expect(html).toMatch(
      /class="dash-icon-button dash-menu__trigger" aria-label="Actions for [^"]+"(?: tabindex="0")? data-tip="More actions"/,
    );
    expect(html.match(/title=/g)).toHaveLength(2);
  });

  it('lets an Arabic title set its own direction', () => {
    expect(renderCard('عروض رمضان')).toMatch(
      /<h3 class="dash-project__title" id="[^"]+" dir="auto">/,
    );
  });
});

describe('ProjectCard menu focus', () => {
  const summary = {
    id: 'proj_1',
    name: 'Weekly offers',
    updatedAt: '2026-09-01T10:00:00.000Z',
    labelCount: 3,
    productCount: 12,
  };

  type MenuProps = {
    items?: Array<{ id: string; onSelect(): void }> | undefined;
    triggerRef?: { current: unknown } | undefined;
    children?: ReactNode | undefined;
  };

  function findMenu(node: ReactNode): ReactElement<MenuProps> | null {
    if (Array.isArray(node)) {
      for (const child of node) {
        const found = findMenu(child);
        if (found) return found;
      }
      return null;
    }
    if (!isValidElement<MenuProps>(node)) return null;
    if (node.props.items && node.props.triggerRef) return node;
    return findMenu(node.props.children);
  }

  /** The card's menu choices from a real render, with a stand-in menu button. */
  function cardMenu() {
    const handlers = {
      onOpen: vi.fn(),
      onDuplicate: vi.fn(),
      onExport: vi.fn(),
      onRename: vi.fn(),
      onDelete: vi.fn(),
    };
    let card: ReactNode = null;
    const Probe = () => {
      card = ProjectCard({
        summary,
        isCurrent: false,
        liveDoc: null,
        now: Date.parse('2026-09-16T10:00:00.000Z'),
        highlight: false,
        ...handlers,
      });
      return null;
    };
    renderToStaticMarkup(createElement(Probe));
    const menu = findMenu(card);
    const { items, triggerRef } = menu?.props ?? {};
    if (!items || !triggerRef) throw new Error('The card has no menu');
    const trigger = { focus: vi.fn() };
    triggerRef.current = trigger;
    const choose = (id: string) => {
      const item = items.find((entry) => entry.id === id);
      if (!item) throw new Error(`No ${id} item`);
      item.onSelect();
    };
    return { choose, trigger, handlers };
  }

  it('hands focus back to the menu button after exporting a file', () => {
    const { choose, trigger, handlers } = cardMenu();
    choose('export');
    expect(handlers.onExport).toHaveBeenCalledWith('proj_1');
    expect(trigger.focus).toHaveBeenCalledOnce();
  });

  it('parks focus on the menu button before a duplicate that may fail', () => {
    const { choose, trigger, handlers } = cardMenu();
    choose('duplicate');
    expect(handlers.onDuplicate).toHaveBeenCalledWith('proj_1');
    expect(trigger.focus).toHaveBeenCalledOnce();
    // Focus goes first, so a copy that works can still move it to its card.
    expect(trigger.focus.mock.invocationCallOrder[0]).toBeLessThan(
      handlers.onDuplicate.mock.invocationCallOrder[0]!,
    );
  });

  it('leaves focus to the choices that move it themselves', () => {
    const { choose, trigger, handlers } = cardMenu();
    choose('open');
    choose('rename');
    choose('delete');
    expect(handlers.onOpen).toHaveBeenCalledWith('proj_1');
    expect(handlers.onDelete).not.toHaveBeenCalled();
    expect(trigger.focus).not.toHaveBeenCalled();
  });
});

describe('ProjectCard state changes', () => {
  const summary = {
    id: 'proj_1',
    name: 'عروض رمضان',
    updatedAt: '2026-09-01T10:00:00.000Z',
    labelCount: 3,
    productCount: 12,
  };

  type Handlers = {
    className?: string | undefined;
    children?: ReactNode | undefined;
    items?: Array<{ id: string; onSelect(): void }> | undefined;
    onKeyDown?: ((event: unknown) => void) | undefined;
    onBlur?: (() => void) | undefined;
  };

  function find(
    node: ReactNode,
    match: (props: Handlers, type: unknown) => boolean,
  ): Handlers | null {
    if (Array.isArray(node)) {
      for (const child of node) {
        const found = find(child, match);
        if (found) return found;
      }
      return null;
    }
    if (!isValidElement<Handlers>(node)) return null;
    if (match(node.props, node.type)) return node.props;
    return find(node.props.children, match);
  }

  const byClass = (name: string) => (props: Handlers) => props.className === name;

  /**
   * The card as it renders after `act` runs against its first render: a
   * state change made while rendering is applied in a second pass.
   */
  function cardAfter(act: (card: ReactNode) => void, isCurrent = false) {
    let card = null as ReactNode;
    let acted = false;
    const onRename = vi.fn();
    const Probe = () => {
      card = ProjectCard({
        summary,
        isCurrent,
        liveDoc: null,
        now: Date.parse('2026-09-16T10:00:00.000Z'),
        highlight: false,
        onOpen: noop,
        onDuplicate: noop,
        onExport: noop,
        onRename,
        onDelete: noop,
      });
      if (!acted) {
        acted = true;
        act(card);
      }
      return null;
    };
    renderToStaticMarkup(createElement(Probe));
    return { card, onRename };
  }

  const key = (name: string) => ({
    key: name,
    preventDefault: noop,
    stopPropagation: noop,
  });

  function renaming() {
    const { card, onRename } = cardAfter((first) =>
      find(first, byClass('dash-project__open'))?.onKeyDown?.(key('F2')),
    );
    const input = find(card, byClass('dash-project__rename'));
    if (!input) throw new Error('F2 did not start a rename');
    return { input, onRename };
  }

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('hands focus back to the title after Enter or Escape', () => {
    const frame = vi.fn();
    vi.stubGlobal('requestAnimationFrame', frame);
    renaming().input.onKeyDown?.(key('Enter'));
    renaming().input.onKeyDown?.(key('Escape'));
    expect(frame).toHaveBeenCalledTimes(2);
  });

  it('leaves focus where the user clicked when a rename loses focus', () => {
    // Pulling it back to the card swallowed typing in the project search.
    const frame = vi.fn();
    vi.stubGlobal('requestAnimationFrame', frame);
    renaming().input.onBlur?.();
    expect(frame).not.toHaveBeenCalled();
  });

  it("confirms a delete with the name isolated and says it's permanent", () => {
    const confirmDelete = (first: ReactNode) =>
      find(first, (props) => Boolean(props.items))
        ?.items?.find((item) => item.id === 'delete')
        ?.onSelect();
    for (const isCurrent of [false, true]) {
      const html = renderToStaticMarkup(cardAfter(confirmDelete, isCurrent).card as ReactElement);
      expect(html).toContain('<p class="dash-project__confirm-title" id="');
      expect(html).toContain('Delete “<bdi>عروض رمضان</bdi>”?');
      expect(html).toContain('This can’t be undone.');
    }
  });
});
