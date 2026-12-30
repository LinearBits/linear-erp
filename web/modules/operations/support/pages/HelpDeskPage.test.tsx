// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const createEntity = vi.fn();
const failing = new Set<string>();
let denied = new Set<string>();
let answers: Record<string, unknown> = {};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const name = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    const failed = [...failing].some((prefix) => key?.startsWith(prefix));
    return {
      data: key && !failed ? (name ? answers[name] : { items: [], total: 0 }) : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: null,
      reload: vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  createEntity: (...args: unknown[]) => createEntity(...args),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({
    data: { enabledModules: new Set(['tickets', 'support', 'knowledge']) },
  }),
  useErpCan: () => (permission: string) => !denied.has(permission),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import HelpDeskPage from './HelpDeskPage';

afterEach(() => {
  cleanup();
  failing.clear();
  answers = {};
  denied = new Set();
  createEntity.mockReset();
});

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function LinkToRefund() {
  const navigate = useNavigate();
  return (
    <button tabIndex={0} type="button" onClick={() => void navigate('/erp/support/help?q=refund')}>
      Search for refunds
    </button>
  );
}

function renderHelp(path = '/erp/support/help') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <HelpDeskPage />
      <Search />
      <LinkToRefund />
    </MemoryRouter>,
  );
}

describe('HelpDeskPage', () => {
  it('limits the source, expands results and adds the search without replacing a request draft', () => {
    renderHelp('/erp/support/help?q=gift%20card');
    fireEvent.change(screen.getByLabelText('Search source'), { target: { value: 'articles' } });
    fireEvent.change(screen.getByLabelText('Results per source'), { target: { value: '24' } });
    expect(screen.getAllByText('No matches for “gift card”')).toHaveLength(1);
    const subject = screen.getByLabelText(/Subject/);
    fireEvent.change(subject, { target: { value: 'Refund delay' } });
    fireEvent.click(screen.getByText('Ask the team instead'));
    expect(subject).toHaveProperty('value', 'Refund delay');
    const details = screen.getByRole('textbox', { name: 'Details' });
    fireEvent.change(details, { target: { value: 'At the register' } });
    fireEvent.click(screen.getByText('Add search to details'));
    expect(details).toHaveProperty('value', 'At the register\ngift card');
  });

  it('lists the latest articles with when each was updated', () => {
    answers['entity:SupportArticle:helpdesk:'] = {
      items: [
        {
          id: 'a1',
          name: 'Reset a till PIN',
          category: 'Tills',
          updated_at: '2026-11-02T09:00:00Z',
        },
      ],
      total: 1,
    };
    renderHelp();
    const link = screen.getByRole('link', { name: /Reset a till PIN/ });
    expect(link.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-02T09:00:00.000Z');
  });

  it('offers to clear a search that found nothing, keeping it in the URL', () => {
    renderHelp('/erp/support/help?q=gift%20card');
    expect(screen.getAllByText('No matches for “gift card”')).toHaveLength(2);
    const clears = screen.getAllByRole('button', { name: 'Clear search' });
    expect(clears).toHaveLength(3);
    fireEvent.click(clears[1]!);
    expect(screen.getByTestId('search').textContent).toBe('');
    expect(document.activeElement).toBe(
      screen.getByRole('searchbox', { name: 'What do you need help with?' }),
    );
  });

  it('keeps what is typed in the box and settles it into the URL', async () => {
    renderHelp();
    const box = screen.getByRole<HTMLInputElement>('searchbox', {
      name: 'What do you need help with?',
    });
    fireEvent.change(box, { target: { value: 'till pin' } });
    expect(box.value).toBe('till pin');
    expect(screen.getByTestId('search').textContent).toBe('');
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?q=till+pin'));
    expect(box.value).toBe('till pin');
  });

  it('follows the URL when a link changes the search', () => {
    renderHelp('/erp/support/help?q=gift%20card');
    const box = screen.getByRole<HTMLInputElement>('searchbox', {
      name: 'What do you need help with?',
    });
    expect(box.value).toBe('gift card');
    fireEvent.click(screen.getByRole('button', { name: 'Search for refunds' }));
    expect(box.value).toBe('refund');
    expect(screen.getAllByText('No matches for “refund”')).toHaveLength(2);
  });

  it('holds the tab open while a request is half written', () => {
    renderHelp();
    const held = () => {
      const leaving = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(leaving);
      return leaving.defaultPrevented;
    };
    expect(held()).toBe(false);
    fireEvent.change(screen.getByRole('textbox', { name: 'Details' }), {
      target: { value: 'The till froze' },
    });
    expect(held()).toBe(true);
  });

  it('puts what was searched in the subject when nothing written matches', () => {
    renderHelp('/erp/support/help?q=gift%20card');
    fireEvent.click(screen.getByRole('button', { name: 'Ask the team instead' }));
    const subject = screen.getByRole<HTMLInputElement>('textbox', { name: 'Subject' });
    expect(subject.value).toBe('gift card');
    expect(document.activeElement).toBe(subject);
  });

  it('shows a failed search as failed, not as nothing written', () => {
    failing.add('entity:Document:helpdesk:');
    renderHelp('/erp/support/help?q=gift%20card');
    expect(screen.getByRole('alert').textContent).toContain('Could not search knowledge base');
    expect(screen.queryByText(/Nothing written matches/)).toBeNull();
    expect(screen.queryByRole('button', { name: 'Ask the team instead' })).toBeNull();
  });

  it('puts a subject that is too short on its field and focuses it', () => {
    renderHelp();
    const subject = screen.getByRole('textbox', { name: 'Subject' });
    fireEvent.change(subject, { target: { value: 'hi' } });
    fireEvent.click(screen.getByRole('button', { name: 'Send request' }));
    expect(subject.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(subject);
    expect(createEntity).not.toHaveBeenCalled();
  });

  it('opens a new ticket as its conversation, and offers no link to a list the requester cannot read', async () => {
    createEntity.mockResolvedValue({ id: 't 1', ticket_number: 'TKT-000042' });
    renderHelp();
    const send = async () => {
      fireEvent.change(screen.getByRole('textbox', { name: 'Subject' }), {
        target: { value: 'The till froze' },
      });
      fireEvent.click(screen.getByRole('button', { name: 'Send request' }));
      await screen.findByText('TKT-000042 is open');
    };
    await send();
    expect(screen.getByRole('link', { name: 'Open it' }).getAttribute('href')).toBe(
      '/erp/support/ticket?id=t%201',
    );
    cleanup();
    denied = new Set(['tickets:view']);
    renderHelp();
    await send();
    expect(screen.queryByRole('link', { name: 'Open it' })).toBeNull();
  });
});
