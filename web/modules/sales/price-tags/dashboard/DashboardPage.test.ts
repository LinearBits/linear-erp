import { createElement, isValidElement, type ReactElement, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { emptyDoc } from '../store/defaults';
import { saveProject } from '../store/persistence';
import { MemoryStorage } from '../test/memoryStorage';
import {
  DashboardPage,
  DashboardToastCard,
  DashboardToastRegion,
  toastTimeout,
} from './DashboardPage';
import { GettingStarted } from './GettingStarted';

const memory = new MemoryStorage();
const frames: Array<() => void> = [];

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    location: { pathname: '/', search: '', hash: '' },
    localStorage: memory,
    matchMedia: () => ({
      matches: false,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }),
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => true,
    requestAnimationFrame: (callback: () => void) => frames.push(callback),
  };
});

afterEach(() => {
  memory.failWrites = false;
  memory.clear();
  frames.length = 0;
  delete (globalThis as { document?: unknown }).document;
});

afterAll(() => {
  delete (globalThis as { window?: unknown }).window;
});

type Found = ReactElement<{ children?: ReactNode | undefined; className?: string | undefined }>;

function findElement(node: ReactNode, match: (element: Found) => boolean): Found | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findElement(child, match);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement<{ children?: ReactNode | undefined }>(node)) return null;
  const element = node as Found;
  if (match(element)) return element;
  return findElement(element.props.children, match);
}

describe('DashboardPage', () => {
  it('shows the tab conflict banner right under the header', () => {
    const html = renderToStaticMarkup(
      createElement(DashboardPage, {
        banner: createElement('div', { className: 'tab-conflict' }, 'Changed elsewhere'),
      }),
    );
    expect(html).toMatch(
      /<\/a><\/div><\/div><div class="tab-conflict">Changed elsewhere<\/div><section/,
    );
    expect(html).toContain('aria-label="Price tag projects"');
    expect(html).not.toContain('<main');
  });

  it('promises saving on a first run only while the browser can save', () => {
    const empty = (html: string) => html.slice(html.indexOf('<div class="dash-empty">'));

    const saving = empty(renderToStaticMarkup(createElement(DashboardPage)));
    expect(saving).toContain('Your projects will live here');
    expect(saving).toContain('saved in this browser as you work');

    memory.failWrites = true;
    const blocked = empty(renderToStaticMarkup(createElement(DashboardPage)));
    expect(blocked).toContain('Work won’t be kept in this browser');
    expect(blocked).toContain('export a project file to keep your work');
    expect(blocked).not.toContain('saved in this browser');
    expect(blocked).not.toContain('will live here');
    // The same actions stay: design from a template or open a project file.
    expect(blocked).toContain('Browse templates');
    expect(blocked).toContain('Import a project file');
  });

  it('lets an Arabic project name set its direction in Continue', () => {
    expect(saveProject(emptyDoc('عروض رمضان الكبرى'))).toBe(true);
    const html = renderToStaticMarkup(createElement(DashboardPage));
    expect(html).toContain('<span class="dash-cta__name" dir="auto">عروض رمضان الكبرى</span>');
  });

  describe('dismissing the getting started checklist', () => {
    /** The page's rail and checklist from a real render. */
    function renderRail() {
      let tree: ReactNode = null;
      const Probe = () => {
        tree = DashboardPage({});
        return null;
      };
      renderToStaticMarkup(createElement(Probe));
      const rail = findElement(tree, (element) => element.type === 'aside');
      const checklist = findElement(tree, (element) => element.type === GettingStarted);
      if (!rail || !checklist) throw new Error('No rail checklist');
      const next = {
        offsetParent: {},
        getAttribute: () => null,
        focus: vi.fn(),
      };
      (rail as unknown as { ref: { current: unknown } }).ref.current = {
        querySelectorAll: () => [next],
      };
      const body = {};
      const page = { body, activeElement: body as unknown };
      (globalThis as { document?: unknown }).document = page;
      const dismiss = () => (checklist.props as unknown as { onDismiss(): void }).onDismiss();
      return { next, page, dismiss };
    }

    it("hands focus to the rail's next control once the card is gone", () => {
      const { next, dismiss } = renderRail();
      dismiss();
      expect(next.focus).not.toHaveBeenCalled();
      for (const callback of frames.splice(0)) callback();
      expect(next.focus).toHaveBeenCalledOnce();
    });

    it('leaves focus alone when something else already has it', () => {
      const { next, page, dismiss } = renderRail();
      dismiss();
      page.activeElement = { id: 'search' };
      for (const callback of frames.splice(0)) callback();
      expect(next.focus).not.toHaveBeenCalled();
    });
  });

  it('gives its icon buttons the shared tooltip, not a native one', () => {
    const html = renderToStaticMarkup(createElement(DashboardPage));
    expect(html).toMatch(
      /aria-label="Dismiss the getting started checklist"(?: tabindex="0")? data-tip="Dismiss"/,
    );
    expect(html).toContain('data-tip="New design — start from a template"');
    expect(html).not.toMatch(/<(button|a)[^>]*title=/);
  });
});

const ERROR = {
  tone: 'error',
  message: 'Couldn’t export that project.',
  key: 1,
} as const;
const SUCCESS = {
  tone: 'success',
  message: 'Exported “Summer”',
  key: 2,
} as const;

describe('dashboard toast', () => {
  const region = (toast: typeof ERROR | typeof SUCCESS | null) =>
    renderToStaticMarkup(
      createElement(DashboardToastRegion, {
        toast,
        onDismiss: () => {},
        onHoldChange: () => {},
      }),
    );

  it("gives an error the studio's Dismiss button in the alert slot", () => {
    const html = region(ERROR);
    expect(html).toContain(
      '<div role="status" aria-live="polite"></div><div role="alert"><div class="dash-toast" data-tone="error">',
    );
    expect(html).toMatch(
      /<button type="button" class="dash-toast__close" aria-label="Dismiss message"(?: tabindex="0")? data-tip="Dismiss"><svg[^>]*aria-hidden="true"/,
    );
    // Appearing must not pull focus away from what the user was doing.
    expect(html).not.toMatch(/autofocus/i);
    expect(html).not.toMatch(/tabindex="(?!0")/);
  });

  it('keeps a success message to the polite slot, with no button', () => {
    const html = region(SUCCESS);
    expect(html).toContain(
      '<div role="status" aria-live="polite"><div class="dash-toast" data-tone="success">',
    );
    expect(html).toContain('<div role="alert"></div>');
    expect(html).not.toContain('<button');
    expect(region(null)).toBe(
      '<div class="dash-toast-region"><div role="status" aria-live="polite"></div><div role="alert"></div></div>',
    );
  });

  it('times each tone, and waits while the toast holds focus', () => {
    expect(toastTimeout(ERROR, false)).toBe(7000);
    expect(toastTimeout(SUCCESS, false)).toBe(3200);
    expect(toastTimeout(ERROR, true)).toBeNull();
    expect(toastTimeout(null, false)).toBeNull();
  });

  type CardProps = {
    className?: string | undefined;
    children?: ReactNode | undefined;
    onFocus(event: unknown): void;
    onBlur(event: unknown): void;
    onClick?: (() => void) | undefined;
  };

  /** The card element from a real render, so its handlers can run. */
  function card() {
    const onDismiss = vi.fn();
    const onHoldChange = vi.fn();
    let root: ReactElement<CardProps> | null = null;
    const Probe = () => {
      root = DashboardToastCard({
        toast: ERROR,
        onDismiss,
        onHoldChange,
      }) as ReactElement<CardProps>;
      return null;
    };
    renderToStaticMarkup(createElement(Probe));
    if (!root) throw new Error('The toast did not render');
    const element: ReactElement<CardProps> = root;
    const children = [element.props.children].flat() as ReactNode[];
    const button = children.find(
      (child): child is ReactElement<CardProps> =>
        isValidElement<CardProps>(child) && child.type === 'button',
    );
    if (!button) throw new Error('No Dismiss button');
    const inside = { id: 'inside' };
    const focusEvent = (relatedTarget: unknown) => ({
      currentTarget: { contains: (node: unknown) => node === inside },
      relatedTarget,
    });
    return { element, button, onDismiss, onHoldChange, inside, focusEvent };
  }

  const place = () => ({ isConnected: true, focus: vi.fn() });

  it('holds while focused and returns focus to where the user was', () => {
    const { element, button, onDismiss, onHoldChange, inside, focusEvent } = card();
    const origin = place();
    element.props.onFocus(focusEvent(origin));
    expect(onHoldChange).toHaveBeenLastCalledWith(true);
    // Moving within the toast neither holds nor releases it again.
    element.props.onFocus(focusEvent(inside));
    element.props.onBlur(focusEvent(inside));
    expect(onHoldChange).toHaveBeenCalledTimes(1);

    button.props.onClick?.();
    expect(origin.focus).toHaveBeenCalledOnce();
    expect(onDismiss).toHaveBeenCalledOnce();
    expect(origin.focus.mock.invocationCallOrder[0]).toBeLessThan(
      onDismiss.mock.invocationCallOrder[0]!,
    );
  });

  it('lets the toast go once focus leaves it', () => {
    const { element, onHoldChange, focusEvent } = card();
    element.props.onFocus(focusEvent(place()));
    element.props.onBlur(focusEvent(null));
    expect(onHoldChange.mock.calls).toEqual([[true], [false]]);
  });

  it('keeps the origin when focus comes back from outside the window', () => {
    const { element, button, focusEvent } = card();
    const origin = place();
    element.props.onFocus(focusEvent(origin));
    element.props.onBlur(focusEvent(null));
    element.props.onFocus(focusEvent(null));
    button.props.onClick?.();
    expect(origin.focus).toHaveBeenCalledOnce();
  });

  it('leaves focus alone when its origin has left the page', () => {
    const { element, button, onDismiss, focusEvent } = card();
    const gone = { ...place(), isConnected: false };
    element.props.onFocus(focusEvent(gone));
    button.props.onClick?.();
    expect(gone.focus).not.toHaveBeenCalled();
    expect(onDismiss).toHaveBeenCalledOnce();
  });
});
