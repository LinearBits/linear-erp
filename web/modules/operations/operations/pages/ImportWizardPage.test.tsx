// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('@erp-platform/api/client', () => ({
  createEntity: vi.fn(),
  erpRequest: vi.fn(),
  updateEntity: vi.fn(),
}));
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

import ImportWizardPage from './ImportWizardPage';

afterEach(cleanup);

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
