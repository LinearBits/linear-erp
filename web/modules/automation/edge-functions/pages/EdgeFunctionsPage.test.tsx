// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { ErpApiError } from '@erp-platform/api/http';
import EdgeFunctionsPage from './EdgeFunctionsPage';

const api = vi.hoisted(() => ({
  list: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  remove: vi.fn(),
  call: vi.fn(),
  toast: vi.fn(),
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: api.toast }),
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
      <div>{actions}</div>
      {children}
    </section>
  ),
}));
const denied = vi.hoisted(() => new Set<string>());
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({
    status: 'ready',
    selection: { tenantId: 'tenant', companyId: 'company' },
  }),
  useErpCan: () => (permission: string) => !denied.has(permission),
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: (...args: unknown[]) => api.list(...args) as Promise<unknown>,
  createEntity: (...args: unknown[]) => api.create(...args) as Promise<unknown>,
  updateEntity: (...args: unknown[]) => api.update(...args) as Promise<unknown>,
  deleteEntity: (...args: unknown[]) => api.remove(...args) as Promise<unknown>,
  callErpFunction: (...args: unknown[]) => api.call(...args) as Promise<unknown>,
}));

const ROWS = [
  {
    id: 'f1',
    name: 'alpha',
    description: '',
    script_body: 'return 1;',
    active: true,
    updated_at: '2026-12-26T10:00:00Z',
  },
  {
    id: 'f2',
    name: 'beta',
    description: '',
    script_body: 'return 2;',
    active: false,
    updated_at: '2026-12-26T10:00:00Z',
  },
];

beforeEach(() => {
  denied.clear();
  resetErpResourcesForTests();
  for (const fn of Object.values(api)) fn.mockReset();
  api.list.mockResolvedValue({ items: ROWS, total: ROWS.length, page: 1, size: 100 });
  api.update.mockResolvedValue({});
  api.remove.mockResolvedValue({});
});
afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

async function openPage() {
  render(
    <MemoryRouter>
      <EdgeFunctionsPage />
    </MemoryRouter>,
  );
  const list = await screen.findByRole('list', { name: 'Functions' });
  return (name: string) => within(list).getByRole('button', { name: new RegExp(`^${name}`) });
}

const nameField = () => screen.getByRole('textbox', { name: /Function name/ }) as HTMLInputElement;
const press = (key: string, init: KeyboardEventInit = {}) =>
  fireEvent.keyDown(document.activeElement ?? document.body, { key, ...init });

describe('EdgeFunctionsPage', () => {
  it('asks before discarding typed edits when another function is opened', async () => {
    const row = await openPage();
    fireEvent.click(row('alpha'));
    fireEvent.change(nameField(), { target: { value: 'alpha-2' } });
    expect(screen.getByText('Unsaved')).toBeTruthy();

    fireEvent.click(row('beta'));
    const confirm = await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' });
    fireEvent.click(within(confirm).getByRole('button', { name: 'Cancel' }));
    expect(nameField().value).toBe('alpha-2');

    fireEvent.click(row('beta'));
    fireEvent.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', {
        name: 'Discard changes',
      }),
    );
    await waitFor(() => expect(nameField().value).toBe('beta'));
    expect(screen.queryByText('Unsaved')).toBeNull();
  });

  it('asks the browser before the tab closes only while there are typed edits', async () => {
    const row = await openPage();
    fireEvent.click(row('alpha'));
    const unload = () => {
      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);
      return event.defaultPrevented;
    };
    expect(unload()).toBe(false);

    fireEvent.change(nameField(), { target: { value: 'alpha-2' } });
    expect(unload()).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: 'Save function' }));
    await waitFor(() => expect(screen.queryByText('Unsaved')).toBeNull());
    expect(unload()).toBe(false);
  });

  it('refuses to overwrite a function someone else saved and keeps the script typed', async () => {
    api.update.mockRejectedValue(new ErpApiError('stale', 412));
    const row = await openPage();
    fireEvent.click(row('alpha'));
    const source = screen.getByRole<HTMLTextAreaElement>('textbox', { name: /Handler source/ });
    fireEvent.change(source, { target: { value: 'return 3;' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save function' }));
    await waitFor(() =>
      expect(api.toast).toHaveBeenCalledWith(
        expect.stringContaining('Someone saved this function'),
        'error',
      ),
    );
    expect(source.value).toBe('return 3;');
    expect(screen.getByText('Unsaved')).toBeTruthy();
    expect(api.update.mock.calls[0]?.[3]).toBe('2026-12-26T10:00:00Z');
  });

  it('shows a function the server kept off after an edit, and does not ask to publish it on the next save', async () => {
    denied.add('serverlessfunction:manage');
    denied.add('serverlessfunction:approve');
    api.update.mockResolvedValue({
      id: 'f1',
      active: false,
      updated_at: '2026-12-26T10:05:00Z',
    });
    const row = await openPage();
    fireEvent.click(row('alpha'));
    const live = () => screen.getByRole('switch', { name: 'Enabled for live invocation' });
    expect(live().getAttribute('aria-checked')).toBe('true');

    fireEvent.change(screen.getByRole('textbox', { name: /Handler source/ }), {
      target: { value: 'return 3;' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save function' }));
    await waitFor(() => expect(live().getAttribute('aria-checked')).toBe('false'));
    expect(screen.queryByText('Unsaved')).toBeNull();

    fireEvent.change(screen.getByRole('textbox', { name: /Description/ }), {
      target: { value: 'Returns three' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save function' }));
    await waitFor(() => expect(api.update).toHaveBeenCalledTimes(2));
    expect(api.update).toHaveBeenLastCalledWith(
      'ServerlessFunction',
      'f1',
      expect.objectContaining({ description: 'Returns three', active: false }),
      '2026-12-26T10:05:00Z',
    );
  });

  it('marks the name required without an asterisk in its name', async () => {
    await openPage();
    const name = screen.getByRole('textbox', { name: 'Function name' });
    expect(name.getAttribute('aria-required')).toBe('true');
  });

  it('keeps a create that finishes late out of the function opened meanwhile', async () => {
    let finishCreate: (value: unknown) => void = () => undefined;
    api.create.mockReturnValue(
      new Promise((resolve) => {
        finishCreate = resolve;
      }),
    );
    const row = await openPage();
    fireEvent.change(nameField(), { target: { value: 'gamma' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create function' }));
    expect(api.create).toHaveBeenCalledWith(
      'ServerlessFunction',
      expect.objectContaining({ name: 'gamma' }),
    );

    fireEvent.click(row('beta'));
    fireEvent.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', {
        name: 'Discard changes',
      }),
    );
    await waitFor(() => expect(nameField().value).toBe('beta'));

    await act(async () => {
      finishCreate({ id: 'f3' });
    });
    expect(screen.queryByText('Unsaved')).toBeNull();

    fireEvent.click(await screen.findByRole('button', { name: 'Save function' }));
    await waitFor(() =>
      expect(api.update).toHaveBeenCalledWith(
        'ServerlessFunction',
        'f2',
        expect.objectContaining({ name: 'beta' }),
        '2026-12-26T10:00:00Z',
      ),
    );
  });

  it('starts a new function on n from the header button', async () => {
    const row = await openPage();
    expect(
      screen.getAllByRole('button', { name: 'New function' })[0]?.getAttribute('aria-keyshortcuts'),
    ).toBe('n');
    fireEvent.click(row('alpha'));
    expect(nameField().value).toBe('alpha');
    press('n');
    await waitFor(() => expect(nameField().value).toBe(''));
    expect(document.activeElement).toBe(nameField());
  });

  it('puts focus in the name on n even when the new draft is already open', async () => {
    await openPage();
    press('n');
    await waitFor(() => expect(document.activeElement).toBe(nameField()));
  });

  it('focuses the name of the new draft after discarding typed edits', async () => {
    const row = await openPage();
    fireEvent.click(row('alpha'));
    fireEvent.change(nameField(), { target: { value: 'alpha-2' } });
    fireEvent.click(screen.getAllByRole('button', { name: 'New function' })[0] as HTMLElement);
    fireEvent.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', {
        name: 'Discard changes',
      }),
    );
    await waitFor(() => expect(nameField().value).toBe(''));
    expect(document.activeElement).toBe(nameField());
  });

  it('lists a run with its start time as a machine-readable time', async () => {
    api.call.mockResolvedValue({ ok: true });
    const row = await openPage();
    fireEvent.click(row('alpha'));
    fireEvent.click(screen.getByRole('button', { name: 'Invoke' }));
    const runs = await screen.findByRole('region', { name: /Recent runs/ });
    expect(api.call).toHaveBeenCalledWith('edgeFunctionsInvoke', {
      name: 'alpha',
      payload: { hello: 'world' },
    });
    const time = runs.querySelector('time');
    expect(time?.getAttribute('datetime')).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/);
    expect(time?.getAttribute('title')).toBeTruthy();
    expect(time?.textContent).toBeTruthy();
  });

  it('walks the list with j and k and opens the row under the cursor with Enter', async () => {
    const row = await openPage();
    press('j');
    expect(document.activeElement).toBe(row('alpha'));
    press('j');
    expect(document.activeElement).toBe(row('beta'));
    press('k');
    expect(document.activeElement).toBe(row('alpha'));
    (document.activeElement as HTMLElement).blur();
    press('Enter');
    await waitFor(() => expect(nameField().value).toBe('alpha'));
  });

  it('moves focus to the next function after a delete', async () => {
    api.remove.mockImplementation(async () => {
      api.list.mockResolvedValue({ items: [ROWS[1]], total: 1, page: 1, size: 100 });
      return {};
    });
    const row = await openPage();
    fireEvent.click(row('alpha'));
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog', { name: 'Delete alpha?' });
    fireEvent.click(within(confirm).getByRole('button', { name: 'Delete function' }));
    await waitFor(() => expect(api.remove).toHaveBeenCalledWith('ServerlessFunction', 'f1'));
    await waitFor(() => expect(document.activeElement).toBe(row('beta')));
    await waitFor(() => expect(screen.queryByRole('button', { name: /^alpha/ })).toBeNull());
    expect(document.activeElement).toBe(row('beta'));
    expect(nameField().value).toBe('');
  });

  it('moves focus to the name field after deleting the only function', async () => {
    api.list.mockResolvedValue({ items: [ROWS[0]], total: 1, page: 1, size: 100 });
    api.remove.mockImplementation(async () => {
      api.list.mockResolvedValue({ items: [], total: 0, page: 1, size: 100 });
      return {};
    });
    const row = await openPage();
    fireEvent.click(row('alpha'));
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog', { name: 'Delete alpha?' });
    fireEvent.click(within(confirm).getByRole('button', { name: 'Delete function' }));
    await waitFor(() => expect(api.remove).toHaveBeenCalledWith('ServerlessFunction', 'f1'));
    await waitFor(() => expect(document.activeElement).toBe(nameField()));
    expect(nameField().value).toBe('');
  });

  it('puts focus in the name of a clone, ready to rename', async () => {
    const row = await openPage();
    fireEvent.click(row('alpha'));
    fireEvent.click(screen.getByRole('button', { name: 'Clone' }));
    await waitFor(() => expect(document.activeElement).toBe(nameField()));
    expect(nameField().value).toBe('alpha-copy');
  });

  it('focuses the name instead of saving an unnamed function on ⌘S', async () => {
    await openPage();
    press('s', { metaKey: true });
    expect(document.activeElement).toBe(nameField());
    expect(api.create).not.toHaveBeenCalled();
  });

  it('marks a payload that is not JSON on the field and returns focus to it', async () => {
    const row = await openPage();
    fireEvent.click(row('alpha'));
    const payload = screen.getByRole('textbox', { name: 'JSON payload' });
    fireEvent.change(payload, { target: { value: '{oops' } });
    fireEvent.click(screen.getByRole('button', { name: 'Invoke' }));
    await waitFor(() => expect(payload.getAttribute('aria-invalid')).toBe('true'));
    expect(document.activeElement).toBe(payload);
    expect(api.call).not.toHaveBeenCalled();

    fireEvent.change(payload, { target: { value: '{}' } });
    expect(payload.getAttribute('aria-invalid')).toBeNull();
  });

  it('shows a starter and its settings before putting it in the editor', async () => {
    await openPage();
    fireEvent.click(screen.getByRole('button', { name: /^Browse \d+ starters$/ }));
    const sheet = await screen.findByRole('dialog', { name: 'Function starters' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Loyalty points' }));
    const detail = await screen.findByRole('dialog', { name: 'Loyalty points' });
    expect(within(detail).getByText(/"points": 168/)).toBeTruthy();

    const perUnit = within(detail).getByLabelText('Points for each 1.00 spent');
    fireEvent.change(perUnit, { target: { value: 'many' } });
    fireEvent.click(within(detail).getByRole('button', { name: 'Use this starter' }));
    expect(within(detail).getByText(/Enter a number/)).toBeTruthy();
    expect(nameField().value).toBe('');

    fireEvent.change(perUnit, { target: { value: '3' } });
    fireEvent.click(within(detail).getByRole('button', { name: 'Use this starter' }));
    await waitFor(() => expect(nameField().value).toBe('loyalty-points'));
    const source = screen.getByRole<HTMLTextAreaElement>('textbox', { name: /Handler source/ });
    expect(source.value).toContain('pointsPerUnit: 3,');
    expect(
      screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'JSON payload' }).value,
    ).toContain('birthday_month');
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(api.create).not.toHaveBeenCalled();
  });

  it('keeps a test payload the person typed when a starter is used', async () => {
    await openPage();
    const payload = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'JSON payload' });
    fireEvent.change(payload, { target: { value: '{ "amount": 3 }' } });
    fireEvent.click(screen.getByRole('button', { name: /^Browse \d+ starters$/ }));
    fireEvent.click(await screen.findByRole('button', { name: 'Budget check' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Use this starter' }));
    await waitFor(() => expect(nameField().value).toBe('validate-po-budget'));
    expect(payload.value).toBe('{ "amount": 3 }');
  });
});
