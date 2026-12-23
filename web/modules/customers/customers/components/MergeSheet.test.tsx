/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  reads: new Map<string, unknown>(),
  keys: [] as (string | null)[],
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    mocks.keys.push(key);
    return {
      data: key ? mocks.reads.get(key) : undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'EGP' }));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ onChange, label }: { onChange: (id: string) => void; label: string }) => (
    <input aria-label={label} onChange={(e) => onChange(e.target.value)} />
  ),
}));

import { DOUBLES_KEY, previewKey } from '../lib/merge';
import { DoublesSheet } from './DoublesSheet';
import { MergeSheet } from './MergeSheet';

const ana = { id: 'c1', full_name: 'Ana Petrova', phone: '+20 100', store_credit_balance: 5 };
const twin = { id: 'c2', full_name: 'ANA PETROVA', email: 'ana@home.example' };
const plan = {
  keep: ana,
  joined: twin,
  records: [
    { label: 'Invoices', count: 2 },
    { label: 'Sales', count: 1 },
  ],
  takes_over: ['email', 'billing_address', 'billing_city'],
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.reads.clear();
  mocks.keys = [];
});

const merge = () => screen.getByRole<HTMLButtonElement>('button', { name: 'Merge' });

describe('Merge two customers', () => {
  it('says what moves before it merges, and keeps the card that was chosen', async () => {
    mocks.reads.set(previewKey('c1', 'c2'), plan);
    mocks.reads.set(previewKey('c2', 'c1'), { ...plan, keep: twin, joined: ana });
    mocks.call.mockResolvedValue({});
    const onMerged = vi.fn();
    render(<MergeSheet first="c1" onClose={vi.fn()} onMerged={onMerged} />);
    expect(merge().disabled).toBe(true);
    fireEvent.change(screen.getByLabelText('The other customer'), { target: { value: 'c2' } });
    expect(screen.getByText('Ana Petrova also gets: invoices (2) and sales (1).')).toBeTruthy();
    expect(
      screen.getByText('Missing details are filled in: email address and billing address.'),
    ).toBeTruthy();

    fireEvent.click(screen.getByRole('radio', { name: /ANA PETROVA/ }));
    expect(mocks.keys.at(-1)).toBe(previewKey('c2', 'c1'));
    await act(async () => fireEvent.click(merge()));
    expect(mocks.call).toHaveBeenCalledWith('mergeCustomers', { keep_id: 'c2', join_id: 'c1' });
    expect(onMerged).toHaveBeenCalledWith('c2');
  });

  it('says why two cards cannot be merged and does not offer it', () => {
    mocks.reads.set(previewKey('c1', 'c2'), {
      ...plan,
      records: null,
      takes_over: [],
      blocked: 'Both customers can sign in to the customer portal.',
    });
    render(<MergeSheet first="c1" second="c2" onClose={vi.fn()} onMerged={vi.fn()} />);
    expect(screen.getByText('Both customers can sign in to the customer portal.')).toBeTruthy();
    expect(merge().disabled).toBe(true);
  });

  it('shows why the server refused and lets the person try again', async () => {
    mocks.reads.set(previewKey('c1', 'c2'), plan);
    mocks.call.mockRejectedValue(new Error('Restore them first.'));
    render(<MergeSheet first="c1" second="c2" onClose={vi.fn()} onMerged={vi.fn()} />);
    await act(async () => fireEvent.click(merge()));
    expect(screen.getByText('Restore them first.')).toBeTruthy();
    expect(merge().disabled).toBe(false);
  });
});

describe('Customers added twice', () => {
  it('lists each group with what it shares and opens the pair', () => {
    mocks.reads.set(DOUBLES_KEY, [{ by: ['email', 'full_name'], customers: [ana, twin] }]);
    mocks.reads.set(previewKey('c1', 'c2'), plan);
    render(<DoublesSheet onClose={vi.fn()} />);
    expect(screen.getByText('Same email address and name')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Merge ANA PETROVA with Ana Petrova' }));
    expect(screen.getByText('Which card do you keep?')).toBeTruthy();
  });

  it('says so when nobody is on two cards', () => {
    mocks.reads.set(DOUBLES_KEY, []);
    render(<DoublesSheet onClose={vi.fn()} />);
    expect(screen.getByText('Nobody is on two cards')).toBeTruthy();
  });
});
