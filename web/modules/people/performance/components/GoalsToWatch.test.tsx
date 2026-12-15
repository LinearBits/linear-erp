// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { goalsToWatch, summarizeGoals, type Goal } from '../lib/performanceHub';
import { GoalsToWatch } from './GoalsToWatch';

const TODAY = '2026-11-28';

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

const goals: Goal[] = Array.from({ length: 10 }, (_, i) => ({
  id: `g${i}`,
  employeeId: 'e1',
  name: `Goal ${String(i).padStart(2, '0')}`,
  metric: '',
  target: null,
  due: `2026-12-${String(i + 10).padStart(2, '0')}`,
  created: '2026-01-01',
  status: 'active',
}));

function Harness() {
  const [showAll, setShowAll] = useState(false);
  return (
    <MemoryRouter>
      <GoalsToWatch
        loaded
        failed={false}
        error={null}
        onRetry={() => undefined}
        summary={summarizeGoals(goals, TODAY)}
        watch={goalsToWatch(goals, TODAY, showAll ? Infinity : undefined)}
        nameOf={() => 'Ana'}
        canCreate={false}
        showAll={showAll}
        onShowAll={setShowAll}
      />
    </MemoryRouter>
  );
}

describe('GoalsToWatch', () => {
  it('lists every active goal on "Show all" and hands focus to the first one it adds', () => {
    render(<Harness />);
    expect(screen.getByText(/Showing 8 of 10 active goals\./)).toBeTruthy();
    const showAll = screen.getByRole('button', { name: 'Show all' });
    expect(showAll.getAttribute('data-print')).toBe('hide');
    showAll.focus();
    fireEvent.click(showAll);
    expect(screen.queryByRole('button', { name: 'Show all' })).toBeNull();
    expect(screen.getAllByRole('link', { name: /Goal \d\d/ })).toHaveLength(10);
    expect(document.activeElement?.textContent).toContain('Goal 08');
  });

  it('announces how many goals the "All active" switch lists', async () => {
    render(<Harness />);
    const allActive = screen.getByRole('switch', { name: 'All active' });
    fireEvent.click(allActive);
    expect(screen.getAllByRole('link', { name: /Goal \d\d/ })).toHaveLength(10);
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toBe(
        '10 active goals',
      ),
    );
    fireEvent.click(allActive);
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toBe(
        'Showing 8 of 10 active goals',
      ),
    );
  });
});
