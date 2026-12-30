// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { draftProblem, type OnlineOrderPageSettings } from '../lib/onlineOrderPage';
import { hoursProblem } from '../lib/openingHours';
import OnlineOrderingPage from './OnlineOrderingPage';

const call = vi.hoisted(() => vi.fn());
const state = vi.hoisted(() => ({ page: {} as Record<string, unknown> }));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: call, fetchEntitiesById: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => ({
    data: !key
      ? undefined
      : key.startsWith('fn:getOnlineOrderPage')
        ? state.page
        : key.startsWith('entity:Category')
          ? { items: [{ id: 'c1', name: 'Mains' }] }
          : [{ id: 'p1', name: 'Soup' }],
    loading: false,
    error: null,
    reload: vi.fn(),
    mutateOptimistic: async (next: Record<string, unknown>) => {
      state.page = next;
    },
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'EGP' }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <div>{children}</div>,
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    label: string;
    value: string;
    onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

const closed: OnlineOrderPageSettings = {
  link: '',
  open: false,
  takeaway: true,
  delivery: false,
  hours: [],
  prep_minutes: 20,
  min_order: 0,
  message: '',
  category_ids: [],
  product_ids: [],
  sold_out_ids: [],
  delivery_product_id: '',
  warehouse_id: '',
  payment: 'shop',
  table_service: true,
  pay_online_ready: false,
};
const show = () =>
  render(
    <MemoryRouter>
      <OnlineOrderingPage />
    </MemoryRouter>,
  );
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

beforeEach(() => {
  state.page = { ...closed };
  call.mockResolvedValue({});
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it('copies the day to closed days without changing existing hours', () => {
  state.page = {
    ...closed,
    hours: [
      { day: 1, from: '09:00', to: '14:00' },
      { day: 1, from: '17:00', to: '24:00' },
      { day: 2, from: '10:00', to: '19:00' },
    ],
  };
  show();
  press('Copy Monday to closed days');
  expect(screen.getByLabelText('Wednesday opens (1)')).toHaveProperty('value', '09:00');
  expect(screen.getByLabelText('Wednesday closes (2)')).toHaveProperty('value', '00:00');
  expect(screen.getByLabelText('Tuesday opens')).toHaveProperty('value', '10:00');
  expect(
    screen.queryByRole('button', { name: 'Add another opening time on Wednesday' }),
  ).toBeNull();
});

it('shows a guest QR only for a saved page that can take orders, and replaces it with the new link', async () => {
  state.page = { ...closed, link: 'abcdefghijkl', open: true, payment: 'online' };
  show();
  expect(screen.queryByRole('button', { name: 'Show QR code' })).toBeNull();
  cleanup();
  state.page = { ...state.page, pay_online_ready: true };
  show();
  press('Show QR code');
  expect(screen.getByRole('img', { name: 'Guest ordering QR code' })).toBeTruthy();
  call.mockResolvedValueOnce({ ...state.page, link: 'new-link-123456' });
  press('New link');
  press('Make a new link');
  await screen.findByText(/\/erp\/order\/new-link-123456$/);
  expect(screen.queryByText(/\/erp\/order\/abcdefghijkl$/)).toBeNull();
});

it('preserves an edit made while the server saves the previous draft', async () => {
  let finish: (settings: OnlineOrderPageSettings) => void = () => {};
  call.mockReturnValueOnce(
    new Promise<OnlineOrderPageSettings>((resolve) => {
      finish = resolve;
    }),
  );
  show();
  const message = screen.getByLabelText('A word to your guests');
  fireEvent.change(message, { target: { value: 'First message' } });
  press('Save');
  fireEvent.change(message, { target: { value: 'New message' } });
  await act(async () => finish({ ...closed, message: 'First message', link: 'abcdefghijkl' }));
  expect(message).toHaveProperty('value', 'New message');
  expect(screen.getByRole('button', { name: 'Save' })).toHaveProperty('disabled', false);
  expect(screen.getByText(/\/erp\/order\/abcdefghijkl$/)).toBeTruthy();
});

it('opens the page once it has a menu and opening hours', async () => {
  show();
  expect(screen.getByText('The page gets its link when you save it.')).toBeTruthy();
  fireEvent.click(screen.getByLabelText(/Take orders online/));
  press('Save');
  await screen.findByText('Choose what is on the menu to open the page.');
  fireEvent.click(screen.getByLabelText('Mains'));
  press('Save');
  await screen.findByText('Give your opening hours to open the page.');
  expect(call).not.toHaveBeenCalled();

  fireEvent.click(screen.getByLabelText('Monday'));
  fireEvent.change(screen.getByLabelText('Monday closes'), { target: { value: '00:00' } });
  fireEvent.click(screen.getByLabelText('Delivery'));
  fireEvent.change(screen.getByRole('textbox', { name: 'Delivery fee' }), {
    target: { value: 'fee' },
  });
  fireEvent.change(screen.getByRole('textbox', { name: 'Sold out today' }), {
    target: { value: 'p1' },
  });
  press('Save');
  await waitFor(() => expect(call).toHaveBeenCalledTimes(1));
  const { link: _link, table_service: _service, pay_online_ready: _ready, ...rest } = closed;
  expect(call).toHaveBeenCalledWith('saveOnlineOrderPage', {
    ...rest,
    open: true,
    delivery: true,
    delivery_product_id: 'fee',
    category_ids: ['c1'],
    sold_out_ids: ['p1'],
    hours: [{ day: 1, from: '09:00', to: '24:00' }],
  });
});

it('says that table service is needed, and does not open without it', async () => {
  state.page = { ...closed, table_service: false };
  show();
  expect(screen.getByText('Online orders need table service')).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Point of sale settings' }).getAttribute('href')).toBe(
    '/erp/settings/pos',
  );
  fireEvent.click(screen.getByLabelText(/Take orders online/));
  press('Save');
  await screen.findByText(/Turn on “Hospitality & KDS mode” in the point of sale settings/);
  expect(call).not.toHaveBeenCalled();
});

it('makes a new link only after a second thought', async () => {
  state.page = { ...closed, link: 'abcdefghijkl' };
  show();
  expect(screen.getByText(/\/erp\/order\/abcdefghijkl$/)).toBeTruthy();
  press('New link');
  expect(call).not.toHaveBeenCalled();
  press('Make a new link');
  await waitFor(() => expect(call).toHaveBeenCalledWith('replaceOnlineOrderLink', {}));
});

it('offers payment on the page only when the payment account takes it', async () => {
  show();
  const choice = (name: RegExp) => screen.getByRole('radio', { name }) as HTMLButtonElement;
  expect(choice(/^At the shop or on delivery/).getAttribute('aria-checked')).toBe('true');
  expect(choice(/^Online or at the shop/).disabled).toBe(true);
  expect(choice(/^Online only/).disabled).toBe(true);
  expect(screen.getByRole('link', { name: 'Online payment settings' }).getAttribute('href')).toBe(
    '/erp/settings/online-payments',
  );
  cleanup();

  state.page = { ...closed, pay_online_ready: true };
  show();
  expect(screen.queryByRole('link', { name: 'Online payment settings' })).toBeNull();
  fireEvent.click(choice(/^Online only/));
  expect(choice(/^Online only/).getAttribute('aria-checked')).toBe('true');
  press('Save');
  await waitFor(() => expect(call).toHaveBeenCalledTimes(1));
  expect(call.mock.calls[0]?.[1]).toMatchObject({ payment: 'online' });
  expect(call.mock.calls[0]?.[1]).not.toHaveProperty('pay_online_ready');
});

it('says what guests get while the payment account is away', () => {
  state.page = { ...closed, payment: 'online' };
  show();
  expect(screen.getByText(/so the page takes no orders/)).toBeTruthy();
  expect((screen.getByRole('radio', { name: /^Online only/ }) as HTMLButtonElement).disabled).toBe(
    false,
  );
  cleanup();
  state.page = { ...closed, payment: 'choice' };
  show();
  expect(screen.getByText(/so guests pay at the shop/)).toBeTruthy();
});

describe('what stands in the way of saving', () => {
  it('keeps a zero typed after the decimal point of the smallest order', () => {
    state.page = { ...closed };
    render(<OnlineOrderingPage />, { wrapper: MemoryRouter });
    const smallest = screen.getByLabelText<HTMLInputElement>(/^Smallest order/);
    fireEvent.change(smallest, { target: { value: '10.0' } });
    expect(smallest.value).toBe('10.0');
    fireEvent.change(smallest, { target: { value: '10.05' } });
    expect(smallest.value).toBe('10.05');
  });

  const { link: _link, table_service: _service, pay_online_ready: _ready, ...draft } = closed;

  it('checks the numbers and that something is offered', () => {
    expect(draftProblem(draft, true)).toBe('');
    expect(draftProblem({ ...draft, prep_minutes: 601 }, true)).toContain('0 to 600');
    expect(draftProblem({ ...draft, prep_minutes: 12.5 }, true)).toContain('0 to 600');
    expect(draftProblem({ ...draft, min_order: Infinity }, true)).toContain('smallest order');
    expect(draftProblem({ ...draft, prep_minutes: Number.NaN }, true)).toContain('0 to 600');
    expect(draftProblem({ ...draft, min_order: -1 }, true)).toContain('smallest order');
    expect(draftProblem({ ...draft, open: true, takeaway: false }, true)).toContain('Offer');
  });

  it('checks the opening hours', () => {
    const day = (from: string, to: string) => ({ day: 1, from, to });
    expect(hoursProblem([day('09:00', '14:00'), day('17:00', '24:00')])).toBe('');
    expect(hoursProblem([day('17:00', '02:00')])).toContain('Monday: the closing time');
    expect(hoursProblem([day('17:00', '')])).toContain('Monday: the closing time');
    expect(hoursProblem([day('17:00', '24:00'), day('09:00', '18:00')])).toContain('overlap');
  });
});
