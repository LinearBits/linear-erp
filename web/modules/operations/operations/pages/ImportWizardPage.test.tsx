// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const callErpFunction = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpBootstrap: () => ({ data: undefined }),
  useErpSession: () => ({ status: 'loading' }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import type { ImportRun } from '../lib/importRun';
import ImportWizardPage from './ImportWizardPage';

afterEach(() => {
  cleanup();
  callErpFunction.mockReset();
  resetErpResourcesForTests();
});

const COUNTS = {
  unchecked: 0,
  to_create: 1,
  to_update: 0,
  created: 0,
  updated: 0,
  skipped: 0,
  refused: 0,
  undone: 0,
  kept: 0,
};
const run = (over: Partial<ImportRun> = {}): ImportRun => ({
  id: 'run-1',
  entity: 'Customer',
  entity_label: 'Customers',
  file_name: 'customers.csv',
  status: 'draft',
  on_match: 'skip',
  match_field: 'email',
  total: 1,
  counts: COUNTS,
  notes: [],
  ignored_fields: [],
  can_undo: false,
  mine: true,
  ...over,
});

/** A server that takes the file and has each import in the state `now` says. */
function serve(now: () => ImportRun) {
  callErpFunction.mockImplementation(() => Promise.resolve(now()));
}

function renderWizard(path = '/erp/operations/import-wizard?target=customers') {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <ImportWizardPage />
    </MemoryRouter>,
  );
}

async function uploadCustomers(container: HTMLElement) {
  const input = container.querySelector<HTMLInputElement>('input[type="file"]');
  if (!input) throw new Error('no file input');
  const file = new File(['Name,Email\nAmira Hassan,amira@example.com\n'], 'customers.csv', {
    type: 'text/csv',
  });
  fireEvent.change(input, { target: { files: [file] } });
  await screen.findByRole('table', { name: 'Fields and the file columns they take' });
}

describe('ImportWizardPage', () => {
  it('previews another source line and identifies local problems before sending any rows', async () => {
    const { container } = renderWizard();
    const file = new File(
      ['Name,Email,Email\nAmira,amira@example.com,other@example.com\n\nOmar,bad,omar@example.com'],
      'customers.csv',
    );
    fireEvent.change(container.querySelector('input[type="file"]')!, { target: { files: [file] } });
    const sample = await screen.findByLabelText('Sample row');
    fireEvent.change(sample, { target: { value: '1' } });
    expect(screen.getByText('Omar')).toBeTruthy();
    expect(screen.getByText(/Line 4 · Email "bad"/)).toBeTruthy();
    expect(screen.getByText(/1 row passes local checks/)).toBeTruthy();
    const email = screen.getByLabelText('Column for Email');
    expect(screen.getAllByRole('option', { name: 'Email (column 3)' }).length).toBeGreaterThan(0);
    fireEvent.change(email, { target: { value: '2' } });
    expect(screen.getByText('omar@example.com')).toBeTruthy();
    expect(screen.getByText(/2 rows pass local checks/)).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('prevents assigning a mapped source column to a second field', async () => {
    const { container } = renderWizard();
    await uploadCustomers(container);
    const email = screen.getByLabelText('Column for Email');
    expect(email.querySelector<HTMLOptionElement>('option[value="0"]')?.disabled).toBe(true);
    fireEvent.change(email, { target: { value: '0' } });
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Check the rows' }).disabled).toBe(
      true,
    );
  });

  it('discards a loaded file on browser navigation to another import target', async () => {
    const Back = () => {
      const navigate = useNavigate();
      return (
        <button type="button" tabIndex={0} onClick={() => void navigate(-1)}>
          Previous target
        </button>
      );
    };
    const { container } = render(
      <MemoryRouter
        initialEntries={[
          '/erp/operations/import-wizard?target=vendors',
          '/erp/operations/import-wizard?target=customers',
        ]}
      >
        <Back />
        <ImportWizardPage />
      </MemoryRouter>,
    );
    await uploadCustomers(container);
    fireEvent.click(screen.getByRole('button', { name: 'Previous target' }));
    expect(screen.getByRole('region', { name: 'Upload a CSV file' })).toBeTruthy();
    expect(screen.queryByText('Amira Hassan')).toBeNull();
  });
  it('offers every import the viewer may run and lands on the file step after a pick', () => {
    renderWizard('/erp/operations/import-wizard');
    expect(screen.getByRole('list', { name: 'What to import' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Customers/ }));
    expect(screen.getByRole('region', { name: 'Upload a CSV file' })).toBeTruthy();
    expect(document.activeElement?.getAttribute('aria-current')).toBe('step');
    expect(document.activeElement?.textContent).toContain('File');
  });

  it('puts focus on the new step once the file is read', async () => {
    const { container } = renderWizard();
    await uploadCustomers(container);
    expect(document.activeElement?.getAttribute('aria-current')).toBe('step');
    expect(document.activeElement?.textContent).toContain('Columns');
  });

  it('reads the Arabic names of a file Excel saved in the Windows code page', async () => {
    const { container } = renderWizard();
    const bytes = [...new TextEncoder().encode('Name\n'), 0xc3, 0xd1, 0xd2, 0x0a];
    fireEvent.change(container.querySelector('input[type="file"]')!, {
      target: { files: [new File([new Uint8Array(bytes)], 'customers.csv')] },
    });
    expect(await screen.findByText(/أرز/)).toBeTruthy();
  });

  it('checks the rows on the server, starts the import and shows how it went', async () => {
    let current = run();
    serve(() => current);
    const { container } = renderWizard();
    await uploadCustomers(container);

    fireEvent.click(screen.getByRole('button', { name: 'Check the rows' }));
    const start = await screen.findByRole('button', { name: 'Import 1 row' });
    expect(callErpFunction.mock.calls.map(([name]) => name)).toEqual([
      'createImport',
      'addImportRows',
      'checkImport',
    ]);
    expect(callErpFunction.mock.calls[0]?.[1]).toMatchObject({
      on_match: 'skip',
      match_field: 'email',
      total_rows: 1,
    });

    current = run({
      status: 'completed',
      counts: { ...COUNTS, to_create: 0, created: 1 },
      can_undo: true,
      undo_until: '2027-01-21T10:00:00Z',
    });
    fireEvent.click(start);
    expect(await screen.findByText('1 customer added')).toBeTruthy();
    expect(callErpFunction).toHaveBeenCalledWith('startImport', { id: 'run-1' });
    expect(screen.getByRole('button', { name: 'Undo import' })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Import another file' }));
    expect(await screen.findByRole('region', { name: 'Upload a CSV file' })).toBeTruthy();
  });

  it('updates records that are already there when asked to', async () => {
    serve(() => run({ on_match: 'update' }));
    const { container } = renderWizard();
    await uploadCustomers(container);
    fireEvent.click(screen.getByRole('button', { name: 'Update the record' }));
    fireEvent.change(screen.getByRole('combobox', { name: 'Recognize it by' }), {
      target: { value: 'full_name' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Check the rows' }));
    await screen.findByRole('button', { name: 'Import 1 row' });
    expect(callErpFunction.mock.calls[0]?.[1]).toMatchObject({
      on_match: 'update',
      match_field: 'full_name',
    });
  });

  it('keeps the file when the check breaks off, and checks again', async () => {
    callErpFunction.mockRejectedValueOnce(new Error('Offline'));
    const { container } = renderWizard();
    await uploadCustomers(container);
    fireEvent.click(screen.getByRole('button', { name: 'Check the rows' }));
    expect((await screen.findByRole('alert')).textContent).toContain('Offline');

    serve(() => run());
    fireEvent.click(screen.getByRole('button', { name: 'Check again' }));
    expect(await screen.findByRole('button', { name: 'Import 1 row' })).toBeTruthy();
  });

  it('opens a running import from its address, without asking before leaving', async () => {
    serve(() => run({ status: 'in_progress' }));
    renderWizard('/erp/operations/import-wizard?target=customers&run=run-1');
    expect(await screen.findByRole('region', { name: /Importing/ })).toBeTruthy();
    expect(screen.getByText(/You can close this page/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'All imports' }));
    expect(screen.getByRole('list', { name: 'What to import' })).toBeTruthy();
  });

  it('asks before dropping a loaded file', async () => {
    const { container } = renderWizard();
    await uploadCustomers(container);

    fireEvent.click(screen.getByRole('button', { name: 'All imports' }));
    expect(screen.getByText('Drop this file?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(
      screen.getByRole('table', { name: 'Fields and the file columns they take' }),
    ).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'All imports' }));
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(screen.getByRole('list', { name: 'What to import' })).toBeTruthy();
  });

  it('stops guarding the tab once back leaves the loaded file for the picker', async () => {
    function Back() {
      const navigate = useNavigate();
      return (
        <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
          Browser back
        </button>
      );
    }
    const leaving = () => {
      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);
      return event.defaultPrevented;
    };
    const { container } = render(
      <MemoryRouter
        initialEntries={[
          '/erp/operations/import-wizard',
          '/erp/operations/import-wizard?target=customers',
        ]}
        initialIndex={1}
      >
        <ImportWizardPage />
        <Back />
      </MemoryRouter>,
    );
    await uploadCustomers(container);
    expect(leaving()).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: 'Browser back' }));
    expect(screen.getByRole('list', { name: 'What to import' })).toBeTruthy();
    expect(leaving()).toBe(false);
  });

  it('leaves at once while no file is loaded', () => {
    renderWizard();
    fireEvent.click(screen.getByRole('button', { name: 'All imports' }));
    expect(screen.queryByText('Drop this file?')).toBeNull();
    expect(screen.getByRole('list', { name: 'What to import' })).toBeTruthy();
  });
});

it('discards an older file read after a new selection', async () => {
  const { container } = renderWizard();
  const input = container.querySelector<HTMLInputElement>('input[type="file"]')!;
  let resolve!: (value: string) => void;
  const pending = new Promise<string>((done) => {
    resolve = done;
  });
  const file = new File([], 'late.csv');
  Object.defineProperty(file, 'text', { value: () => pending });
  fireEvent.change(input, { target: { files: [file] } });
  await uploadCustomers(container);
  await act(async () => {
    resolve('Obsolete,Data\nZ,4');
    await pending;
  });
  expect(screen.queryAllByText(/Obsolete/)).toHaveLength(0);
  expect(screen.getAllByText(/Email/).length).toBeGreaterThan(0);
});
