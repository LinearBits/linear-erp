// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

type Entry = Record<string, unknown>;

const LINES = [
  { line: 0, product_id: 'lamp', name: 'Lamp', sold: 5, returnable: 3, unit_price: 20 },
  { line: 1, name: 'Delivery', sold: 1, returnable: 1, unit_price: 5 },
  { line: 2, product_id: 'desk', name: 'Desk', sold: 1, returnable: 0, unit_price: 90 },
];

/** The server's side of one return request. */
const server = {
  request: {} as Entry,
  lines: LINES as Entry[],
  items: [] as Entry[],
  outcomes: ['credit_note', 'refund', 'replacement'],
  calls: [] as { readonly name: string; readonly body: Entry }[],
  refuse: null as string | null,
  denied: new Set<string>(),
};

const callErpFunction = vi.fn(async (name: string, body: Entry): Promise<unknown> => {
  server.calls.push({ name, body });
  if (name !== 'getRmaSource' && server.refuse) throw new ErpApiError(server.refuse, 400);
  switch (name) {
    case 'getRmaSource':
      return {
        invoice_id: 'inv',
        number: 'INV-7',
        customer_name: 'Ada',
        currency: 'USD',
        outcomes: server.outcomes,
        lines: server.lines,
        restocking_fee_percent: 5,
      };
    case 'receiveRmaRequest':
      server.request = { ...server.request, status: 'received' };
      server.items = server.items.map((item) => ({
        ...item,
        received: (body['lines'] as { parts: unknown[] }[])[0]?.parts,
      }));
      return server.request;
    case 'settleRmaRequest':
      server.request = {
        ...server.request,
        status: 'closed',
        resolution: body['outcome'],
        credited_total: 57,
        restocking_fee: 3,
        credit_note_id: 'cn',
        credit_note_number: 'CN-1',
        closed_at: '2026-12-22T10:00:00Z',
      };
      return { request: server.request };
    case 'closeRmaRequest':
      server.request = {
        ...server.request,
        status: 'closed',
        resolution: 'none',
        close_reason: body['reason'],
      };
      return server.request;
    default:
      return { ...server.request, id: body['id'] };
  }
});
const sent = (name: string) => server.calls.filter((c) => c.name === name).map((c) => c.body);

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (name: string, body: Entry) => callErpFunction(name, body),
  listEntities: async (entity: string) => {
    const items =
      entity === 'RmaRequest'
        ? server.request['id']
          ? [server.request]
          : []
        : entity === 'RmaItem'
          ? server.items
          : entity === 'Account'
            ? [{ id: 'bank', account_code: '1010', account_name: 'Bank' }]
            : [];
    return { items, total: items.length, page: 1, size: 50, hasMore: false };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !server.denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({ data: undefined }),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({ useActionAvailable: () => () => true }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: (props: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={props.title}>
      <h1>{props.title}</h1>
      <div>{props.actions}</div>
      {props.children}
    </section>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: (props: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => (
    <input
      aria-label={props.label}
      value={props.value}
      onChange={(e) => props.onChange(e.target.value)}
    />
  ),
}));
const push = vi.hoisted(() => vi.fn());
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));

import NewReturnRequestPage from './NewReturnRequestPage';
import ReturnRequestPage from './ReturnRequestPage';

function Where() {
  return <output data-testid="where">{useLocation().pathname}</output>;
}

const show = (url: string) =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path="/erp/returns/new" element={<NewReturnRequestPage />} />
        <Route path="/erp/returns/requests/:id" element={<ReturnRequestPage />} />
        <Route path="*" element={null} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );

beforeEach(() => {
  invalidateErpResources('');
  server.request = {
    id: 'q1',
    request_number: 'RMA-000001',
    reason: 'came broken',
    status: 'approved',
    customer_id: 'c1',
    customer_name: 'Ada',
    invoice_id: 'inv',
    source_number: 'INV-7',
    created_at: '2026-12-20T10:00:00Z',
  };
  server.items = [
    {
      id: 'i1',
      product_name: 'Lamp',
      quantity: 3,
      unit_price: 20,
      condition: 'opened',
      disposition: 'restock',
      source_line: 0,
      received: [],
    },
  ];
  server.outcomes = ['credit_note', 'refund', 'replacement'];
  server.lines = LINES;
  server.calls = [];
  server.refuse = null;
  server.denied = new Set();
  push.mockReset();
});
afterEach(cleanup);

const change = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

describe('new return request', () => {
  it('finds tracked goods and fills only visible blanks, preserving existing quantities', async () => {
    server.lines = [
      ...LINES,
      {
        line: 3,
        product_id: 'phone',
        name: 'Phone',
        sku: 'P-7',
        sold: 2,
        returnable: 2,
        unit_price: 40,
        serial_numbers: ['P-443', 'P-444'],
      },
      {
        line: 4,
        product_id: 'tea',
        name: 'Tea',
        sold: 2,
        returnable: 0.1255,
        unit_price: 10,
        batches: [{ batch_number: 'B-321', quantity: 0.1255 }],
      },
    ];
    show('/erp/returns/new?invoice=inv');
    await screen.findByLabelText('How many come back, Lamp');
    change('How many come back, Lamp', '1');
    change('Find goods', 'p-443');
    press('Fill 1 blank quantity');
    expect(screen.queryByText('Lamp')).toBeNull();
    change('Find goods', 'B-321');
    expect(screen.getByText('Up to 0.1255')).toBeTruthy();
    change('Find goods', '');
    fireEvent.click(screen.getByRole('switch', { name: 'Requested only' }));
    expect(screen.queryByText('Tea')).toBeNull();
    expect(screen.getByText('2 lines requested · 3 units')).toBeTruthy();
    change(/^Reason/, 'Requested by customer');
    press('Save draft');
    await waitFor(() =>
      expect(sent('createRmaFromDocument')[0]?.['lines']).toEqual([
        { line: 0, quantity: 1, condition: 'opened' },
        { line: 3, quantity: 2, condition: 'opened' },
      ]),
    );
  });

  it('reveals an invalid quantity hidden by a search before saving', async () => {
    server.lines = [...LINES, { ...LINES[0], name: 'Chair', line: 3 }];
    show('/erp/returns/new?invoice=inv');
    await screen.findByLabelText('How many come back, Lamp');
    change('How many come back, Lamp', '4');
    change('Find goods', 'Chair');
    press('Submit for approval');
    expect(screen.getByText('Only 3 can still come back.')).toBeTruthy();
    expect(sent('createRmaFromDocument')).toEqual([]);
  });

  it('lists what is left to return and saves it under one id', async () => {
    show('/erp/returns/new?invoice=inv');
    await screen.findByLabelText('How many come back, Lamp');
    expect(screen.queryByText('Desk')).toBeNull();
    expect(screen.queryByText('Delivery')).toBeNull();
    press('Submit for approval');
    expect(screen.getByText('Say why the goods come back.')).toBeTruthy();
    expect(screen.getByText('Enter how much of at least one item comes back.')).toBeTruthy();

    change('How many come back, Lamp', '4');
    expect(screen.getByText('Only 3 can still come back.')).toBeTruthy();
    change('How many come back, Lamp', '2');
    change('Condition, Lamp', 'damaged');
    change(/^Reason/, 'came broken');
    server.refuse = 'the server is busy';
    press('Submit for approval');
    await screen.findByText('the server is busy');
    server.refuse = null;
    press('Submit for approval');
    await waitFor(() =>
      expect(screen.getByTestId('where').textContent).toMatch(/^\/erp\/returns\/requests\//),
    );
    const [first, second] = sent('createRmaFromDocument');
    expect(second).toEqual({
      id: first?.['id'],
      invoice_id: 'inv',
      reason: 'came broken',
      priority: 'normal',
      lines: [{ line: 0, quantity: 2, condition: 'damaged' }],
    });
    expect(sent('submitRmaRequest')).toEqual([{ id: first?.['id'] }]);
  });

  it('asks for the document first', async () => {
    show('/erp/returns/new');
    expect(server.calls).toEqual([]);
    fireEvent.click(screen.getByRole('button', { name: 'Till sale' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Till sale' }), {
      target: { value: 's1' },
    });
    await screen.findByLabelText('How many come back, Lamp');
    expect(sent('getRmaSource')).toEqual([{ sale_id: 's1' }]);
  });
});

describe('return request', () => {
  it('shows outstanding units and restores the original receipt after corrections', async () => {
    show('/erp/returns/requests/q1');
    fireEvent.click(await screen.findByRole('button', { name: 'Record what arrived' }));
    const receipt = within(await screen.findByRole('dialog'));
    const input = receipt.getByLabelText('Quantity that arrived, Lamp') as HTMLInputElement;
    fireEvent.change(input, { target: { value: '1.1255' } });
    expect(receipt.getByText(/1.8745 outstanding/)).toBeTruthy();
    fireEvent.click(receipt.getByRole('button', { name: 'Receive all' }));
    expect(input.value).toBe('3');
    fireEvent.click(receipt.getByRole('button', { name: 'None arrived' }));
    expect(receipt.getByText('0 of 3 units received')).toBeTruthy();
    fireEvent.click(receipt.getByRole('button', { name: 'Reset changes' }));
    expect(input.value).toBe('3');
    expect(sent('receiveRmaRequest')).toEqual([]);
  });

  it('records what arrived in two conditions, then settles and links to the credit note', async () => {
    show('/erp/returns/requests/q1');
    fireEvent.click(await screen.findByRole('button', { name: 'Record what arrived' }));
    const receive = await screen.findByRole('dialog');
    fireEvent.change(within(receive).getByLabelText('Quantity that arrived, Lamp'), {
      target: { value: '2' },
    });
    fireEvent.click(
      within(receive).getByRole('button', {
        name: 'Add a part of Lamp in another condition',
      }),
    );
    fireEvent.click(within(receive).getByRole('button', { name: 'Save what arrived' }));
    await waitFor(() =>
      expect(sent('receiveRmaRequest')).toEqual([
        {
          id: 'q1',
          lines: [
            {
              item_id: 'i1',
              parts: [
                { quantity: 2, condition: 'opened', disposition: 'restock' },
                { quantity: 1, condition: 'damaged', disposition: 'scrap' },
              ],
            },
          ],
        },
      ]),
    );
    expect(await screen.findByText(/1 damaged · Scrap/)).toBeTruthy();

    fireEvent.click(await screen.findByRole('button', { name: 'Settle' }));
    const settle = await screen.findByRole('dialog');
    expect(within(settle).getByText(/what arrived comes to \$60\.00/)).toBeTruthy();
    fireEvent.click(within(settle).getByRole('button', { name: 'Settle and close' }));
    expect(within(settle).getByText('Choose how this return ends.')).toBeTruthy();
    fireEvent.click(within(settle).getByRole('radio', { name: /^Refund/ }));
    fireEvent.click(within(settle).getByRole('button', { name: /Next: Payout Details/ }));
    await within(settle).findByLabelText(/^Paid from/);
    fireEvent.click(within(settle).getByRole('button', { name: 'Settle and close' }));
    expect(within(settle).getByText('Choose the account the money leaves from.')).toBeTruthy();
    fireEvent.change(within(settle).getByLabelText(/^Paid from/), { target: { value: 'bank' } });
    fireEvent.click(within(settle).getByRole('button', { name: 'Settle and close' }));
    await waitFor(() =>
      expect(sent('settleRmaRequest')).toEqual([
        { id: 'q1', outcome: 'refund', restocking_fee_percent: 5, payment_account_id: 'bank' },
      ]),
    );
    const link = await screen.findByRole('link', { name: 'Credit note CN-1' });
    expect(link.getAttribute('href')).toBe('/erp/sales/credit-note?id=cn');
    expect(screen.getByText('$57.00')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Settle' })).toBeNull();
  });

  it('keeps the settlement open when the server refuses it', async () => {
    server.request = { ...server.request, status: 'received' };
    server.outcomes = ['credit_note'];
    show('/erp/returns/requests/q1');
    const settle = await screen.findByRole('button', { name: 'Settle' });
    await waitFor(() => expect(settle.hasAttribute('disabled')).toBe(false));
    fireEvent.click(settle);
    server.refuse = 'the period is closed';
    fireEvent.click(await screen.findByRole('button', { name: 'Settle and close' }));
    expect(await screen.findByText('the period is closed')).toBeTruthy();
    expect(screen.getByRole('dialog')).toBeTruthy();
  });

  it('closes with a reason when nothing is given back', async () => {
    show('/erp/returns/requests/q1');
    fireEvent.click(await screen.findByRole('button', { name: 'Close without settling' }));
    const sheet = await screen.findByRole('dialog');
    fireEvent.click(within(sheet).getByRole('button', { name: 'Close without settling' }));
    expect(sent('closeRmaRequest')).toEqual([]);
    fireEvent.change(within(sheet).getByRole('textbox'), { target: { value: 'never came' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Close without settling' }));
    expect(await screen.findByText('Nothing given back')).toBeTruthy();
    expect(sent('closeRmaRequest')).toEqual([{ id: 'q1', reason: 'never came' }]);
  });

  it('links a request written by hand before it is settled', async () => {
    server.request = {
      ...server.request,
      invoice_id: null,
      source_number: null,
      status: 'received',
    };
    show('/erp/returns/requests/q1');
    fireEvent.click(await screen.findByRole('button', { name: 'Link and settle' }));
    const sheet = await screen.findByRole('dialog');
    fireEvent.click(within(sheet).getByRole('button', { name: 'Link it' }));
    expect(within(sheet).getByText('Choose the document.')).toBeTruthy();
    fireEvent.change(within(sheet).getByLabelText('Invoice'), { target: { value: 'inv' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Link it' }));
    await waitFor(() => expect(sent('linkRmaDocument')).toEqual([{ id: 'q1', invoice_id: 'inv' }]));
  });

  it('says what the return rule decided and why', async () => {
    server.request = {
      ...server.request,
      raw_payload: {
        eligibility_policy: {
          restocking_fee_pct: 15,
          resolution: 'store_credit',
          reason: 'Asked after 30 days',
        },
      },
    };
    show('/erp/returns/requests/q1');
    expect(
      await screen.findByText('15% restocking · Store credit — Asked after 30 days'),
    ).toBeTruthy();
  });

  it('offers no step to somebody who may only look', async () => {
    server.denied = new Set(['rma_requests:edit']);
    show('/erp/returns/requests/q1');
    await screen.findByText('Lamp');
    expect(screen.queryByRole('button', { name: 'Record what arrived' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Close without settling' })).toBeNull();
    expect(server.calls).toEqual([]);
  });

  it('says when there is no such request', async () => {
    server.request = {};
    show('/erp/returns/requests/q9');
    expect(await screen.findByText('This request was not found')).toBeTruthy();
  });

  it('matches non-contiguous source lines by line number in ReceiveSheet', async () => {
    server.request = {
      id: 'q1',
      request_number: 'RMA-1',
      status: 'approved',
      invoice_id: 'inv',
      source_number: 'INV-7',
      reason: 'Defective',
    };
    server.lines = [
      {
        line: 2,
        product_id: 'phone',
        name: 'Phone',
        sold: 2,
        returnable: 2,
        unit_price: 40,
        serial_numbers: ['SN-443', 'SN-444'],
      },
    ];
    server.items = [
      {
        id: 'i1',
        product_name: 'Phone',
        quantity: 1,
        unit_price: 40,
        source_line: 2,
        condition: 'opened',
        disposition: 'restock',
      },
    ];
    show('/erp/returns/requests/q1');
    const recordBtn = await screen.findByRole('button', { name: 'Record what arrived' });
    await waitFor(() => expect(recordBtn.hasAttribute('disabled')).toBe(false));
    fireEvent.click(recordBtn);
    const sheet = await screen.findByRole('dialog');
    expect(await within(sheet).findByText('SN-443')).toBeTruthy();
  });

  it('prompts Till required instead of Account required for till sale settlements', async () => {
    callErpFunction.mockImplementationOnce(async (name: string) => {
      if (name === 'getRmaSource') {
        return {
          sale_id: 's-1',
          number: 'S-100',
          customer_name: 'Ada',
          currency: 'USD',
          outcomes: ['refund'],
          lines: LINES,
          restocking_fee_percent: 0,
        };
      }
      return {};
    });
    server.request = {
      id: 'q1',
      request_number: 'RMA-1',
      status: 'received',
      sale_id: 's-1',
      source_number: 'S-100',
      reason: 'Defective',
    };
    server.items = [
      {
        id: 'i1',
        product_name: 'Lamp',
        quantity: 1,
        unit_price: 20,
        source_line: 0,
        received: [{ quantity: 1, condition: 'new', disposition: 'restock' }],
      },
    ];
    show('/erp/returns/requests/q1');
    const settleBtn = await screen.findByRole('button', { name: 'Settle' });
    await waitFor(() => expect(settleBtn.hasAttribute('disabled')).toBe(false));
    fireEvent.click(settleBtn);
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByText('Ready')).toBeTruthy();
    fireEvent.click(within(sheet).getByRole('tab', { name: /Payout Details/ }));
    fireEvent.click(await within(sheet).findByText('Cash'));
    expect(within(sheet).getByText('Till required')).toBeTruthy();
    expect(within(sheet).queryByText('Account required')).toBeNull();
  });
});
