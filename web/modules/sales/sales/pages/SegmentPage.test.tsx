/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  create: vi.fn(),
  row: {} as Record<string, unknown>,
  status: null as number | null,
  denied: new Set<string>(),
  memberCount: 1,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  createEntity: mocks.create,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: !key
      ? undefined
      : key.startsWith('entity:CustomerSegment')
        ? mocks.status
          ? undefined
          : mocks.row
        : key.startsWith('entity:CustomerGroup')
          ? [{ value: 'g1', label: 'Trade' }]
          : key.startsWith('customers:segment-members')
            ? {
                total: mocks.memberCount,
                members: [
                  {
                    customer: { id: 'c1', full_name: 'Amal' },
                    orders: 2,
                    spent: 400,
                    last_purchase_on: '2026-12-01',
                  },
                ],
              }
            : { cities: ['Cairo', 'Giza'], tags: [] },
    error: mocks.status ? 'refused' : null,
    errorStatus: mocks.status,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRoleView', () => ({
  useCustomFields: () => [{ key: 'custom_fields.floor', label: 'Floor', type: 'number' }],
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    title: string;
    actions?: ReactNode;
    children: ReactNode;
  }) => (
    <main>
      <h1>{title}</h1>
      {actions}
      {children}
    </main>
  ),
}));

import SegmentPage from './SegmentPage';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.row = {};
  mocks.status = null;
  mocks.denied.clear();
  mocks.memberCount = 1;
});

const show = (row: Record<string, unknown> = {}) => {
  mocks.row = { id: 's1', name: 'Loyal', status: 'active', rules: [], rules_match: 'all', ...row };
  return render(
    <MemoryRouter initialEntries={['/erp/sales/segment?id=s1']}>
      <SegmentPage />
    </MemoryRouter>,
  );
};
const press = (name: string) =>
  act(async () => fireEvent.click(screen.getByRole('button', { name })));

describe('A customer segment', () => {
  it('returns from an out-of-range member page after a membership refresh', () => {
    mocks.memberCount = 26;
    const page = () => (
      <MemoryRouter initialEntries={['/erp/sales/segment?id=s1']}>
        <SegmentPage />
      </MemoryRouter>
    );
    const { rerender } = show({ rules: [{ field: 'group', op: 'in', value: ['g1'] }] });
    fireEvent.click(screen.getByRole('button', { name: /next/i }));
    mocks.memberCount = 1;
    rerender(page());
    expect(screen.getByText('Amal')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /next/i })).toBeNull();
    mocks.memberCount = 26;
    rerender(page());
    expect(screen.getByRole<HTMLButtonElement>('button', { name: /previous/i }).disabled).toBe(
      true,
    );
  });
  it('duplicates a rule independently and undoes removal at the original position', async () => {
    show({ rules: [{ field: 'spent', op: 'at_least', value: 150 }] });
    await press('Duplicate rule 1');
    fireEvent.change(screen.getByLabelText('Rule 2: amount in USD'), { target: { value: '250' } });
    await press('Remove rule 1');
    expect(screen.getByLabelText<HTMLInputElement>('Rule 1: amount in USD').value).toBe('250');
    await press('Undo remove');
    expect(screen.getByLabelText<HTMLInputElement>('Rule 1: amount in USD').value).toBe('150');
    expect(screen.getByLabelText<HTMLInputElement>('Rule 2: amount in USD').value).toBe('250');
  });

  it('keeps the matching mode stable while counting and shows the change from saved membership', async () => {
    let resolvePreview: (figures: {
      customers: number;
      avg_spent: number;
      avg_orders: number;
    }) => void = () => {};
    mocks.call.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolvePreview = resolve;
        }),
    );
    show({
      customer_count: 5,
      rules: [
        { field: 'spent', op: 'at_least', value: 150 },
        { field: 'orders', op: 'at_least', value: 3 },
      ],
    });
    await press('Count them');
    await press('Any of these');
    expect(screen.getByRole('button', { name: 'All of these' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
    await act(async () => resolvePreview({ customers: 3, avg_spent: 150, avg_orders: 3 }));
    expect(screen.getByText('2 fewer than the saved segment')).toBeTruthy();
    await press('Any of these');
    expect(screen.queryByText('2 fewer than the saved segment')).toBeNull();
  });

  it('is given rules, counted and saved', async () => {
    mocks.call.mockResolvedValue({ customers: 3, avg_spent: 650, avg_orders: 2 });
    show();
    await press('Add a rule');
    await press('Count them');
    expect(screen.getByText('Enter a number of 0 or more.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText('Rule 1: amount in USD'), { target: { value: '500' } });
    fireEvent.change(screen.getByLabelText('Rule 1: days'), { target: { value: '90' } });
    await press('Add a rule');
    fireEvent.change(screen.getByLabelText('Rule 2: about'), { target: { value: 'city' } });
    const add = screen.getByLabelText('Add to rule 2');
    fireEvent.change(add, { target: { value: 'cairo' } });
    fireEvent.keyDown(add, { key: 'Enter' });
    await press('Any of these');
    await press('Count them');
    expect(screen.getByText(/3 customers, who spent \$650\.00 on average/)).toBeTruthy();
    await press('Save rules');
    expect(mocks.call).toHaveBeenLastCalledWith('setSegmentRules', {
      segment_id: 's1',
      match: 'any',
      rules: [
        { field: 'spent', op: 'at_least', value: 500, days: 90 },
        { field: 'city', op: 'in', value: ['Cairo'] },
      ],
    });
  });

  it('puts what the server refuses on the rule it is about', async () => {
    show({
      rules: [
        { field: 'orders', op: 'at_least', value: 2 },
        { field: 'custom_fields.floor', op: 'is', value: '1' },
      ],
    });
    mocks.call.mockRejectedValue(
      Object.assign(new Error('Floor needs a number'), { details: { field: 'rules.1' } }),
    );
    fireEvent.change(screen.getByLabelText('Rule 2: value'), { target: { value: 'x' } });
    await press('Save rules');
    const second = within(screen.getByRole('list', { name: 'Rules' })).getAllByRole('listitem')[1]!;
    expect(within(second).getByRole('alert').textContent).toBe('Floor needs a number');
  });

  it('lists who is in it and warns when the rules stopped working', async () => {
    show({
      rules: [{ field: 'group', op: 'in', value: ['g1'] }],
      refresh_problem: 'There is no such field.',
      customer_count: 1,
    });
    expect(screen.getByText(/There is no such field\. The members are/)).toBeTruthy();
    expect(screen.getByText('Amal')).toBeTruthy();
    expect(screen.getByText('Dec 1, 2026')).toBeTruthy();
    mocks.call.mockResolvedValue({ customers: 1, avg_spent: 0, avg_orders: 0 });
    await press('Work out now');
    expect(mocks.call).toHaveBeenCalledWith('refreshSegment', { segment_id: 's1' });
  });

  it('starts a mail to the people in it', async () => {
    mocks.create.mockResolvedValue({ id: 'm1' });
    show({ rules: [{ field: 'last_purchase', op: 'never' }] });
    await press('Write to them');
    expect(mocks.create).toHaveBeenCalledWith(
      'CustomerCampaign',
      {
        name: 'To Loyal',
        segment_id: 's1',
      },
      expect.any(String),
    );
  });

  it('reads as words to who may not change it', () => {
    mocks.denied.add('customer_segments:edit');
    show({ rules: [{ field: 'group', op: 'in', value: ['g1'] }] });
    expect(screen.getByText('In Trade')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Add a rule' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Work out now' })).toBeNull();
  });

  it('says when there is no such segment', () => {
    mocks.status = 404;
    show();
    expect(screen.getByText('This segment was not found')).toBeTruthy();
  });

  it('supports filtering by customer birthday month or upcoming days', async () => {
    mocks.call.mockResolvedValue({ customers: 4, avg_spent: 100, avg_orders: 1 });
    show();
    await press('Add a rule');
    fireEvent.change(screen.getByLabelText('Rule 1: about'), { target: { value: 'birthday' } });
    await press('Save rules');
    expect(mocks.call).toHaveBeenLastCalledWith('setSegmentRules', {
      segment_id: 's1',
      match: 'all',
      rules: [{ field: 'birthday', op: 'this_month' }],
    });
    fireEvent.change(screen.getByLabelText('Rule 1: asks'), { target: { value: 'within' } });
    fireEvent.change(screen.getByLabelText('Rule 1: days'), { target: { value: '14' } });
    await press('Save rules');
    expect(mocks.call).toHaveBeenLastCalledWith('setSegmentRules', {
      segment_id: 's1',
      match: 'all',
      rules: [{ field: 'birthday', op: 'within', days: 14 }],
    });
  });
});
