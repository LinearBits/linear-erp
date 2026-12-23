/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import AudiencesPage from './AudiencesPage';

const groups = {
  groups: [{ id: 'g1', name: 'Wholesale', discount_percentage: 10, is_active: false }],
  members: [3],
  customers: 12,
};
const segments = {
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
});

describe('AudiencesPage', () => {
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
