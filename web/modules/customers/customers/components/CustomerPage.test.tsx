// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import type { CustomerVisits } from '../lib/customerPage';
import { CustomerPageSettings } from './CustomerPageSettings';
import { CustomerPageVisits } from './CustomerPageVisits';

const calls = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (name: string, body: unknown) => calls(name, body),
}));
const allowed = vi.hoisted(() => ({ can: (_permission: string) => true }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => allowed.can }));

vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

const settings = { link: 'abc', open: false, message: '', emails_on: true };
const sent = {
  id: 'v1',
  state: 'inside',
  sent_to: 'mona@example.com',
  sent_at: '2026-12-20T10:00:00Z',
  opened_at: '2026-12-20T10:05:00Z',
  ip_address: '41.0.0.9',
  device: 'Safari on iPhone',
} as const;
let answers: Record<string, unknown>;

const show = (what: React.ReactNode) => render(<MemoryRouter>{what}</MemoryRouter>);
const visits = (over: Partial<CustomerVisits> = {}) =>
  (answers['listCustomerPageVisits'] = { page_open: true, visits: [], ...over });

beforeEach(() => {
  resetErpResourcesForTests();
  allowed.can = () => true;
  answers = { getCustomerPage: settings };
  calls.mockImplementation((name: string) => {
    const answer = answers[name];
    return answer instanceof Error ? Promise.reject(answer) : Promise.resolve(answer ?? {});
  });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it('opens the page with a word to the customers', async () => {
  const onChanged = vi.fn();
  show(<CustomerPageSettings onChanged={onChanged} />);
  expect(await screen.findByText(`${window.location.origin}/erp/my/abc`)).toBeTruthy();
  expect(screen.getByText('Closed')).toBeTruthy();
  expect(screen.queryByRole('link', { name: 'Open it' })).toBeNull();
  const save = screen.getByRole<HTMLButtonElement>('button', { name: 'Save' });
  expect(save.disabled).toBe(true);
  fireEvent.click(screen.getByRole('switch', { name: 'Let customers open their page' }));
  fireEvent.change(screen.getByLabelText(/^A word to your customers/), {
    target: { value: 'Ask at the desk.' },
  });
  answers['getCustomerPage'] = { ...settings, open: true, message: 'Ask at the desk.' };
  fireEvent.click(save);
  expect(await screen.findByRole('link', { name: 'Open it' })).toBeTruthy();
  expect(calls).toHaveBeenCalledWith('saveCustomerPage', {
    open: true,
    message: 'Ask at the desk.',
  });
  expect(onChanged).toHaveBeenCalled();
});

it('keeps what was typed when the page is not saved, and says why', async () => {
  answers['saveCustomerPage'] = new Error('Email is not set up on this server.');
  answers['getCustomerPage'] = { ...settings, link: '', emails_on: false };
  show(<CustomerPageSettings onChanged={vi.fn()} />);
  expect(await screen.findByText('Nobody can be let in yet')).toBeTruthy();
  expect(screen.getByText('The page gets its address when you save it.')).toBeTruthy();
  const open = screen.getByRole('switch', { name: 'Let customers open their page' });
  fireEvent.click(open);
  fireEvent.click(screen.getByRole('button', { name: 'Save' }));
  expect(await screen.findByText('Email is not set up on this server.')).toBeTruthy();
  expect(open.getAttribute('aria-checked')).toBe('true');
});

it('replaces the address only after asking', async () => {
  show(<CustomerPageSettings onChanged={vi.fn()} />);
  fireEvent.click(await screen.findByRole('button', { name: 'New address' }));
  expect(calls).not.toHaveBeenCalledWith('replaceCustomerPageLink', {});
  fireEvent.click(screen.getByRole('button', { name: 'Make a new address' }));
  await waitFor(() => expect(calls).toHaveBeenCalledWith('replaceCustomerPageLink', {}));
});

it('shows the address and nothing to change to whoever is not an administrator', async () => {
  allowed.can = (permission) => permission !== 'customers:configure';
  show(<CustomerPageSettings onChanged={vi.fn()} />);
  expect(await screen.findByRole('button', { name: /^Copy/ })).toBeTruthy();
  expect(screen.queryByRole('switch')).toBeNull();
  expect(screen.queryByRole('button', { name: 'New address' })).toBeNull();
});

it('emails the link after naming the address it goes to', async () => {
  visits();
  show(<CustomerPageVisits customerId="c1" name="Mona" email="mona@example.com" />);
  expect(await screen.findByText('No link was sent yet.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Email the link' }));
  expect(screen.getByText(/^It goes to mona@example.com/)).toBeTruthy();
  visits({ visits: [sent] });
  fireEvent.click(screen.getByRole('button', { name: 'Send the link' }));
  const list = within(await screen.findByRole('list', { name: 'Links and visits' }));
  expect(calls).toHaveBeenCalledWith('sendCustomerPageLink', { customer_id: 'c1' });
  expect(list.getByText('Looking now')).toBeTruthy();
  expect(list.getByText('Asked for on the page')).toBeTruthy();
  expect(list.getByText(/Safari on iPhone/).textContent).toContain('41.0.0.9');

  visits({ visits: [{ ...sent, state: 'ended' }] });
  fireEvent.click(screen.getByRole('button', { name: 'End the visit' }));
  fireEvent.click(screen.getByRole('button', { name: 'End it' }));
  expect(await screen.findByText('Ended')).toBeTruthy();
  expect(calls).toHaveBeenCalledWith('endCustomerPageVisits', { customer_id: 'c1' });
  expect(screen.queryByRole('button', { name: 'End the visit' })).toBeNull();
});

it('says why no link can be sent', async () => {
  visits({ page_open: false });
  const view = show(<CustomerPageVisits customerId="c1" name="Mona" email="mona@example.com" />);
  expect(await screen.findByText(/^Your customer page is closed/)).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Email the link' })).toBeNull();
  view.unmount();

  resetErpResourcesForTests();
  visits();
  show(<CustomerPageVisits customerId="c1" name="Mona" email="" />);
  expect(await screen.findByText(/^Add an email address/)).toBeTruthy();
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Email the link' }).disabled).toBe(
    true,
  );
});
