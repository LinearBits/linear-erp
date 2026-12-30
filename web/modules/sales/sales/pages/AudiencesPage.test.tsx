/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import AudiencesPage from './AudiencesPage';
import { listEntities } from '@erp-platform/api/client';
import { loadGroups } from '../lib/audiencesLoad';

const groups = {
  groups: [{ id: 'g1', name: 'Wholesale', discount_percentage: 10, is_active: false }],
  members: [3],
  customers: 12,
};
const segments: { items: Record<string, unknown>[]; total: number } = {
  items: [{ id: 's1', name: 'Lapsed', code: 'LAP', customer_count: 4, status: 'inactive' }],
  total: 1,
};

const access = { segmentsRefused: false };

vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) =>
    access.segmentsRefused && key?.startsWith('entity:CustomerSegment:')
      ? {
          data: undefined,
          error: 'Forbidden',
          errorStatus: 403,
          loading: false,
          reload: vi.fn(),
          updatedAt: null,
        }
      : {
          data: key?.startsWith('entity:CustomerGroup:') ? groups : segments,
          error: null,
          errorStatus: null,
          loading: false,
          reload: vi.fn(),
          updatedAt: Date.now(),
        },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRoleView', () => ({ useCustomFields: () => [] }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      <header>{actions}</header>
      {children}
    </main>
  ),
}));

function Location() {
  const { pathname, search } = useLocation();
  return <output data-testid="location">{`${pathname}${search}`}</output>;
}

function renderPage() {
  render(
    <MemoryRouter initialEntries={['/erp/sales/audiences']}>
      <AudiencesPage />
      <Location />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  access.segmentsRefused = false;
  groups.members = [3];
  segments.items.splice(1);
  vi.clearAllMocks();
});

describe('AudiencesPage', () => {
  it('loads all group pages and uses the server grouping for unassigned customers', async () => {
    const response = { page: 1, size: 1, total: 2, hasMore: false };
    vi.mocked(listEntities).mockImplementation(async (entity, params) => {
      if (entity === 'Customer') {
        return { ...response, items: [], total: 9, groupCounts: { g1: 3, g2: 4, Ungrouped: 2 } };
      }
      return { ...response, items: [{ id: params?.page === 1 ? 'g1' : 'g2' }] };
    });
    const result = await loadGroups(new AbortController().signal);
    expect(result).toMatchObject({ members: [3, 4], outside: 2, customers: 9 });
    expect(listEntities).toHaveBeenCalledTimes(3);
  });

  it('does not count unknown group members as customers in none', () => {
    groups.members = [-1];
    renderPage();
    expect(screen.getByText('Some member counts are unavailable')).toBeTruthy();
    expect(screen.queryByText('12 in none')).toBeNull();
  });

  it('shares the search and segment sort across views and finds empty or troubled audiences', () => {
    segments.items.push({
      id: 's2',
      name: 'Active',
      customer_count: 0,
      refresh_problem: 'Bad rule',
    });
    renderPage();
    const filter = screen.getByLabelText('Audience filter');
    fireEvent.change(screen.getByLabelText('Sort segments'), { target: { value: 'name' } });
    const cards = screen.getByRole('list', { name: 'Customer segments' });
    expect(cards.firstElementChild?.textContent).toContain('Active');
    fireEvent.change(filter, { target: { value: 'empty' } });
    expect(screen.queryByText('Lapsed')).toBeNull();
    fireEvent.change(filter, { target: { value: 'problems' } });
    expect(screen.getByText('Bad rule')).toBeTruthy();
    fireEvent.change(filter, { target: { value: 'all' } });
    fireEvent.change(screen.getByLabelText('Find groups or segments'), {
      target: { value: 'LAP' },
    });
    expect(screen.queryByText('Wholesale')).toBeNull();
    expect(screen.getByText('Lapsed')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    expect(screen.getByRole('table', { name: 'Customer segments' }).textContent).toContain(
      'Lapsed',
    );
    expect(screen.queryByText('Active')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
  });

  it('shows groups and segments, one primary create action, and when they were read', () => {
    renderPage();
    expect(screen.getByRole('list', { name: 'Customer groups' }).textContent).toContain(
      'Wholesale',
    );
    expect(screen.getByRole('list', { name: 'Customer segments' }).textContent).toContain('Lapsed');
    expect(screen.getByRole('link', { name: 'New group' }).getAttribute('aria-keyshortcuts')).toBe(
      'n',
    );
    expect(
      screen.getByRole('link', { name: 'New segment' }).hasAttribute('aria-keyshortcuts'),
    ).toBe(false);
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('still says when the groups were read while the server refuses the segments', () => {
    access.segmentsRefused = true;
    renderPage();
    expect(screen.getByRole('alert').textContent).toContain('Could not load segments. Forbidden');
    expect(screen.getByRole('list', { name: 'Customer groups' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('says the inactive filter hides everything, with a way back, instead of claiming there is none', () => {
    renderPage();
    fireEvent.click(screen.getByRole('switch', { name: 'Show inactive' }));
    expect(screen.queryByText('No customer groups')).toBeNull();
    expect(screen.queryByText('No segments')).toBeNull();
    expect(screen.getByText('No active customer groups')).toBeTruthy();
    expect(screen.getByText('No active segments')).toBeTruthy();
    const ways = screen.getAllByRole('button', { name: 'Show inactive' });
    expect(ways).toHaveLength(2);
    fireEvent.click(ways[0]!);
    expect(screen.getByRole('list', { name: 'Customer groups' })).toBeTruthy();
  });

  it('keeps the segment table order in the URL', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    const table = screen.getByRole('table', { name: 'Customer segments' });
    fireEvent.click(within(table).getByRole('button', { name: /^Segment/ }));
    expect(screen.getByTestId('location').textContent).toBe('/erp/sales/audiences?sort=name');
  });
});
