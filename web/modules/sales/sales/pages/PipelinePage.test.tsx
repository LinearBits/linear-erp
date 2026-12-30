/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import PipelinePage from './PipelinePage';

const mocks = vi.hoisted(() => ({
  reload: vi.fn(),
  board: { data: undefined as unknown, error: null as string | null },
  extra: { data: undefined as unknown, error: null as string | null },
  metricsError: null as string | null,
  metricsLoaded: true,
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key?.endsWith(':metrics')
      ? {
          data: mocks.metricsLoaded
            ? { total: 3, positive: 1, pending: 2, amount: 900, currencies: [] }
            : undefined,
          error: mocks.metricsError,
          loading: false,
          reload: vi.fn(),
        }
      : {
          ...(key?.endsWith(':sent:2') ? mocks.extra : mocks.board),
          loading: false,
          reload: mocks.reload,
        },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderPage(entry = '/erp/sales/pipeline') {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <PipelinePage />
      <Search />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  mocks.board.data = undefined;
  mocks.board.error = null;
  mocks.extra.data = undefined;
  mocks.extra.error = null;
  mocks.metricsError = null;
  mocks.metricsLoaded = true;
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('PipelinePage', () => {
  it('keeps a server search in the URL and offers to clear an empty search', async () => {
    mocks.board.data = [];
    renderPage();
    fireEvent.change(screen.getByLabelText('Find by number or customer'), {
      target: { value: 'Acme' },
    });
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?q=Acme'));
    expect(within(screen.getByRole('main')).getByText('No matching quotations')).toBeTruthy();
    fireEvent.click(screen.getAllByRole('button', { name: 'Clear search' }).at(-1)!);
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe(''));
  });

  it('returns to the available page after the last card of a stage page moves', () => {
    const page = () => (
      <MemoryRouter>
        <PipelinePage />
      </MemoryRouter>
    );
    const first = {
      stage: 'sent',
      items: [{ id: 'q-1', status: 'sent', quotation_number: 'Q-1' }],
      total: 31,
    };
    mocks.board.data = [first];
    mocks.extra.data = {
      stage: 'sent',
      items: [{ id: 'q-31', status: 'sent', quotation_number: 'Q-31' }],
      total: 31,
    };
    const { rerender } = render(page());
    fireEvent.click(screen.getByRole('button', { name: 'Next Sent' }));
    expect(screen.getByText('Q-31')).toBeTruthy();
    mocks.extra.data = { stage: 'sent', items: [], total: 30 };
    rerender(page());
    expect(screen.queryByText('Q-31')).toBeNull();
    expect(screen.getByText('Q-1')).toBeTruthy();
    mocks.board.data = [{ ...first, total: 30 }];
    rerender(page());
    expect(screen.queryByRole('group', { name: 'Stage pages' })).toBeNull();
  });

  it('pages a busy stage and filters the visible cards by deadline', () => {
    mocks.board.data = [
      { stage: 'sent', items: [{ id: 'q-1', quotation_number: 'Q-1', status: 'sent' }], total: 31 },
      {
        stage: 'accepted',
        items: [{ id: 'q-2', quotation_number: 'Q-2', status: 'accepted' }],
        total: 1,
      },
    ];
    mocks.extra.data = {
      stage: 'sent',
      items: [{ id: 'q-31', quotation_number: 'Q-31', status: 'sent', valid_until: '2000-01-01' }],
      total: 31,
    };
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Next Sent' }));
    expect(screen.getByText('Q-31')).toBeTruthy();
    expect(screen.getByText('Q-2')).toBeTruthy();
    expect(screen.queryByText('Q-1')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Overdue · 1' }));
    expect(screen.queryByText('Q-2')).toBeNull();
    expect(screen.getByText('Q-31')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Previous Sent' }));
    expect(screen.getByText('No matching deadlines')).toBeTruthy();
  });

  it('shows the failure card instead of an empty board when the board does not load', () => {
    mocks.board.error = 'Server unavailable';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the pipeline.');
    expect(alert.textContent).toContain('Server unavailable');
    expect(screen.queryByRole('list', { name: 'Quotations by stage' })).toBeNull();
    expect(screen.queryByText('Write your first quotation')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalledOnce();
  });

  it('says the open stages are empty, not that there are no quotations, when only closed ones hold cards', () => {
    mocks.board.data = [
      { stage: 'sent', items: [], total: 0 },
      { stage: 'rejected', items: [{ id: 'q-9', status: 'rejected' }], total: 1 },
    ];
    renderPage();
    expect(screen.queryByText('Write your first quotation')).toBeNull();
    expect(screen.getByText('No open quotations')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all stages' }));
    expect(screen.getByTestId('search').textContent).toBe('?closed=1');
    expect(screen.getByRole('link', { name: /^Draft, No customer/ })).toBeTruthy();
  });

  it('invites a first document when no stage holds anything', () => {
    mocks.board.data = [{ stage: 'sent', items: [], total: 0 }];
    renderPage();
    expect(screen.getByText('Write your first quotation')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Show all stages' })).toBeNull();
  });

  it('keeps the board in the URL', () => {
    mocks.board.data = [];
    renderPage('/erp/sales/pipeline?board=orders');
    expect(screen.getByRole('button', { name: 'Sales orders' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Quotations' }));
    expect(screen.getByTestId('search').textContent).toBe('');
  });

  it('keeps the board it already has when a refresh fails, with a quiet retry row', () => {
    mocks.board.data = [
      { stage: 'sent', items: [{ id: 'q-1', quotation_number: 'Q-1', status: 'sent' }], total: 1 },
    ];
    mocks.board.error = 'Server unavailable';
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen.getByText(/^Could not load the pipeline\./).closest('[role="status"]');
    expect(notice?.textContent).toContain('Server unavailable');
    expect(screen.getByRole('list', { name: 'Quotations by stage' })).toBeTruthy();
    fireEvent.click(within(notice as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalledOnce();
  });

  it('says quietly when the figures did not load, without taking focus from the board', () => {
    mocks.board.data = [{ stage: 'sent', items: [], total: 0 }];
    mocks.metricsError = 'Timed out';
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen.getByText(/^Could not load the figures\./).closest('[role="status"]');
    expect(notice?.textContent).toContain('Timed out');
    expect(screen.getByLabelText('Quotation figures').textContent).toContain('Quotations');
  });

  it('alerts when the figures fail before any loaded, with no strip or placeholder', () => {
    mocks.board.data = [{ stage: 'sent', items: [], total: 0 }];
    mocks.metricsLoaded = false;
    mocks.metricsError = 'Timed out';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the figures. Timed out');
    expect(screen.queryByLabelText('Quotation figures')).toBeNull();
    expect(screen.queryByLabelText('Loading figures')).toBeNull();
  });

  it('confirms a cancel with a distinct way to keep the quotation, and a conversion as a primary step', () => {
    mocks.board.data = [
      { stage: 'sent', items: [{ id: 'q-1', quotation_number: 'Q-1', status: 'sent' }], total: 1 },
      {
        stage: 'accepted',
        items: [{ id: 'q-2', quotation_number: 'Q-2', status: 'accepted' }],
        total: 1,
      },
    ];
    renderPage('/erp/sales/pipeline?closed=1');
    const [sentMove, acceptedMove] = screen.getAllByRole('combobox', {
      name: 'Move to another stage',
    });
    fireEvent.change(sentMove!, { target: { value: 'cancelled' } });
    fireEvent.click(within(sentMove!.closest('li')!).getByRole('button', { name: 'Move' }));
    let ask = screen.getByRole('alertdialog', { name: 'Cancel this quotation?' });
    expect(within(ask).getByRole('button', { name: 'Cancel' }).className).toContain(
      'shared-btn--danger',
    );
    fireEvent.click(within(ask).getByRole('button', { name: 'Keep quotation' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();

    fireEvent.change(acceptedMove!, { target: { value: 'converted' } });
    fireEvent.click(within(acceptedMove!.closest('li')!).getByRole('button', { name: 'Move' }));
    ask = screen.getByRole('alertdialog', { name: 'Convert this quotation to order?' });
    expect(within(ask).getByRole('button', { name: 'Convert to order' }).className).toContain(
      'shared-btn--primary',
    );
    expect(within(ask).getByRole('button', { name: 'Cancel' })).toBeTruthy();
  });
});
