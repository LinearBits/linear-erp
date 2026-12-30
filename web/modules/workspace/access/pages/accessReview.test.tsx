/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ call: vi.fn(), toast: vi.fn(), save: vi.fn(), canOpen: true }));

vi.mock('@erp-platform/api/attachments', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/attachments')>()),
  saveBlob: mocks.save,
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => mocks.canOpen,
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));

import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { PairWarning } from '../components/PairWarning';
import AccessReviewPage from './AccessReviewPage';

const pair = {
  first: 'payment:create',
  second: 'vendor:create',
  reason: 'Could pay a supplier that does not exist.',
  mode: 'warn',
  starting: true,
};
const own = { ...pair, first: 'coupon:create', second: 'sale:create', reason: '', starting: false };
const person = {
  user_id: 'u-1',
  name: 'Mona Said',
  email: 'mona@shop.example',
  can_sign_in: true,
  last_sign_in: new Date().toISOString(),
  roles: [{ role_type: 'cashier', every_company: false, branches: ['Giza'] }],
  administrator: false,
  pairs: [pair],
};
let review: Record<string, unknown>;

beforeEach(() => {
  mocks.canOpen = true;
  mocks.save.mockReset();
  review = { people: [person], fingerprint: 'fp-1', at: '', signed: [], can_sign_off: true };
  mocks.toast.mockReset();
  mocks.call.mockReset().mockImplementation(async (name: string) => {
    if (name === 'getAccessReview') return review;
    if (name === 'listPermissionPairs') return { pairs: [pair, own], can_change: true };
    if (name === 'previewPermissionPairs') return { pairs: [pair], already: [], everything: false };
    return {};
  });
});
afterEach(() => {
  cleanup();
  invalidateErpResources('access:');
});

const open = async (at = '/') => {
  render(
    <MemoryRouter initialEntries={[at]}>
      <AccessReviewPage />
    </MemoryRouter>,
  );
  await screen.findByRole('heading', { name: 'Access review' });
};
const press = async (name: string | RegExp) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }));
  });
};

describe('the access review', () => {
  it('exports only filtered people in the selected order and keeps the complete sign-off', async () => {
    const blocked = { ...person, user_id: 'u-2', name: 'Alex', roles: [], can_sign_in: false };
    const second = { ...blocked, user_id: 'u-3', name: 'Zara' };
    review = { ...review, people: [person, blocked, second] };
    await open('/?show=blocked&sort=-person');
    expect(await screen.findByText('Zara')).toBeTruthy();
    expect(screen.queryByText('Mona Said')).toBeNull();
    await press(/Download filtered access review as CSV/i);
    const csv = await (mocks.save.mock.calls[0]?.[0] as Blob).text();
    expect(csv).toMatch(/Zara[\s\S]*Alex/);
    expect(csv).not.toContain('Mona Said');
    await press('Sign off');
    expect(within(screen.getByRole('dialog')).getByText(/3 people can do two things/)).toBeTruthy();
  });

  it('shows roles ending soon without linking to restricted person records', async () => {
    mocks.canOpen = false;
    const roles = [{ ...person.roles[0], ends_at: new Date(Date.now() + 86400000).toISOString() }];
    review = { ...review, people: [{ ...person, roles }] };
    await open('/?show=expiring');
    expect(await screen.findByText('Mona Said')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Mona Said' })).toBeNull();
    expect(screen.getByText('Ends soon')).toBeTruthy();
  });

  it('names who holds two things kept apart, and signs off the list on screen', async () => {
    await open();
    expect(await screen.findByText('Create payments and create suppliers')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Mona Said' })).toBeTruthy();
    await press('Sign off');
    const sheet = screen.getByRole('dialog');
    expect(within(sheet).getByText(/1 person can do two things/)).toBeTruthy();
    fireEvent.change(within(sheet).getByLabelText(/Note/), { target: { value: 'Two of us only' } });
    await act(async () => {
      fireEvent.click(within(sheet).getByRole('button', { name: 'Sign off' }));
    });
    expect(mocks.call).toHaveBeenCalledWith('signOffAccessReview', {
      fingerprint: 'fp-1',
      note: 'Two of us only',
    });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });

  it('keeps the sheet open with the reason when the list changed', async () => {
    await open();
    await screen.findByText('Mona Said');
    mocks.call.mockImplementation(async (name: string) => {
      if (name === 'signOffAccessReview') throw new Error('Who has access changed since');
      return review;
    });
    await press('Sign off');
    const sheet = screen.getByRole('dialog');
    await act(async () => {
      fireEvent.click(within(sheet).getByRole('button', { name: 'Sign off' }));
    });
    expect(within(sheet).getByRole('alert').textContent).toContain('changed since');
  });

  it('offers no sign-off to somebody who may not', async () => {
    review = { ...review, can_sign_off: false };
    await open();
    await screen.findByText('Mona Said');
    expect(screen.queryByRole('button', { name: 'Sign off' })).toBeNull();
  });

  it('opens a review that was signed off with the list as it was', async () => {
    const signed = {
      id: 'r-1',
      signed_off_by: 'u-9',
      signed_off_name: 'Ahmed',
      at: '2026-11-02T09:00:00Z',
      note: 'Quarterly',
      people_count: 1,
      conflict_count: 1,
    };
    review = { ...review, signed: [signed] };
    const calls = mocks.call.getMockImplementation() as (name: string) => Promise<unknown>;
    mocks.call.mockImplementation(async (name: string) =>
      name === 'getSignedAccessReview' ? { ...signed, people: [person] } : calls(name),
    );
    await open('/?view=signed');
    fireEvent.click(await screen.findByText('Quarterly'));
    const list = await screen.findByRole('list', { name: 'Who had access' });
    expect(within(list).getByText('Mona Said')).toBeTruthy();
    expect(within(list).getByText('Cashier · Giza')).toBeTruthy();
    expect(mocks.call).toHaveBeenCalledWith(
      'getSignedAccessReview',
      { id: 'r-1' },
      expect.anything(),
    );
  });

  it('switches a starting pair off, and removes only one the company added', async () => {
    await open('/?view=pairs');
    await screen.findByText('Create payments and create suppliers');
    expect(screen.queryByRole('button', { name: /Remove Create payments/ })).toBeNull();
    await press(/Switch off Create payments and create suppliers/);
    expect(mocks.call).toHaveBeenCalledWith('savePermissionPair', {
      first: 'payment:create',
      second: 'vendor:create',
      mode: 'off',
      reason: pair.reason,
    });
    await press(/Remove Create coupons/);
    expect(mocks.call).toHaveBeenCalledWith('removePermissionPair', {
      first: 'coupon:create',
      second: 'sale:create',
    });
  });
});

describe('the warning beside a role', () => {
  it('says what the roles would put together, and why it matters', async () => {
    render(<PairWarning who="They" question={{ roles: [{ role_type: 'manager' }] }} />);
    expect(await screen.findByText(/They could do two things/)).toBeTruthy();
    expect(screen.getByText(/does not exist/)).toBeTruthy();
  });

  it('asks nothing while there is nothing to ask', () => {
    render(<PairWarning who="They" question={null} />);
    expect(mocks.call).not.toHaveBeenCalled();
  });
});
