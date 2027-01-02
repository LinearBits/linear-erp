/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const navMock = vi.hoisted(() => ({ navigate: vi.fn() }));
vi.mock('react-router-dom', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react-router-dom')>()),
  useNavigate: () => navMock.navigate,
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => false }));
vi.mock('@erp/hooks/useScreenPref', () => ({
  useViewMode: () => ['ranked', vi.fn()] as const,
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map([['c1', 'Ada Lovelace']]),
}));

import { TopMembersPanel } from './TopMembersPanel';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('TopMembersPanel', () => {
  it('trims whitespace-only tiers and omits profile links when customer_id is empty', () => {
    render(
      <MemoryRouter>
        <TopMembersPanel
          leaders={[
            { id: 'a1', customer_id: ' c1 ', tier: '   ', total_points: 50, total_earned: 50 },
            { id: 'a2', customer_id: '   ', tier: 'Gold', total_points: 10, total_earned: 10 },
          ]}
          state={{ loading: false, error: null, onRetry: vi.fn() }}
          pointValue={0}
          currency="USD"
        />
      </MemoryRouter>,
    );

    expect(screen.getByText(/No tier · earned 50/)).toBeTruthy();
    const links = screen.getAllByRole('link');
    expect(links.map((el) => el.getAttribute('href'))).toEqual([
      '/erp/loyalty/accounts',
      '/erp/customers/profile?id=c1',
    ]);
    expect(navMock.navigate).not.toHaveBeenCalled();
    fireEvent.click(links[0]!);
  });
});
