// @vitest-environment happy-dom
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import { TrainingSection } from './TrainingSection';

const state = vi.hoisted(() => ({ rows: [] as Record<string, unknown>[] }));

vi.mock('../../lib/profileData', () => ({
  useEmployeeRecords: () => ({
    data: { items: state.rows, total: state.rows.length },
    error: null,
    loading: false,
    reload: vi.fn(),
  }),
  useNames: () => ({ data: new Map() }),
}));

const done = (id: string, completed_at: string, expires_at: string) => ({
  id,
  course_id: 'c1',
  status: 'completed',
  completed_at,
  expires_at,
});

beforeEach(() => {
  state.rows = [done('old', '2020-01-10', '2021-01-10')];
});
afterEach(cleanup);

const lapsed = () => {
  render(
    <MemoryRouter>
      <TrainingSection employeeId="e1" />
    </MemoryRouter>,
  );
  return screen.getByText('Lapsed').closest('dl > *')?.textContent;
};

it('counts a completion that ran out', () => {
  expect(lapsed()).toMatch(/Lapsed\s*1/);
});

it('does not count one that was completed again', () => {
  state.rows.push(done('new', '2099-01-05', '2100-01-05'));
  expect(lapsed()).toMatch(/Lapsed\s*0/);
});
