// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { createEntity, updateEntity } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import DocumentDesignerPage from './DocumentDesignerPage';

const request = vi.fn();
const getEntity = vi.fn();
const listEntities = vi.fn();
const announce = vi.fn();
const toast = vi.fn();

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
  announce: (...args: unknown[]) => announce(...args) as unknown,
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
let allowed: (permission: string) => boolean = () => true;
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => allowed(permission),
}));
vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (...args: unknown[]) => request(...args) as Promise<unknown>,
  getEntity: (...args: unknown[]) => getEntity(...args) as Promise<unknown>,
  listEntities: (...args: unknown[]) => listEntities(...args) as Promise<unknown>,
  createEntity: vi.fn(),
  updateEntity: vi.fn(),
}));
vi.mock('@erp-platform/api/platformApi', () => ({
  previewErpTemplate: () => Promise.resolve({ html: '' }),
  saveTemplatePartial: vi.fn(),
}));

let releaseStandard: (content: string) => void = () => undefined;

function Location() {
  return <output aria-label="Template address">{useLocation().search}</output>;
}

function renderAt(search: string) {
  return render(
    <MemoryRouter initialEntries={[`/erp/templates/designer${search}`]}>
      <DocumentDesignerPage />
      <Location />
    </MemoryRouter>,
  );
}

const markup = () => screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Template markup' });
const layoutName = () =>
  screen.getAllByRole<HTMLInputElement>('textbox', { name: 'Name' })[0]?.value;

beforeEach(() => {
  resetErpResourcesForTests();
  request.mockReset();
  getEntity.mockReset();
  listEntities.mockReset();
  announce.mockReset();
  toast.mockReset();
  vi.mocked(createEntity).mockReset();
  vi.mocked(updateEntity).mockReset().mockResolvedValue({ id: 't2' });
  allowed = () => true;
  listEntities.mockResolvedValue({
    items: [
      { id: 't2', name: 'Receipt', category: 'invoice' },
      { id: 't3', name: 'Delivery', category: 'invoice' },
    ],
    total: 2,
  });
  request.mockImplementation((path: string) =>
    path.endsWith('/templates/standard')
      ? new Promise((resolve) => {
          releaseStandard = (content) => resolve({ data: { content } });
        })
      : Promise.resolve({ data: [] }),
  );
});
afterEach(cleanup);

describe('DocumentDesignerPage', () => {
  it('searches available templates by name and document type', async () => {
    renderAt('?kind=invoice');
    await screen.findByRole('option', { name: 'Receipt · Invoice' });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a template' }), {
      target: { value: 'delivery invoice' },
    });
    expect(screen.queryByRole('option', { name: 'Receipt · Invoice' })).toBeNull();
    expect(screen.getByRole('option', { name: 'Delivery · Invoice' })).toBeTruthy();
  });

  it('finds a literal token and replaces all occurrences without interpreting replacement syntax', () => {
    renderAt('?kind=invoice');
    fireEvent.change(markup(), { target: { value: '<p>{{name}} {{name}}</p>' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Find in markup' }), {
      target: { value: '{{name}}' },
    });
    expect(screen.getByText('2 matches')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Find next' }));
    expect(markup().value.slice(markup().selectionStart, markup().selectionEnd)).toBe('{{name}}');
    fireEvent.change(screen.getByRole('textbox', { name: 'Replace with' }), {
      target: { value: '$&' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Replace all' }));
    expect(markup().value).toBe('<p>$& $&</p>');
  });

  it('makes a copy from the current markup and saves only the new template', async () => {
    getEntity.mockResolvedValue({
      id: 't2',
      name: 'Receipt',
      category: 'invoice',
      content: '<p>R</p>',
    });
    vi.mocked(createEntity).mockResolvedValue({ id: 't8' });
    renderAt('?template=t2');
    await waitFor(() => expect(layoutName()).toBe('Receipt'));
    fireEvent.change(markup(), { target: { value: '<p>Draft</p>' } });
    fireEvent.click(screen.getByRole('button', { name: 'Copy layout' }));
    expect(layoutName()).toBe('Receipt (copy)');
    expect(markup().value).toBe('<p>Draft</p>');
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(screen.getByLabelText('Template address').textContent).toBe('?template=t8'),
    );
    expect(updateEntity).not.toHaveBeenCalled();
    expect(createEntity).toHaveBeenCalledTimes(1);
  });

  it('starts from the standard layout when nothing was typed yet', async () => {
    renderAt('?kind=invoice&from=standard');
    await act(async () => releaseStandard('<p>Standard</p>'));
    await waitFor(() => expect(markup().value).toBe('<p>Standard</p>'));
    expect(layoutName()).toBe('Copy of the standard layout');
  });

  it('keeps what was typed when the standard layout arrives late', async () => {
    renderAt('?kind=invoice&from=standard');
    fireEvent.change(markup(), { target: { value: '<p>Mine</p>' } });
    await act(async () => releaseStandard('<p>Standard</p>'));
    expect(markup().value).toBe('<p>Mine</p>');
    expect(layoutName()).toBe('New layout');
  });

  it('starts an unsaved copy of a starter, with its document type', async () => {
    renderAt('?kind=invoice&from=starter-quotation-proposal');
    await waitFor(() => expect(layoutName()).toBe('Proposal with Next Steps (copy)'));
    expect(markup().value).toContain('How to start');
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Document' }).value).toBe(
      'quotation',
    );
    expect(getEntity).not.toHaveBeenCalled();
  });

  it('starts an unsaved copy of a saved template and leaves the saved one alone', async () => {
    getEntity.mockResolvedValue({
      id: 't7',
      name: 'Branded order',
      category: 'sales_order',
      content: '<p>Ours</p>',
    });
    vi.mocked(createEntity).mockResolvedValue({ id: 't8' });
    renderAt('?kind=sales_order&from=t7');
    await waitFor(() => expect(layoutName()).toBe('Branded order (copy)'));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(screen.getByLabelText('Template address').textContent).toBe(
        '?kind=sales_order&template=t8',
      ),
    );
    expect(createEntity).toHaveBeenCalledWith('Template', {
      name: 'Branded order (copy)',
      category: 'sales_order',
      content: '<p>Ours</p>',
      is_active: true,
    });
    expect(updateEntity).not.toHaveBeenCalled();
  });

  it('asks before opening another layout over unsaved edits', async () => {
    getEntity.mockResolvedValue({
      id: 't2',
      name: 'Receipt',
      category: 'invoice',
      content: '<p>R</p>',
    });
    renderAt('?kind=invoice');
    fireEvent.change(markup(), { target: { value: '<p>Mine</p>' } });
    const picker = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Template' });
    await screen.findByRole('option', { name: 'Receipt · Invoice' });

    fireEvent.change(picker, { target: { value: 't2' } });
    const ask = screen.getByRole('alertdialog', { name: 'Discard your changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Cancel' }));
    expect(markup().value).toBe('<p>Mine</p>');
    expect(getEntity).not.toHaveBeenCalled();

    fireEvent.change(picker, { target: { value: 't2' } });
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Discard changes' }),
    );
    await waitFor(() => expect(markup().value).toBe('<p>R</p>'));
    expect(layoutName()).toBe('Receipt');
  });

  it('explains why a layout without a name cannot be saved', () => {
    renderAt('?kind=invoice');
    const name = screen.getAllByRole<HTMLInputElement>('textbox', { name: /Name/ })[0];
    fireEvent.change(name as HTMLInputElement, { target: { value: ' ' } });
    expect(name?.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Give the layout a name to save it.')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Save' }).hasAttribute('disabled')).toBe(true);
  });

  it('shows a failed template in the markup section instead of other markup', async () => {
    getEntity.mockRejectedValue(new Error('The server is down.'));
    renderAt('?template=t1');
    const markupSection = (await screen.findByText('Could not load this template.')).closest(
      '[role="alert"]',
    );
    expect(markupSection).toBeTruthy();
    expect(within(markupSection as HTMLElement).getByText('The server is down.')).toBeTruthy();
    expect(screen.queryByRole('textbox', { name: 'Template markup' })).toBeNull();
    expect(screen.queryByText('References all found')).toBeNull();
  });

  it('does not ask again for changes already discarded', async () => {
    getEntity.mockRejectedValue(new Error('The server is down.'));
    renderAt('?kind=invoice');
    fireEvent.change(markup(), { target: { value: '<p>Mine</p>' } });
    const picker = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Template' });
    await screen.findByRole('option', { name: 'Delivery · Invoice' });

    fireEvent.change(picker, { target: { value: 't3' } });
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Discard changes' }),
    );
    expect(await screen.findByText('Could not load this template.')).toBeTruthy();

    fireEvent.change(picker, { target: { value: '' } });
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(markup().value).toContain('{{> document_styles}}');
  });

  it('leaves focus in the markup when the template list or partials fail to load', async () => {
    let failList: (err: Error) => void = () => undefined;
    let failPartials: (err: Error) => void = () => undefined;
    listEntities.mockImplementation(
      () =>
        new Promise((_resolve, reject) => {
          failList = reject;
        }),
    );
    request.mockImplementation((path: string) =>
      path.endsWith('/templates/partials')
        ? new Promise((_resolve, reject) => {
            failPartials = reject;
          })
        : Promise.resolve({ data: [] }),
    );
    renderAt('?kind=invoice');
    markup().focus();
    fireEvent.change(markup(), { target: { value: '<p>Mine</p>' } });

    await act(async () => failList(new Error('The server is down.')));
    await act(async () => failPartials(new Error('Timed out.')));

    const templatesLine = (await screen.findByText(/Could not load your templates\./)).closest('p');
    const partialsLine = (await screen.findByText(/Could not load the partials\./)).closest('p');
    expect(templatesLine?.getAttribute('role')).toBe('status');
    expect(partialsLine?.getAttribute('role')).toBe('status');
    expect(document.activeElement).toBe(markup());
    expect(markup().value).toBe('<p>Mine</p>');
    expect(announce).toHaveBeenCalledWith(
      'Could not load your templates. The server is down.',
      'polite',
      { merge: true },
    );
    expect(announce).toHaveBeenCalledWith('Could not load the partials. Timed out.', 'polite', {
      merge: true,
    });
  });

  it('hands focus to the markup when a save leaves nothing to save', async () => {
    getEntity.mockResolvedValue({
      id: 't2',
      name: 'Receipt',
      category: 'invoice',
      content: '<p>R</p>',
    });
    renderAt('?template=t2');
    await waitFor(() => expect(layoutName()).toBe('Receipt'));
    fireEvent.change(markup(), { target: { value: '<p>Wide</p>' } });
    const save = screen.getByRole('button', { name: 'Save' });
    save.focus();
    fireEvent.click(save);

    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Saved' }).hasAttribute('disabled')).toBe(true),
    );
    await waitFor(() => expect(document.activeElement).toBe(markup()));
  });

  it('lets a change to the name alone be saved', async () => {
    getEntity.mockResolvedValue({
      id: 't2',
      name: 'Receipt',
      category: 'invoice',
      content: '<p>R</p>',
    });
    renderAt('?template=t2');
    await waitFor(() => expect(layoutName()).toBe('Receipt'));
    expect(screen.getByRole('button', { name: 'Saved' }).hasAttribute('disabled')).toBe(true);

    const name = screen.getAllByRole<HTMLInputElement>('textbox', { name: /Name/ })[0];
    fireEvent.change(name as HTMLInputElement, { target: { value: 'Wide receipt' } });
    expect(screen.getByRole('button', { name: 'Save' }).hasAttribute('disabled')).toBe(false);
  });

  it('starts a new layout clean when a saved template was open', async () => {
    getEntity.mockResolvedValue({
      id: 't2',
      name: 'Receipt',
      category: 'invoice',
      content: '<p>R</p>',
    });
    renderAt('?template=t2');
    await waitFor(() => expect(layoutName()).toBe('Receipt'));
    await screen.findByRole('option', { name: 'Receipt · Invoice' });
    fireEvent.change(screen.getByRole('combobox', { name: 'Template' }), { target: { value: '' } });
    await waitFor(() => expect(layoutName()).toBe('New layout'));
    expect(markup().value).toContain('{{> document_styles}}');
  });

  it('saves nothing from the keyboard while there is nothing to save', async () => {
    getEntity.mockResolvedValue({
      id: 't2',
      name: 'Receipt',
      category: 'invoice',
      content: '<p>R</p>',
    });
    const first = renderAt('?kind=invoice');
    await act(async () => {
      fireEvent.keyDown(document, { key: 's', ctrlKey: true });
    });
    expect(createEntity).not.toHaveBeenCalled();
    first.unmount();

    renderAt('?template=t2');
    await waitFor(() => expect(layoutName()).toBe('Receipt'));
    await act(async () => {
      fireEvent.keyDown(document, { key: 's', ctrlKey: true });
    });
    expect(updateEntity).not.toHaveBeenCalled();
  });

  it('leaves a template’s active flag alone when saving its markup', async () => {
    getEntity.mockResolvedValue({
      id: 't2',
      name: 'Receipt',
      category: 'invoice',
      content: '<p>R</p>',
      is_active: false,
      updated_at: '2026-12-26T10:00:00Z',
    });
    vi.mocked(updateEntity).mockResolvedValue({ id: 't2' });
    renderAt('?template=t2');
    await waitFor(() => expect(layoutName()).toBe('Receipt'));
    fireEvent.change(markup(), { target: { value: '<p>Wide</p>' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    });
    expect(updateEntity).toHaveBeenCalledWith(
      'Template',
      't2',
      { name: 'Receipt', category: 'invoice', content: '<p>Wide</p>' },
      '2026-12-26T10:00:00Z',
    );
  });

  it('offers editing only what the role may save', async () => {
    allowed = (permission) => permission === 'templates:create';
    getEntity.mockResolvedValue({ id: 't2', name: 'Receipt', category: 'invoice', content: '' });
    renderAt('?template=t2');
    await waitFor(() => expect(layoutName()).toBe('Receipt'));
    expect(markup().readOnly).toBe(true);
    expect(screen.queryByText('Your partials')).toBeNull();
    cleanup();
    renderAt('?kind=invoice');
    expect(markup().readOnly).toBe(false);
    cleanup();
    allowed = () => true;
    renderAt('?kind=invoice');
    expect(screen.getByText('Your partials')).toBeTruthy();
  });

  const layout = (content: string, updatedAt: string) => ({
    id: 't2',
    name: 'Receipt',
    category: 'invoice',
    content,
    updated_at: updatedAt,
  });

  it('shows the layout a colleague saved since it was last open here', async () => {
    getEntity.mockResolvedValue(layout('<p>Old</p>', '2026-12-26T10:00:00Z'));
    const first = renderAt('?template=t2');
    await waitFor(() => expect(markup().value).toBe('<p>Old</p>'));
    first.unmount();

    getEntity.mockResolvedValue(layout('<p>Theirs</p>', '2026-12-26T11:00:00Z'));
    vi.useFakeTimers({ now: Date.now() + 5 * 60_000, toFake: ['Date'] });
    try {
      renderAt('?template=t2');
      await waitFor(() => expect(markup().value).toBe('<p>Theirs</p>'));
    } finally {
      vi.useRealTimers();
    }
  });

  it('refuses to overwrite a layout someone else saved and keeps what was typed', async () => {
    getEntity.mockResolvedValue(layout('<p>R</p>', '2026-12-26T10:00:00Z'));
    vi.mocked(updateEntity).mockResolvedValueOnce(layout('<p>One</p>', '2026-12-26T10:05:00Z'));
    renderAt('?template=t2');
    await waitFor(() => expect(layoutName()).toBe('Receipt'));
    const saveTyped = async (value: string) => {
      fireEvent.change(markup(), { target: { value } });
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: 'Save' }));
      });
    };
    await saveTyped('<p>One</p>');
    vi.mocked(updateEntity).mockRejectedValueOnce(new ErpApiError('stale', 412));
    await saveTyped('<p>Two</p>');

    expect(vi.mocked(updateEntity).mock.calls.map((call) => call[3])).toEqual([
      '2026-12-26T10:00:00Z',
      '2026-12-26T10:05:00Z',
    ]);
    expect(toast).toHaveBeenLastCalledWith(expect.stringContaining('Someone saved this'), 'error');
    expect(markup().value).toBe('<p>Two</p>');
    expect(screen.getByRole('button', { name: 'Save' }).hasAttribute('disabled')).toBe(false);
  });

  it('reloads a template after switching to New layout or Copy layout and coming back', async () => {
    getEntity.mockResolvedValue(layout('<p>Original</p>', '2026-12-26T10:00:00Z'));
    renderAt('?template=t2');
    await waitFor(() => expect(markup().value).toBe('<p>Original</p>'));

    // Switching to New layout resets loadedFor & version once URL clears, so returning to t2 reloads its layout.
    fireEvent.change(screen.getByRole('combobox', { name: 'Template' }), { target: { value: '' } });
    await waitFor(() => expect(layoutName()).toBe('New layout'));
    expect(markup().value).not.toBe('<p>Original</p>');

    fireEvent.change(screen.getByRole('combobox', { name: 'Template' }), {
      target: { value: 't2' },
    });
    await waitFor(() => expect(markup().value).toBe('<p>Original</p>'));

    // Copying layout also clears loadedFor once URL clears, so switching back to t2 restores the saved markup.
    fireEvent.click(screen.getByRole('button', { name: 'Copy layout' }));
    await waitFor(() => expect(layoutName()).toBe('Receipt (copy)'));
    fireEvent.change(screen.getByRole('combobox', { name: 'Template' }), {
      target: { value: 't2' },
    });
    const confirm = screen.queryByRole('alertdialog');
    if (confirm)
      fireEvent.click(within(confirm).getByRole('button', { name: /Discard|Leave|Switch/ }));
    await waitFor(() => expect(markup().value).toBe('<p>Original</p>'));
    expect(layoutName()).toBe('Receipt');
  });
});
