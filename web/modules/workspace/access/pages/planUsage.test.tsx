/**
 * @vitest-environment happy-dom
 */
import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ data: undefined as unknown, error: null as string | null }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: mocks.data,
    loading: false,
    error: mocks.error,
    errorStatus: null,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));

import type { Plan } from '../lib/workspace';
import { PlanUsage } from '../components/PlanUsage';
import { PlanCards } from './BillingSections';

const plan: Plan = {
  code: 'shop',
  name: 'Corner shop',
  description: '',
  currency: 'usd',
  monthlyCents: 900,
  yearlyCents: 0,
  modules: ['pos'],
  order: 1,
  limits: { people: 5, companies: 1, tills: null },
};

beforeEach(() => {
  mocks.data = undefined;
  mocks.error = null;
});

describe('what a plan covers', () => {
  it('shows what is used of each limit, and says that more than the plan stays', () => {
    mocks.data = {
      plan: 'Corner shop',
      people: { used: 7, limit: 5 },
      companies: { used: 1, limit: 1 },
      tills: { used: 2, limit: null },
    };
    render(<PlanUsage />);
    const row = screen.getByLabelText('What the Corner shop plan covers').textContent;
    expect(row).toContain('7 of 5');
    expect(row).toContain('More than the plan covers. What you have stays.');
    expect(row).toContain('1 of 1');
    expect(row).toContain('All taken');
    expect(row).toContain('No limit');
  });

  it('counts a workspace on no plan, and leaves out tills it cannot have', () => {
    mocks.data = {
      plan: '',
      people: { used: 2, limit: null },
      companies: { used: 1, limit: null },
    };
    render(<PlanUsage />);
    expect(screen.getByLabelText('People, companies and tills').textContent).not.toContain(
      'Tills in use',
    );
  });

  it('says so when the counts cannot be read', () => {
    mocks.error = 'No answer';
    render(<PlanUsage />);
    expect(screen.getByText('Plan use could not load')).toBeTruthy();
  });

  it('names the limits of each plan on offer', () => {
    render(
      <PlanCards
        plans={[
          plan,
          { ...plan, code: 'free', limits: { people: null, companies: null, tills: null } },
        ]}
        currentCode={undefined}
      />,
    );
    expect(screen.getAllByText(/^Up to/).map((line) => line.textContent)).toEqual([
      'Up to 5 people · 1 company',
    ]);
  });
});
