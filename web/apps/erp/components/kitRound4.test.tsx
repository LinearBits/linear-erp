/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { useState } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FileTextIcon } from 'lucide-react';
import {
  Btn,
  ConfirmDialog,
  DataTable,
  Field,
  ModuleScreenScope,
  Sheet,
  TextInput,
} from '@linearbits/sdk/ui';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { LoadFailed as CommerceLoadFailed } from './CommerceBlocks';
import { EntityForm } from './EntityForm';
import { ErpPage } from './ErpPage';
import { focusFirstInvalid } from './ErpFormError';
import { NoMatches, noMatchesEmpty } from './HubParts';
import { NewButton } from './NewButton';
import { ErpSection, SplitView } from './PageKit';
import { useListCursor, usePageKeys } from './pageKeys';
import { useUnsavedChanges } from './UnsavedChanges';

vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: vi.fn() }));

beforeEach(() => {
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
});

const press = (key: string, target: EventTarget = document.body) =>
  act(() => {
    target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
  });

function Boom(): never {
  throw new Error('chart failed');
}

function Record({ id }: { readonly id: string }) {
  if (id === 'bad') throw new Error('record failed');
  return <p>{`Record ${id}`}</p>;
}

const blurToBody = () => act(() => (document.activeElement as HTMLElement | null)?.blur());

describe('section isolation', () => {
  it('keeps a crashing section body inside its section', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    render(
      <>
        <ErpSection title="Revenue">
          <Boom />
        </ErpSection>
        <ErpSection title="Open invoices">
          <p>Invoice rows</p>
        </ErpSection>
      </>,
    );
    const failure = screen.getByRole('alert');
    expect(failure.textContent).toContain('Could not show Revenue.');
    expect(failure.closest('section')?.textContent).toContain('Revenue');
    expect(screen.getByText('Invoice rows')).toBeTruthy();
  });

  it('retries a failed section body or inspector when its reset keys change', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const page = (id: string) => (
      <SplitView inspector={<Record id={id} />} inspectorTitle="Details" inspectorResetKeys={[id]}>
        <ErpSection title="Lines" resetKeys={[id]}>
          <Record id={id} />
        </ErpSection>
      </SplitView>
    );
    const view = render(page('bad'));
    expect(screen.getAllByRole('alert').map((alert) => alert.textContent)).toEqual([
      expect.stringContaining('Could not show Lines.'),
      expect.stringContaining('Details could not be shown.'),
    ]);
    view.rerender(page('2'));
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getAllByText('Record 2')).toHaveLength(2);
  });

  it('lets an error through when isolation is off', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    expect(() =>
      render(
        <ErpSection title="Revenue" isolate={false}>
          <Boom />
        </ErpSection>,
      ),
    ).toThrow('chart failed');
  });
});

describe('SplitView escape', () => {
  it('hides the open inspector on Escape, except while typing', () => {
    render(
      <SplitView inspector={<input aria-label="Note" />} inspectorTitle="Details">
        <p>Main</p>
      </SplitView>,
    );
    const hide = screen.getByRole('button', { name: 'Hide Details' });
    expect(hide.getAttribute('aria-keyshortcuts')).toBe('Escape');
    press('Escape', screen.getByLabelText('Note'));
    expect(screen.getByRole('complementary', { name: 'Details' })).toBeTruthy();
    press('Escape');
    expect(screen.queryByRole('complementary')).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Show Details' }));
  });

  it('leaves Escape from the main area alone, and hides from inside the inspector', () => {
    render(
      <SplitView
        inspector={
          <button tabIndex={0} type="button">
            Edit
          </button>
        }
        inspectorTitle="Details"
      >
        <button tabIndex={0} type="button">
          Row
        </button>
      </SplitView>,
    );
    const row = screen.getByRole('button', { name: 'Row' });
    row.focus();
    const escape = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true });
    act(() => {
      row.dispatchEvent(escape);
    });
    expect(escape.defaultPrevented).toBe(false);
    expect(screen.getByRole('complementary', { name: 'Details' })).toBeTruthy();
    expect(document.activeElement).toBe(row);

    const edit = screen.getByRole('button', { name: 'Edit' });
    edit.focus();
    press('Escape', edit);
    expect(screen.queryByRole('complementary')).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Show Details' }));
  });

  it('leaves Escape to an open sheet when focus fell to the page body', () => {
    function Page() {
      const [sheet, setSheet] = useState(false);
      return (
        <SplitView inspector={<p>Panel</p>} inspectorTitle="Details">
          <button tabIndex={0} type="button" onClick={() => setSheet(true)}>
            Fund
          </button>
          <Sheet open={sheet} onClose={() => setSheet(false)} title="Fund card">
            <p>Amount</p>
          </Sheet>
        </SplitView>
      );
    }
    render(<Page />);
    fireEvent.click(screen.getByRole('button', { name: 'Fund' }));
    expect(screen.getByRole('dialog', { name: 'Fund card' })).toBeTruthy();
    blurToBody();
    expect(document.activeElement).toBe(document.body);
    press('Escape');
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getByRole('complementary', { name: 'Details' })).toBeTruthy();
  });

  it('stays open on Escape when asked', () => {
    render(
      <SplitView inspector={<p>Panel</p>} inspectorTitle="Details" closeOnEscape={false}>
        <p>Main</p>
      </SplitView>,
    );
    press('Escape');
    expect(screen.getByRole('complementary', { name: 'Details' })).toBeTruthy();
    expect(
      screen.getByRole('button', { name: 'Hide Details' }).hasAttribute('aria-keyshortcuts'),
    ).toBe(false);
  });
});

describe('page keys', () => {
  it('can be switched off, and leaves Enter on a focused button to the button', () => {
    const run = vi.fn();
    function Keys({ on }: { readonly on: boolean }) {
      usePageKeys({ g: run, Enter: run }, on);
      return (
        <button tabIndex={0} type="button">
          Save
        </button>
      );
    }
    const view = render(<Keys on={false} />);
    press('g');
    expect(run).not.toHaveBeenCalled();
    view.rerender(<Keys on />);
    press('g');
    expect(run).toHaveBeenCalledTimes(1);
    press('Enter', screen.getByRole('button', { name: 'Save' }));
    expect(run).toHaveBeenCalledTimes(1);
    press('Enter');
    expect(run).toHaveBeenCalledTimes(2);
  });

  it('moves a list cursor with j and k, opens with Enter, and drops a row that left', () => {
    const open = vi.fn();
    function List({ ids }: { readonly ids: readonly string[] }) {
      const cursor = useListCursor(ids, (id) => id, { onOpen: open });
      return <p data-testid="active">{cursor.activeKey ?? 'none'}</p>;
    }
    const view = render(<List ids={['a', 'b', 'c']} />);
    const active = () => screen.getByTestId('active').textContent;
    press('k');
    expect(active()).toBe('a');
    press('j');
    press('j');
    press('j');
    expect(active()).toBe('c');
    press('Enter');
    expect(open).toHaveBeenCalledWith('c');
    view.rerender(<List ids={['a', 'b']} />);
    expect(active()).toBe('none');
  });

  it('feeds DataTable its active row', () => {
    function Table() {
      const rows = [{ id: 'r1' }, { id: 'r2' }];
      const { activeKey } = useListCursor(rows, (row) => row.id);
      return (
        <DataTable
          label="Rows"
          columns={[{ key: 'id', header: 'Id', render: (row: { id: string }) => row.id }]}
          rows={rows}
          rowKey={(row) => row.id}
          activeKey={activeKey}
          empty={{ title: 'None' }}
        />
      );
    }
    render(<Table />);
    press('j');
    press('j');
    expect(document.querySelector('tr[data-active="true"]')?.textContent).toBe('r2');
  });
});

describe('NewButton', () => {
  it('runs on click and on n, announces the shortcut, and stays quiet while disabled', () => {
    const create = vi.fn();
    const view = render(<NewButton noun="invoice" onClick={create} />, { wrapper: MemoryRouter });
    const button = screen.getByRole('button', { name: 'New invoice' });
    expect(button.getAttribute('aria-keyshortcuts')).toBe('n');
    fireEvent.click(button);
    press('n');
    expect(create).toHaveBeenCalledTimes(2);
    view.rerender(<NewButton noun="invoice" onClick={create} shortcut={false} />);
    press('n');
    expect(create).toHaveBeenCalledTimes(2);
    view.rerender(<NewButton noun="invoice" onClick={create} disabled />);
    expect(screen.getByRole('button', { name: 'New invoice' })).toHaveProperty('disabled', true);
  });

  it('ignores n while a confirm dialog is open, even with focus on the page body', () => {
    const create = vi.fn();
    function Page() {
      const [confirm, setConfirm] = useState(false);
      return (
        <>
          <NewButton noun="invoice" onClick={create} />
          <button tabIndex={0} type="button" onClick={() => setConfirm(true)}>
            Remove
          </button>
          <ConfirmDialog
            open={confirm}
            title="Remove invoice?"
            body="It cannot be undone."
            confirmLabel="Remove it"
            onConfirm={() => setConfirm(false)}
            onClose={() => setConfirm(false)}
          />
        </>
      );
    }
    render(<Page />, { wrapper: MemoryRouter });
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    blurToBody();
    press('n');
    expect(create).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Remove it' }));
    press('n');
    expect(create).toHaveBeenCalledTimes(1);
  });

  it('goes to a create page as a link and on n', () => {
    render(
      <MemoryRouter initialEntries={['/erp/sales']}>
        <Routes>
          <Route path="/erp/sales" element={<NewButton noun="order" to="/erp/sales/new" />} />
          <Route path="/erp/sales/new" element={<p>Composer</p>} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: 'New order' }).getAttribute('href')).toBe(
      '/erp/sales/new',
    );
    press('n');
    expect(screen.getByText('Composer')).toBeTruthy();
  });
});

describe('NoMatches', () => {
  it('announces the query through the shared announcer and offers a way to clear', async () => {
    const clear = vi.fn();
    render(<NoMatches query=" acme " onClear={clear} />);
    expect(screen.queryByRole('status')).toBeNull();
    expect(screen.getByText('No matches for “acme”')).toBeTruthy();
    expect(screen.getByText('Try fewer filters or a different search.')).toBeTruthy();
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toBe(
        'No matches for “acme”',
      ),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(clear).toHaveBeenCalledTimes(1);
  });

  it('fills a DataTable empty state', () => {
    const clear = vi.fn();
    render(
      <DataTable
        label="Customers"
        columns={[{ key: 'id', header: 'Id', render: (row: { id: string }) => row.id }]}
        rows={[]}
        rowKey={(row) => row.id}
        empty={noMatchesEmpty({ onClear: clear, clearLabel: 'Clear search' })}
      />,
    );
    expect(screen.getByText('No matches')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(clear).toHaveBeenCalledTimes(1);
  });
});

describe('useUnsavedChanges', () => {
  function Editor({ onLeave }: { readonly onLeave: () => void }) {
    const [dirty, setDirty] = useState(false);
    const { guard, prompt } = useUnsavedChanges(dirty);
    return (
      <>
        <button tabIndex={0} type="button" onClick={() => setDirty(true)}>
          Edit
        </button>
        <button tabIndex={0} type="button" onClick={() => guard(onLeave)}>
          Close
        </button>
        {prompt}
      </>
    );
  }

  it('leaves at once when clean and asks first when dirty', () => {
    const leave = vi.fn();
    render(<Editor onLeave={leave} />);
    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    expect(leave).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    const unload = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(unload);
    expect(unload.defaultPrevented).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    expect(dialog.textContent).toContain('Your edits have not been saved.');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(leave).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(leave).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });
});

describe('form ergonomics', () => {
  it('marks a required field and ties its hint and error to the control', () => {
    const view = render(
      <Field label="Email" hint="Where receipts go." required>
        <TextInput aria-describedby="own" />
      </Field>,
    );
    const input = screen.getByRole('textbox', { name: 'Email' });
    const hint = screen.getByText('Where receipts go.');
    expect(input.closest('label')?.contains(hint)).toBe(false);
    expect(input.getAttribute('aria-describedby')).toBe(`own ${hint.id}`);
    expect(input.getAttribute('aria-required')).toBe('true');
    expect(input.hasAttribute('aria-invalid')).toBe(false);
    expect(screen.getByText('*').getAttribute('aria-hidden')).toBe('true');
    view.rerender(
      <Field label="Email" error="Enter an email address.">
        <TextInput />
      </Field>,
    );
    expect(input.getAttribute('aria-invalid')).toBe('true');
    const error = screen.getByRole('alert');
    expect(input.getAttribute('aria-describedby')).toBe(error.id);
    expect(input.closest('label')?.contains(error)).toBe(false);
    expect(screen.getByRole('textbox', { name: 'Email' })).toBe(input);
  });

  it('shows a spinner instead of the icon and blocks a second submit while loading', () => {
    const submit = vi.fn();
    render(
      <Btn loading icon={<span data-testid="icon" />} onClick={submit}>
        Save
      </Btn>,
    );
    const button = screen.getByRole('button', { name: 'Save' });
    expect(button.getAttribute('aria-disabled')).toBe('true');
    expect(button.getAttribute('aria-busy')).toBe('true');
    fireEvent.click(button);
    expect(submit).not.toHaveBeenCalled();
    expect(screen.queryByTestId('icon')).toBeNull();
  });

  it('focuses the first invalid control', () => {
    render(
      <form data-testid="form">
        <input aria-label="Name" />
        <input aria-label="Code" aria-invalid="true" />
      </form>,
    );
    expect(focusFirstInvalid(screen.getByTestId('form'))).toBe(true);
    expect(document.activeElement).toBe(screen.getByLabelText('Code'));
    expect(focusFirstInvalid(null)).toBe(false);
  });

  it('puts a value error on its field in the entity form and focuses it', () => {
    const surface = {
      id: 'items',
      entity: 'Item',
      title: 'Items',
      noun: 'Item',
      resource: 'items',
      fields: [
        { key: 'name', label: 'Name', type: 'text', required: true },
        { key: 'meta', label: 'Meta', type: 'json' },
      ],
    } as unknown as ErpEntitySurface;
    const submit = vi.fn();
    render(<EntityForm surface={surface} record={null} formId="item-form" onSubmit={submit} />);
    expect(screen.getByLabelText(/^Name/).getAttribute('aria-required')).toBe('true');
    fireEvent.change(screen.getByLabelText(/^Meta/), { target: { value: '{oops' } });
    fireEvent.submit(document.getElementById('item-form')!);
    expect(submit).not.toHaveBeenCalled();
    const meta = screen.getByLabelText(/^Meta/);
    expect(meta.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(meta);
    expect(screen.getByRole('alert').textContent).toBe('Meta is not valid JSON.');
    fireEvent.change(meta, { target: { value: '{}' } });
    expect(screen.queryByRole('alert')).toBeNull();
  });
});

describe('CommerceBlocks LoadFailed', () => {
  it('stays a compact one-line alert that takes focus, with a small retry', () => {
    const retry = vi.fn();
    render(<CommerceLoadFailed what="deliveries" error="Timed out" onRetry={retry} />);
    const alert = screen.getByRole('alert');
    expect(alert.tagName).toBe('P');
    expect(document.activeElement).toBe(alert);
    expect(alert.textContent).toContain('Could not load deliveries. Timed out');
    const button = within(alert).getByRole('button', { name: 'Try again' });
    expect(button.className).toContain('shared-btn--xs');
    expect(button.className).toContain('shared-btn--ghost');
    expect(alert.querySelector('.shared-btn--primary')).toBeNull();
    fireEvent.click(button);
    expect(retry).toHaveBeenCalledTimes(1);
  });
});

describe('right-to-left', () => {
  it('keeps the ERP page header static and free of breadcrumbs', () => {
    render(
      <MemoryRouter>
        <ModuleScreenScope
          screen={{
            moduleId: 'invoices',
            moduleTitle: 'Invoicing',
            category: 'Finance',
            icon: FileTextIcon,
            hue: 'indigo',
            path: '/erp/invoicing/aging',
            modulePath: '/erp/invoicing',
          }}
        >
          <ErpPage title="Aging">
            <p>Body</p>
          </ErpPage>
        </ModuleScreenScope>
      </MemoryRouter>,
    );
    expect(screen.queryByRole('navigation', { name: 'Breadcrumb' })).toBeNull();
    expect(screen.getByRole('heading', { level: 1, name: 'Aging' })).toBeTruthy();
  });
});
