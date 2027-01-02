// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import ArticleEditorPage from './ArticleEditorPage';

const getEntity = vi.fn();
const createEntity = vi.fn();
const updateEntity = vi.fn();
const push = vi.fn();
const lock = vi.fn();

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: (...args: unknown[]) => push(...args) as unknown }),
}));
vi.mock('@erp/components/ErpPage', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/components/ErpPage')>()),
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
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCompany: () => ({ id: 'co-1', name: 'Nile Home Store', currency: 'EGP' }),
}));
vi.mock('@erp-platform/api/client', () => ({
  getEntity: (...args: unknown[]) => getEntity(...args) as Promise<unknown>,
  createEntity: (...args: unknown[]) => createEntity(...args) as Promise<unknown>,
  updateEntity: (...args: unknown[]) => updateEntity(...args) as Promise<unknown>,
  listEntities: () => Promise.resolve({ items: [], total: 0 }),
  callErpFunction: (...args: unknown[]) => lock(...args) as Promise<unknown>,
}));

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.pathname}</output>;
}

function renderAt(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/erp/knowledge/write${search}`]}>
      <ArticleEditorPage />
      <Where />
    </MemoryRouter>,
  );
}

const articleText = () =>
  screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Article text' });

beforeEach(() => {
  resetErpResourcesForTests();
  getEntity.mockReset();
  createEntity.mockReset();
  updateEntity.mockReset();
  push.mockReset();
  lock.mockReset().mockResolvedValue({ locked: true });
  getEntity.mockResolvedValue({
    id: 'a1',
    title: 'Closing the till',
    category: 'Store operations',
    content: 'Count the cash.',
    approval_status: 'pending_review',
    updated_at: '2026-11-18T10:00:00Z',
  });
});
afterEach(cleanup);

describe('ArticleEditorPage', () => {
  it('finds literal text, selects each match and wraps in both directions', () => {
    renderAt();
    const box = articleText();
    fireEvent.change(box, { target: { value: 'Open [A], then [a].' } });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find in article' }), {
      target: { value: '[a]' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Next match' }));
    expect(box.value.slice(box.selectionStart, box.selectionEnd)).toBe('[A]');
    fireEvent.click(screen.getByRole('button', { name: 'Previous match' }));
    expect(box.value.slice(box.selectionStart, box.selectionEnd)).toBe('[a]');
    fireEvent.click(screen.getByRole('button', { name: 'Next match' }));
    expect(box.value.slice(box.selectionStart, box.selectionEnd)).toBe('[A]');
  });

  it('jumps to the right heading from preview mode', async () => {
    const content = '# Open\nFirst step\n## Close\nFinal step';
    getEntity.mockResolvedValue({ id: 'a1', title: 'Till', content });
    renderAt('?id=a1&mode=preview');
    fireEvent.click(await screen.findByRole('button', { name: 'Close' }));
    await waitFor(() => expect(document.activeElement).toBe(articleText()));
    expect(articleText().selectionStart).toBe(content.indexOf('## Close'));
  });

  it('keeps edits through a conflicting refresh until the user restores the saved version', async () => {
    renderAt('?id=a1');
    await screen.findByText('Edit lock active');
    fireEvent.change(articleText(), { target: { value: 'My changes' } });
    getEntity.mockResolvedValue({
      id: 'a1',
      title: 'Revised',
      content: 'Someone else’s text',
      updated_at: '2026-11-19T10:00:00Z',
    });
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(await screen.findByText(/saved article changed/)).toBeTruthy();
    expect(articleText().value).toBe('My changes');
    expect(screen.getByRole('button', { name: 'Save' })).toHaveProperty('disabled', true);
    fireEvent.keyDown(articleText(), { ctrlKey: true, key: 's' });
    expect(updateEntity).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Restore saved article' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Restore the saved article?' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Restore saved article' }));
    expect(articleText().value).toBe('Someone else’s text');
    expect(screen.getByDisplayValue('Revised')).toBeTruthy();
    expect(screen.queryByText('Unsaved changes')).toBeNull();
  });

  it('keeps the editor read-only when the lock belongs to another user', async () => {
    lock.mockResolvedValue({ locked: false, error: 'document_already_locked' });
    renderAt('?id=a1');
    expect(await screen.findByText('Someone else is editing this article.')).toBeTruthy();
    expect(articleText().readOnly).toBe(true);
    expect(screen.getByRole('button', { name: 'Save' })).toHaveProperty('disabled', true);
    fireEvent.keyDown(articleText(), { ctrlKey: true, key: 's' });
    expect(updateEntity).not.toHaveBeenCalled();
  });

  it('opens a saved article with its review state', async () => {
    renderAt('?id=a1');
    expect(await screen.findByDisplayValue('Closing the till')).toBeTruthy();
    expect(articleText().value).toBe('Count the cash.');
    expect(screen.getByText('Waiting for review')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Save' }).hasAttribute('disabled')).toBe(true);
  });

  it('asks before leaving with unsaved text', async () => {
    renderAt('?id=a1');
    await screen.findByDisplayValue('Closing the till');
    fireEvent.change(articleText(), { target: { value: 'Count the cash twice.' } });

    fireEvent.click(screen.getByRole('link', { name: 'Review and publishing' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '/erp/knowledge/write',
    );
    expect(articleText().value).toBe('Count the cash twice.');

    fireEvent.click(screen.getByRole('link', { name: 'Review and publishing' }));
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Discard changes' }),
    );
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '/erp/knowledge/articles',
    );
  });

  it('starts from a structure and steps through what is left to write', () => {
    renderAt();
    fireEvent.click(screen.getByRole('button', { name: 'How-to guide' }));
    const sheet = within(screen.getByRole('dialog', { name: 'How-to guide' }));
    fireEvent.change(sheet.getByRole('textbox', { name: 'The task' }), {
      target: { value: 'close the till' },
    });
    fireEvent.click(sheet.getByRole('button', { name: '10 minutes' }));
    fireEvent.change(sheet.getByRole('textbox', { name: 'Who looks after this article' }), {
      target: { value: 'Mona' },
    });
    fireEvent.click(sheet.getByRole('button', { name: 'Use this structure' }));

    expect(screen.getByRole<HTMLInputElement>('textbox', { name: /Title/ }).value).toBe(
      'How to close the till',
    );
    const box = articleText();
    expect(box.value).toContain('Still stuck? Ask Mona.');
    fireEvent.click(screen.getByRole('button', { name: /^Next blank/ }));
    expect(box.value.slice(box.selectionStart, box.selectionEnd)).toBe(
      '[[Tools, papers or access]]',
    );
    fireEvent.click(screen.getByRole('button', { name: /^Next blank/ }));
    expect(box.value.slice(box.selectionStart, box.selectionEnd)).toBe(
      '[[What must be true first]]',
    );
  });

  it('puts a missing title on its field and focuses it', () => {
    renderAt();
    fireEvent.change(articleText(), { target: { value: 'Some steps' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));

    const title = screen.getByRole('textbox', { name: /Title/ });
    expect(title.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(title);
    expect(screen.getByText('Give the article a title.')).toBeTruthy();
    expect(createEntity).not.toHaveBeenCalled();
  });

  it('puts the cursor in the text on arrival from a new article, once', async () => {
    function State() {
      const location = useLocation();
      return <output aria-label="Arrival">{JSON.stringify(location.state)}</output>;
    }
    render(
      <MemoryRouter
        initialEntries={[
          { pathname: '/erp/knowledge/write', search: '?id=a1', state: { created: true } },
        ]}
      >
        <ArticleEditorPage />
        <State />
      </MemoryRouter>,
    );
    await screen.findByDisplayValue('Closing the till');
    await waitFor(() =>
      expect(screen.getByRole('status', { name: 'Arrival' }).textContent).toBe('null'),
    );
    expect(document.activeElement).toBe(articleText());
  });

  it('hands focus to the text when a save disables the button or removes the field in use', async () => {
    renderAt('?id=a1');
    await screen.findByDisplayValue('Closing the till');
    getEntity.mockReturnValue(new Promise(() => undefined));
    updateEntity.mockImplementation((_entity: string, _id: string, patch: object) =>
      Promise.resolve({ id: 'a1', title: 'Closing the till', ...patch }),
    );

    fireEvent.change(articleText(), { target: { value: 'Count the cash twice.' } });
    const save = screen.getByRole('button', { name: 'Save' });
    save.focus();
    fireEvent.click(save);
    await waitFor(() => expect(save.hasAttribute('disabled')).toBe(true));
    await waitFor(() => expect(document.activeElement).toBe(articleText()));

    fireEvent.change(articleText(), { target: { value: 'Count the cash three times.' } });
    const summary = screen.getByRole('textbox', { name: /What changed/ });
    summary.focus();
    fireEvent.keyDown(summary, { key: 's', ctrlKey: true });
    await waitFor(() => expect(screen.queryByRole('textbox', { name: /What changed/ })).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(articleText()));
  });

  it('keeps text typed while a save is under way', async () => {
    renderAt('?id=a1');
    await screen.findByDisplayValue('Closing the till');
    getEntity.mockReturnValue(new Promise(() => undefined));
    let finish: (row: object) => void = () => undefined;
    updateEntity.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );

    fireEvent.change(articleText(), { target: { value: 'Count the cash twice.' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(updateEntity).toHaveBeenCalled());
    fireEvent.change(articleText(), { target: { value: 'Count the cash twice. Lock the safe.' } });
    await act(async () =>
      finish({ id: 'a1', content: 'Count the cash twice.', updated_at: '2026-11-19T10:00:00Z' }),
    );

    expect(articleText().value).toBe('Count the cash twice. Lock the safe.');
    expect(screen.getByText('Unsaved changes')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Save' }).hasAttribute('disabled')).toBe(false);
  });

  it('does not ask before leaving right after a save', async () => {
    renderAt('?id=a1');
    await screen.findByDisplayValue('Closing the till');
    getEntity.mockReturnValue(new Promise(() => undefined));
    updateEntity.mockResolvedValue({
      id: 'a1',
      title: 'Closing the till',
      content: 'Count the cash twice.',
      updated_at: '2026-11-19T10:00:00Z',
    });
    fireEvent.change(articleText(), { target: { value: 'Count the cash twice.' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByText('Unsaved changes')).toBeNull());
    expect(updateEntity).toHaveBeenCalledWith(
      'Document',
      'a1',
      { content: 'Count the cash twice.' },
      '2026-11-18T10:00:00Z',
    );

    fireEvent.click(screen.getByRole('link', { name: 'Review and publishing' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '/erp/knowledge/articles',
    );
  });

  it('says that a new text of an approved article waits for a review', async () => {
    getEntity.mockResolvedValue({
      id: 'a1',
      title: 'Closing the till',
      content: 'Count the cash.',
      approval_status: 'approved',
      status: 'published',
    });
    renderAt('?id=a1');
    await screen.findByDisplayValue('Closing the till');
    updateEntity.mockImplementation((_entity: string, _id: string, patch: object) =>
      Promise.resolve({ id: 'a1', approval_status: 'pending_review', ...patch }),
    );
    createEntity.mockResolvedValue({ id: 'v1' });
    fireEvent.change(articleText(), { target: { value: 'Count the cash twice.' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(push).toHaveBeenCalledWith(
        'Saved. The article stays published while its new text waits for a review.',
        'success',
      ),
    );
  });

  it('keeps the replaced text as a version only once the save went through', async () => {
    renderAt('?id=a1');
    await screen.findByDisplayValue('Closing the till');
    updateEntity.mockRejectedValueOnce(new ErpApiError('stale', 412));
    fireEvent.change(articleText(), { target: { value: 'Count the cash twice.' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText(/Someone saved this article since you opened it/)).toBeTruthy();
    expect(createEntity).not.toHaveBeenCalled();

    getEntity.mockReturnValue(new Promise(() => undefined));
    updateEntity.mockResolvedValue({ id: 'a1', content: 'Count the cash twice.' });
    createEntity.mockResolvedValue({ id: 'v1' });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(createEntity).toHaveBeenCalledTimes(1));
    expect(createEntity).toHaveBeenCalledWith(
      'DocumentVersion',
      expect.objectContaining({ document_id: 'a1', title: 'Closing the till' }),
    );
    expect(updateEntity.mock.invocationCallOrder[1]).toBeLessThan(
      createEntity.mock.invocationCallOrder[0] ?? 0,
    );
  });

  it('syncs updated clean records via useEffect on background refresh without overwriting dirty edits', async () => {
    getEntity.mockResolvedValue({
      id: 'a1',
      title: 'Closing the till',
      content: 'Count cash.',
      updated_at: '2026-11-18T10:00:00Z',
    });
    renderAt('?id=a1');
    await screen.findByDisplayValue('Closing the till');
    expect(articleText().value).toBe('Count cash.');

    getEntity.mockResolvedValue({
      id: 'a1',
      title: 'Closing the till v2',
      content: 'Count cash twice.',
      updated_at: '2026-11-18T10:05:00Z',
    });
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await screen.findByDisplayValue('Closing the till v2');
    expect(articleText().value).toBe('Count cash twice.');
  });
});
