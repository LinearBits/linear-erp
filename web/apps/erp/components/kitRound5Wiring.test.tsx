/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { createRef } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpShortcutsSheet } from '../shell/ErpShortcutsSheet';
import { ErpMenu } from './ErpMenu';
import { KpiRow, LoadFailed } from './HubParts';
import { usePageKeys } from './pageKeys';

beforeEach(() => {
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
});

afterEach(() => {
  cleanup();
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
});

const press = (key: string) =>
  act(() => {
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }));
  });

function EditKey({ run }: { readonly run: () => void }) {
  usePageKeys({ e: { run, label: 'Edit details' }, ',': { run, label: 'Previous week' } });
  return null;
}

describe('ErpMenu and page keys', () => {
  it('keeps page keys still while the menu is open', () => {
    const run = vi.fn();
    render(
      <>
        <EditKey run={run} />
        <ErpMenu label="Download" icon={null}>
          {() => (
            <button tabIndex={0} type="button">
              PDF
            </button>
          )}
        </ErpMenu>
      </>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Download' }));
    expect(screen.getByRole('group', { name: 'Download' }).hasAttribute('data-erp-popup')).toBe(
      true,
    );
    press('e');
    expect(run).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Download' }));
    press('e');
    expect(run).toHaveBeenCalledTimes(1);
  });

  it('closes once keyboard focus leaves it, so page keys work again', () => {
    const run = vi.fn();
    render(
      <>
        <EditKey run={run} />
        <ErpMenu label="Download" icon={null}>
          {() => (
            <button tabIndex={0} type="button">
              PDF
            </button>
          )}
        </ErpMenu>
        <button tabIndex={0} type="button">
          Next on the page
        </button>
      </>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Download' }));
    const pdf = screen.getByRole('button', { name: 'PDF' });
    const next = screen.getByRole('button', { name: 'Next on the page' });
    act(() => pdf.focus());
    fireEvent.focusOut(pdf, { relatedTarget: next });
    act(() => next.focus());
    expect(screen.queryByRole('group', { name: 'Download' })).toBeNull();
    press('e');
    expect(run).toHaveBeenCalledTimes(1);
  });

  it('closes on Escape from elsewhere without pulling focus back or swallowing the key', () => {
    const outer = vi.fn();
    render(
      <>
        <ErpMenu label="Download" icon={null}>
          {() => (
            <button tabIndex={0} type="button">
              PDF
            </button>
          )}
        </ErpMenu>
        <input aria-label="Note" onKeyDown={(event) => outer(event.key)} />
      </>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Download' }));
    const note = screen.getByRole('textbox', { name: 'Note' });
    act(() => note.focus());
    fireEvent.keyDown(note, { key: 'Escape' });
    expect(screen.queryByRole('group', { name: 'Download' })).toBeNull();
    expect(document.activeElement).toBe(note);
    expect(outer).toHaveBeenCalledWith('Escape');
  });
});

describe('ErpShortcutsSheet', () => {
  it('lists the labelled keys of the page on screen first, and drops them when it leaves', () => {
    const page = render(<EditKey run={vi.fn()} />);
    render(<ErpShortcutsSheet open onClose={vi.fn()} />);
    const heading = screen.getByRole('heading', { name: 'On this page' });
    const group = heading.closest('section');
    expect(group).not.toBeNull();
    const rows = within(group as HTMLElement).getAllByRole('definition');
    expect(rows.map((row) => row.textContent)).toEqual(['Edit details', 'Previous week']);
    expect(screen.getAllByRole('heading', { level: 3 })[0]).toBe(heading);
    page.unmount();
    expect(screen.queryByRole('heading', { name: 'On this page' })).toBeNull();
    expect(screen.getByRole('heading', { name: 'Anywhere in the ERP' })).toBeTruthy();
  });
});

describe('KpiRow id and ref', () => {
  it('puts the id and the ref on the focusable row', () => {
    const ref = createRef<HTMLDListElement>();
    render(
      <KpiRow label="Owed" id="owed-tiles" ref={ref}>
        <div>Tiles</div>
      </KpiRow>,
    );
    const row = screen.getByLabelText('Owed');
    expect(row.id).toBe('owed-tiles');
    expect(ref.current).toBe(row);
    act(() => ref.current?.focus());
    expect(document.activeElement).toBe(row);
  });

  it('still focuses the row when the viewer brings hidden tiles back', () => {
    act(() => updateErpPrefs((p) => ({ ...p, showKpis: false })));
    const ref = createRef<HTMLDListElement>();
    render(
      <KpiRow label="Owed" ref={ref}>
        <div>Tiles</div>
      </KpiRow>,
    );
    expect(ref.current).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show owed' }));
    expect(ref.current).not.toBeNull();
    expect(document.activeElement).toBe(ref.current);
  });
});

describe('HubParts LoadFailed without its own retry', () => {
  it('leaves the retry out when another card already offers it', () => {
    render(<LoadFailed quiet title="Could not load deliveries." error="Timed out" />);
    const card = screen.getByRole('status');
    expect(card.textContent).toContain('Could not load deliveries.');
    expect(within(card).queryByRole('button')).toBeNull();
  });

  it('keeps the retry by default', () => {
    const retry = vi.fn();
    render(<LoadFailed title="Could not load orders." onRetry={retry} />);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(retry).toHaveBeenCalledTimes(1);
  });
});
