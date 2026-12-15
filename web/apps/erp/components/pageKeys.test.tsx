/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpShortcutsSheet } from '@erp/shell/ErpShortcutsSheet';
import { isBehindModal, useListCursor, usePageKeys, usePageShortcuts } from './pageKeys';

afterEach(() => {
  cleanup();
  document.body.innerHTML = '';
});

const press = (key: string) => fireEvent.keyDown(document.body, { key });

it('searches contextual and global shortcuts by their key labels and actions', () => {
  function Page() {
    usePageKeys({ e: { run: () => {}, label: 'Edit customer details' } });
    return <ErpShortcutsSheet open onClose={() => {}} />;
  }
  render(<Page />);
  const search = screen.getByRole('searchbox', { name: 'Find a keyboard shortcut' });
  fireEvent.change(search, { target: { value: 'edit customer' } });
  expect(screen.getByText('Edit customer details')).toBeTruthy();
  expect(screen.queryByText('Search the list')).toBeNull();
  fireEvent.change(search, { target: { value: 'focus mode' } });
  expect(screen.getByText(/Focus mode: hide the sidebar/)).toBeTruthy();
  fireEvent.change(search, { target: { value: 'xyz' } });
  expect(screen.getByRole('status').textContent).toContain('No shortcuts match');
});

describe('isBehindModal', () => {
  const shownModal = new WeakSet<Element>();
  const realMatches = Element.prototype.matches;
  const realShowModal = HTMLDialogElement.prototype.showModal;
  const realClose = HTMLDialogElement.prototype.close;
  beforeEach(() => {
    // happy-dom parses `:modal` but never matches it; a browser matches a showModal() dialog.
    vi.spyOn(Element.prototype, 'matches').mockImplementation(function (
      this: Element,
      selector: string,
    ) {
      return selector === ':modal' ? shownModal.has(this) : realMatches.call(this, selector);
    });
    vi.spyOn(HTMLDialogElement.prototype, 'showModal').mockImplementation(function (
      this: HTMLDialogElement,
    ) {
      realShowModal.call(this);
      shownModal.add(this);
    });
    vi.spyOn(HTMLDialogElement.prototype, 'close').mockImplementation(function (
      this: HTMLDialogElement,
    ) {
      realClose.call(this);
      shownModal.delete(this);
    });
  });
  afterEach(() => vi.restoreAllMocks());

  it('counts a native dialog opened with showModal, not one opened with show', () => {
    const dialog = document.createElement('dialog');
    document.body.append(dialog);
    expect(isBehindModal()).toBe(false);
    dialog.showModal();
    expect(isBehindModal()).toBe(true);
    dialog.close();
    expect(isBehindModal()).toBe(false);
    dialog.show();
    expect(isBehindModal()).toBe(false);
  });

  it('treats an open dialog as modal where the browser cannot tell', () => {
    vi.spyOn(Element.prototype, 'matches').mockImplementation(() => {
      throw new SyntaxError(':modal');
    });
    const dialog = document.createElement('dialog');
    document.body.append(dialog);
    dialog.setAttribute('open', '');
    expect(isBehindModal()).toBe(true);
  });

  it('keeps page keys off behind a modal dialog', () => {
    const run = vi.fn();
    function Page() {
      usePageKeys({ g: run });
      return <dialog data-testid="lightbox" />;
    }
    render(<Page />);
    act(() => (screen.getByTestId('lightbox') as HTMLDialogElement).showModal());
    press('g');
    expect(run).not.toHaveBeenCalled();
  });
});

describe('usePageKeys', () => {
  it('stays quiet while a toolbar menu is open', () => {
    const run = vi.fn();
    function Page({ open }: { readonly open: boolean }) {
      usePageKeys({ e: run });
      return open ? <div role="group" aria-label="Display" data-erp-popup="" /> : null;
    }
    const { rerender } = render(<Page open />);
    press('e');
    expect(run).not.toHaveBeenCalled();
    rerender(<Page open={false} />);
    press('e');
    expect(run).toHaveBeenCalledTimes(1);
  });

  it('runs a labelled key and lists it for the shortcuts sheet while enabled', () => {
    const edit = vi.fn();
    let listed: ReturnType<typeof usePageShortcuts> = [];
    function Sheet() {
      listed = usePageShortcuts();
      return null;
    }
    function Page({ on }: { readonly on: boolean }) {
      usePageKeys({ e: { run: edit, label: 'Edit details' }, g: () => undefined }, on);
      return null;
    }
    const { rerender } = render(
      <>
        <Sheet />
        <Page on />
      </>,
    );
    expect(listed).toEqual([{ key: 'e', label: 'Edit details' }]);
    const event = new KeyboardEvent('keydown', { key: 'e', bubbles: true, cancelable: true });
    act(() => {
      document.body.dispatchEvent(event);
    });
    expect(edit).toHaveBeenCalledTimes(1);
    expect(event.defaultPrevented).toBe(true);
    rerender(
      <>
        <Sheet />
        <Page on={false} />
      </>,
    );
    expect(listed).toEqual([]);
  });

  it('drops a page’s keys from the list when it unmounts and lists one key once', () => {
    let listed: ReturnType<typeof usePageShortcuts> = [];
    function Sheet() {
      listed = usePageShortcuts();
      return null;
    }
    function Page() {
      usePageKeys({ t: { run: () => undefined, label: 'Today' } });
      return null;
    }
    const { rerender } = render(
      <>
        <Sheet />
        <Page />
        <Page />
      </>,
    );
    expect(listed).toEqual([{ key: 't', label: 'Today' }]);
    rerender(<Sheet />);
    expect(listed).toEqual([]);
  });
});

describe('useListCursor', () => {
  it('passes the index to keyOf and scrolls a custom active row into view', () => {
    const scrolled: string[] = [];
    const spy = vi.spyOn(HTMLElement.prototype, 'scrollIntoView').mockImplementation(function (
      this: HTMLElement,
    ) {
      scrolled.push(this.textContent ?? '');
    });
    const rows = [{ name: 'Ana' }, { name: 'Bo' }];
    function List() {
      const cursor = useListCursor(rows, (_row, index) => `row-${index}`);
      return (
        <ul>
          {rows.map((row, index) => (
            <li key={row.name} {...cursor.rowProps(`row-${index}`)}>
              {row.name}
            </li>
          ))}
        </ul>
      );
    }
    render(<List />);
    press('j');
    expect(screen.getByText('Ana').getAttribute('data-active')).toBe('true');
    press('j');
    expect(screen.getByText('Ana').hasAttribute('data-active')).toBe(false);
    expect(screen.getByText('Bo').getAttribute('data-active')).toBe('true');
    expect(scrolled).toEqual(['Ana', 'Bo']);
    spy.mockRestore();
  });
});
