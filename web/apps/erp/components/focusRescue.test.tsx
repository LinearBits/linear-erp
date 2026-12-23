/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { useRef, useState } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { ConfirmDialog } from '@linearbits/sdk/ui';
import {
  focusLanding,
  focusLost,
  rescueFocus,
  useFocusRescue,
  type FocusTarget,
} from './focusRescue';

afterEach(cleanup);

const focus = (element: HTMLElement) => act(() => element.focus());
const active = () => document.activeElement;

function List({
  rows,
  onRemove,
  fallback,
}: {
  readonly rows: readonly string[];
  readonly onRemove?: (row: string) => void;
  readonly fallback?: FocusTarget;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useFocusRescue(ref, fallback === undefined ? {} : { fallback });
  return (
    <div ref={ref}>
      <ul aria-label="Invoices">
        {rows.map((row) => (
          <li key={row} data-row-key={row}>
            <span>{row}</span>
            <button
              tabIndex={0}
              type="button"
              onClick={() => onRemove?.(row)}
            >{`Delete ${row}`}</button>
          </li>
        ))}
      </ul>
      {rows.length === 0 && (
        <button tabIndex={0} type="button" className="empty-action">
          New invoice
        </button>
      )}
    </div>
  );
}

describe('useFocusRescue', () => {
  it('moves focus to the row now in the removed row’s place', () => {
    const view = render(<List rows={['a', 'b', 'c']} />);
    focus(screen.getByRole('button', { name: 'Delete b' }));
    view.rerender(<List rows={['a', 'c']} />);
    expect(active()).toBe(screen.getByRole('button', { name: 'Delete c' }));
  });

  it('falls back to the last row, then to the empty state’s action', () => {
    const view = render(<List rows={['a', 'b']} />);
    focus(screen.getByRole('button', { name: 'Delete b' }));
    view.rerender(<List rows={['a']} />);
    expect(active()).toBe(screen.getByRole('button', { name: 'Delete a' }));
    view.rerender(<List rows={[]} />);
    expect(active()).toBe(screen.getByRole('button', { name: 'New invoice' }));
  });

  it('uses the fallback when no row is left', () => {
    function Page({ rows }: { readonly rows: readonly string[] }) {
      const heading = useRef<HTMLHeadingElement>(null);
      return (
        <>
          <h2 ref={heading} tabIndex={-1}>
            Invoices
          </h2>
          <List rows={rows} fallback={heading} />
        </>
      );
    }
    const view = render(<Page rows={['a']} />);
    focus(screen.getByRole('button', { name: 'Delete a' }));
    view.rerender(<Page rows={[]} />);
    expect(active()).toBe(screen.getByRole('heading', { name: 'Invoices' }));
  });

  it('keeps focus in a row whose own button left (a lifecycle step)', () => {
    function Steps({ approved }: { readonly approved: boolean }) {
      const ref = useRef<HTMLUListElement>(null);
      useFocusRescue(ref);
      return (
        <ul ref={ref}>
          <li data-row-key="x">
            <a href="/x">Open x</a>
            {!approved && (
              <button tabIndex={0} type="button">
                Approve x
              </button>
            )}
          </li>
        </ul>
      );
    }
    const view = render(<Steps approved={false} />);
    focus(screen.getByRole('button', { name: 'Approve x' }));
    view.rerender(<Steps approved />);
    expect(active()).toBe(screen.getByRole('link', { name: 'Open x' }));
  });

  it('never takes focus the viewer moved elsewhere', () => {
    function Page({ rows }: { readonly rows: readonly string[] }) {
      return (
        <>
          <input aria-label="Search" />
          <List rows={rows} />
        </>
      );
    }
    const view = render(<Page rows={['a', 'b']} />);
    focus(screen.getByRole('button', { name: 'Delete a' }));
    focus(screen.getByLabelText('Search'));
    view.rerender(<Page rows={['b']} />);
    expect(active()).toBe(screen.getByLabelText('Search'));
  });

  it('forgets the row after a click on a blank part of the page', () => {
    const view = render(<List rows={['a', 'b']} />);
    focus(screen.getByRole('button', { name: 'Delete a' }));
    fireEvent.pointerDown(screen.getByText('b'));
    act(() => (active() as HTMLElement).blur());
    view.rerender(<List rows={['b']} />);
    expect(focusLost()).toBe(true);
  });

  it('forgets the row after a click on a control outside the list that took no focus (Safari)', () => {
    function Page({ rows }: { readonly rows: readonly string[] }) {
      return (
        <>
          <button tabIndex={0} type="button">
            Closed
          </button>
          <List rows={rows} />
        </>
      );
    }
    const view = render(<Page rows={['a', 'b', 'c']} />);
    focus(screen.getByRole('button', { name: 'Delete a' }));
    fireEvent.pointerDown(screen.getByRole('button', { name: 'Closed' }));
    act(() => (active() as HTMLElement).blur());
    view.rerender(<Page rows={['c']} />);
    expect(active()).toBe(document.body);
  });

  it('keeps focus in a list that sits inside a sheet', () => {
    function Lines() {
      const [rows, setRows] = useState(['a', 'b', 'c']);
      const ref = useRef<HTMLUListElement>(null);
      useFocusRescue(ref);
      return (
        <div role="dialog" aria-modal="true" aria-label="Order">
          <ul ref={ref}>
            {rows.map((row) => (
              <li key={row} data-row-key={row}>
                <button
                  tabIndex={0}
                  type="button"
                  onClick={() => setRows((all) => all.filter((r) => r !== row))}
                >{`Remove ${row}`}</button>
              </li>
            ))}
          </ul>
        </div>
      );
    }
    render(<Lines />);
    const remove = screen.getByRole('button', { name: 'Remove a' });
    focus(remove);
    fireEvent.click(remove);
    expect(active()).toBe(screen.getByRole('button', { name: 'Remove b' }));
  });

  it('waits out a confirm dialog and rescues focus once it closes', () => {
    function Page() {
      const [rows, setRows] = useState(['a', 'b']);
      const [asking, setAsking] = useState<string | null>(null);
      const ref = useRef<HTMLUListElement>(null);
      useFocusRescue(ref);
      return (
        <>
          <ul ref={ref}>
            {rows.map((row) => (
              <li key={row} data-row-key={row}>
                <button
                  tabIndex={0}
                  type="button"
                  onClick={() => setAsking(row)}
                >{`Delete ${row}`}</button>
              </li>
            ))}
          </ul>
          <ConfirmDialog
            open={asking !== null}
            title="Delete it?"
            body="This cannot be undone."
            confirmLabel="Remove"
            onConfirm={() => setRows((list) => list.filter((row) => row !== asking))}
            onClose={() => setAsking(null)}
          />
        </>
      );
    }
    render(<Page />);
    const remove = screen.getByRole('button', { name: 'Delete a' });
    focus(remove);
    fireEvent.click(remove);
    const confirm = screen.getByRole('button', { name: 'Remove' });
    focus(confirm);
    fireEvent.click(confirm);
    expect(remove.isConnected).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(active()).toBe(screen.getByRole('button', { name: 'Delete b' }));
  });

  it('catches a removal made below the calling component', async () => {
    function Row({ id }: { readonly id: string }) {
      const [gone, setGone] = useState(false);
      if (gone) return null;
      return (
        <li data-row-key={id}>
          <button tabIndex={0} type="button" onClick={() => setGone(true)}>{`Hide ${id}`}</button>
        </li>
      );
    }
    function Rows() {
      const ref = useRef<HTMLUListElement>(null);
      useFocusRescue(ref);
      return (
        <ul ref={ref}>
          <Row id="a" />
          <Row id="b" />
        </ul>
      );
    }
    render(<Rows />);
    const hide = screen.getByRole('button', { name: 'Hide a' });
    focus(hide);
    fireEvent.click(hide);
    await waitFor(() => expect(active()).toBe(screen.getByRole('button', { name: 'Hide b' })));
  });

  describe('arm', () => {
    function Remit({
      owed,
      disable = false,
    }: {
      readonly owed: boolean;
      readonly disable?: boolean;
    }) {
      const section = useRef<HTMLElement>(null);
      const heading = useRef<HTMLHeadingElement>(null);
      const arm = useFocusRescue(section);
      return (
        <>
          <section ref={section}>
            <h2 ref={heading} tabIndex={-1}>
              Owed
            </h2>
          </section>
          {(owed || disable) && (
            <button
              tabIndex={!owed ? -1 : 0}
              type="button"
              disabled={!owed}
              onClick={() => arm(heading)}
            >
              Remit
            </button>
          )}
        </>
      );
    }

    it('lands on its target once the action’s own control has gone', () => {
      const view = render(<Remit owed />);
      const remit = screen.getByRole('button', { name: 'Remit' });
      focus(remit);
      fireEvent.click(remit);
      view.rerender(<Remit owed={false} />);
      expect(active()).toBe(screen.getByRole('heading', { name: 'Owed' }));
    });

    it('lands on its target when the control stays but turns disabled', () => {
      const view = render(<Remit owed disable />);
      const remit = screen.getByRole('button', { name: 'Remit' });
      focus(remit);
      fireEvent.click(remit);
      act(() => remit.blur());
      view.rerender(<Remit owed={false} disable />);
      expect(active()).toBe(screen.getByRole('heading', { name: 'Owed' }));
    });

    it('leaves focus alone while the control is still there and focused', () => {
      const view = render(<Remit owed />);
      const remit = screen.getByRole('button', { name: 'Remit' });
      focus(remit);
      fireEvent.click(remit);
      view.rerender(<Remit owed />);
      expect(active()).toBe(remit);
    });
  });
});

describe('rescueFocus', () => {
  it('moves focus only when it was lost', () => {
    render(
      <>
        <input aria-label="Name" />
        <button tabIndex={0} type="button">
          Save
        </button>
      </>,
    );
    const save = screen.getByRole('button', { name: 'Save' });
    focus(screen.getByLabelText('Name'));
    expect(rescueFocus(save)).toBe(false);
    expect(active()).toBe(screen.getByLabelText('Name'));
    act(() => (active() as HTMLElement).blur());
    expect(rescueFocus(() => save)).toBe(true);
    expect(active()).toBe(save);
  });
});

describe('focusLanding', () => {
  it('keeps the landing ring through a blur that leaves it focused, and drops it when focus moves on', async () => {
    const landing = document.createElement('p');
    landing.tabIndex = -1;
    const next = document.createElement('button');
    document.body.append(landing, next);
    focusLanding(landing);
    expect(landing.hasAttribute('data-erp-landing')).toBe(true);

    landing.dispatchEvent(new FocusEvent('blur'));
    await Promise.resolve();
    expect(document.activeElement).toBe(landing);
    expect(landing.hasAttribute('data-erp-landing')).toBe(true);

    next.focus();
    await Promise.resolve();
    expect(landing.hasAttribute('data-erp-landing')).toBe(false);
    landing.remove();
    next.remove();
  });
});
