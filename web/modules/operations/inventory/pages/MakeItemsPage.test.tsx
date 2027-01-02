/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({ call: vi.fn(), list: vi.fn(), denied: new Set<string>() }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: api.call,
  listEntities: api.list,
  fetchEntitiesById: vi.fn(async () => []),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ data: null }),
  useErpCan: () => (permission: string) => !api.denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import MakeItemsPage from './MakeItemsPage';

const set = {
  product_id: 'set',
  variant_id: '',
  name: 'Gift set',
  unit_of_measure: '',
  on_hand: 1,
  can_make: 5,
  limited_by: 'Tea',
  problem: '',
};
const tea = {
  product_id: 'tea',
  variant_id: '',
  name: 'Tea',
  per_unit: 2,
  on_hand: 10,
  tracks_serials: false,
  tracks_batches: false,
  unit_cost: 3,
};
const madeOnce = {
  id: 'm1',
  number: 'MAKE-000001',
  product_id: 'set',
  variant_id: '',
  name: 'Gift set',
  warehouse_id: 'w1',
  warehouse_name: 'Shop',
  quantity: 2,
  status: 'made',
  unit_cost: 6,
  total_cost: 12,
  serial_numbers: [],
  batch_number: '',
  expiry_date: '',
  notes: 'for the weekend',
  made_at: '2026-12-20T10:00:00Z',
  undone_at: null,
  undo_reason: '',
  parts: [
    {
      product_id: 'tea',
      variant_id: '',
      name: 'Tea',
      quantity: 4,
      unit_cost: 3,
      serial_numbers: [],
      batches: [{ batch_number: 'T1', quantity: 4 }],
    },
  ],
};
let answers: Record<string, unknown>;
const sent = (name: string) =>
  api.call.mock.calls.filter(([called]) => called === name).map(([, body]) => body);

beforeEach(() => {
  invalidateErpResources('entity:StockLevel:');
  api.denied.clear();
  answers = {
    listMakeableItems: { items: [set], more: false },
    listMadeItems: { items: [madeOnce], total: 1 },
    previewMakeItems: {
      name: 'Gift set',
      unit_of_measure: '',
      tracks_serials: false,
      tracks_batches: false,
      can_make: 5,
      parts: [tea],
    },
    makeItems: { ...madeOnce, quantity: 3 },
    undoMadeItems: { ...madeOnce, status: 'undone' },
  };
  api.call.mockReset().mockImplementation(async (name: string) => {
    const answer = answers[name];
    if (answer instanceof Error) throw answer;
    return answer;
  });
  api.list.mockReset().mockResolvedValue({ items: [], total: 0 });
});
afterEach(cleanup);

const open = (path = '/make?warehouse=w1') =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <MakeItemsPage />
    </MemoryRouter>,
  );

describe('making items', () => {
  it('waits for a warehouse', () => {
    open('/make');
    expect(screen.getByText('Choose the warehouse the parts are in.')).toBeTruthy();
    expect(api.call).not.toHaveBeenCalled();
  });

  it('filters ready items and searches production history independently', async () => {
    answers['listMakeableItems'] = {
      items: [set, { ...set, product_id: 'box', name: 'Box', can_make: 0 }],
      more: false,
    };
    open();
    await screen.findByText('Box');
    fireEvent.click(screen.getByRole('switch', { name: 'Ready to make only' }));
    expect(screen.queryByText('Box')).toBeNull();
    const search = screen.getByRole('searchbox', {
      name: 'Search this page of production history',
    });
    fireEvent.change(search, { target: { value: 'missing' } });
    expect(screen.getByText('No match on this page')).toBeTruthy();
    fireEvent.change(search, { target: { value: '000001' } });
    expect(screen.getByText('MAKE-000001')).toBeTruthy();
  });

  it('fills the maximum from a fresh plan without posting', async () => {
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'Make Gift set' }));
    const sheet = await screen.findByRole('dialog');
    fireEvent.click(await within(sheet).findByRole('button', { name: 'Use maximum (5)' }));
    expect(within(sheet).getByLabelText(/How many to make/)).toHaveProperty('value', '5');
    expect(sent('makeItems')).toEqual([]);
  });

  it('shows what the quantity takes and sends it once', async () => {
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'Make Gift set' }));
    const sheet = await screen.findByRole('dialog');
    const quantity = await within(sheet).findByLabelText(/How many to make/);
    fireEvent.change(quantity, { target: { value: '6' } });
    expect(within(sheet).getByText('2 more needed')).toBeTruthy();
    fireEvent.click(within(sheet).getByRole('button', { name: 'Make' }));
    expect(await within(sheet).findByText('Not enough Tea: 2 more needed.')).toBeTruthy();
    expect(sent('makeItems')).toEqual([]);

    fireEvent.change(quantity, { target: { value: '3' } });
    expect(within(sheet).getByText(/comes into stock at \$6\.00, \$18\.00 in all/)).toBeTruthy();
    answers['makeItems'] = new Error('The till sold the last of it.');
    fireEvent.click(within(sheet).getByRole('button', { name: 'Make' }));
    expect(await within(sheet).findByText('The till sold the last of it.')).toBeTruthy();
    answers['makeItems'] = { ...madeOnce, quantity: 3 };
    fireEvent.click(within(sheet).getByRole('button', { name: 'Make' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    const [first, second] = sent('makeItems') as { id: string; quantity: number }[];
    expect(second).toMatchObject({ product_id: 'set', warehouse_id: 'w1', quantity: 3, parts: [] });
    expect(second?.id).toBe(first?.id);
  });

  it('undoes what was made, with a reason', async () => {
    open();
    fireEvent.click(await screen.findByText('MAKE-000001'));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByText('T1 (4)')).toBeTruthy();
    fireEvent.click(within(sheet).getByRole('button', { name: 'Undo' }));
    const form = within(sheet).getByRole('form', { name: 'Undo MAKE-000001' });
    fireEvent.click(within(form).getByRole('button', { name: 'Undo' }));
    expect(await within(form).findByText('Say why this is undone.')).toBeTruthy();
    expect(sent('undoMadeItems')).toEqual([]);
    fireEvent.change(within(form).getByLabelText(/Reason/), { target: { value: 'wrong one' } });
    fireEvent.click(within(form).getByRole('button', { name: 'Undo' }));
    await waitFor(() =>
      expect(sent('undoMadeItems')).toEqual([
        { id: 'm1', warehouse_id: 'w1', reason: 'wrong one' },
      ]),
    );
  });

  it('offers no change to a role that may only look, and shows no hidden cost', async () => {
    api.denied.add('stocklevel:edit');
    const { unit_cost: _unit, total_cost: _total, ...hidden } = madeOnce;
    answers['listMadeItems'] = { items: [hidden], total: 1 };
    open();
    fireEvent.click(await screen.findByText('MAKE-000001'));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).queryByRole('button', { name: 'Undo' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Make Gift set' })).toBeNull();
    expect(screen.queryByText('Cost of the parts')).toBeNull();
    expect(within(sheet).queryByText('Cost')).toBeNull();
  });

  it('clears a search that found no item from its empty table', async () => {
    answers['listMakeableItems'] = { items: [], more: false };
    open('/make?warehouse=empty');
    const search = await screen.findByRole('searchbox', { name: 'Search items to make' });
    fireEvent.change(search, { target: { value: 'zebra' } });
    await screen.findByText('No item to make has this name');
    expect(screen.getByRole('table', { name: 'Items that can be made' })).toBeTruthy();
    fireEvent.click(screen.getByText('Clear search'));
    expect(search).toHaveProperty('value', '');
    expect(await screen.findByText('Nothing to make yet')).toBeTruthy();
  });

  it('says when there is nothing to make and when it could not load', async () => {
    answers['listMakeableItems'] = { items: [], more: false };
    answers['listMadeItems'] = new Error('No connection.');
    open('/make?warehouse=empty');
    expect(await screen.findByText('Nothing to make yet')).toBeTruthy();
    expect(await screen.findByText('Could not load what was made')).toBeTruthy();
    answers['listMadeItems'] = { items: [], total: 0 };
    fireEvent.click(screen.getByRole('button', { name: /try again|retry/i }));
    expect(await screen.findByText('Nothing made here yet')).toBeTruthy();
  });

  it('disables the form fieldset and blocks closing while makeItems is saving', async () => {
    let finishMake!: (v: unknown) => void;
    answers['makeItems'] = undefined;
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'Make Gift set' }));
    const sheet = await screen.findByRole('dialog');
    api.call.mockImplementation(async (name: string) => {
      if (name === 'makeItems') {
        return new Promise((r) => {
          finishMake = r;
        });
      }
      return answers[name];
    });
    const qty = await within(sheet).findByLabelText(/How many to make/);
    fireEvent.click(within(sheet).getByRole('button', { name: 'Make' }));
    await waitFor(() => expect(qty.closest('fieldset')?.disabled).toBe(true));
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.getByRole('dialog')).toBeTruthy();
    finishMake({ ...madeOnce, quantity: 1 });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });
});
