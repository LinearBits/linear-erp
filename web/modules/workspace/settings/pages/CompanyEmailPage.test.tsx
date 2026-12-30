// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import CompanyEmailPage from './CompanyEmailPage';

const state = vi.hoisted(() => ({ mail: {} as Record<string, unknown> }));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
}));
const call = vi.mocked(callErpFunction);

const account = {
  host: 'smtp.nile.example.com',
  port: 587,
  username: 'shop',
  from_address: 'hello@nile.example.com',
  campaign_per_day: 400,
  checked_at: '2026-12-20T10:00:00Z',
  problem: '',
};

beforeEach(() => {
  state.mail = { account: null, shared_mail: true };
  call.mockImplementation(async (name: string) => {
    if (name === 'saveCompanyMail') state.mail = { account, shared_mail: true };
    if (name === 'removeCompanyMail') state.mail = { account: null, shared_mail: true };
    return state.mail;
  });
});
afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  vi.clearAllMocks();
});

const show = async () => {
  render(
    <MemoryRouter>
      <CompanyEmailPage />
    </MemoryRouter>,
  );
  await screen.findByText('What is used now');
};
const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string) =>
  act(async () => fireEvent.click(screen.getByRole('button', { name })));

describe('Company email', () => {
  it('focuses the first malformed field and prevents invalid credentials or limits from being tested', async () => {
    await show();
    type('Mail server', 'https://smtp.example.com:587');
    await press('Test and save');
    expect(document.activeElement).toBe(screen.getByLabelText('Mail server'));
    type('Mail server', 'smtp.example.com');
    type('Password', 'demo');
    await press('Test and save');
    expect(document.activeElement).toBe(screen.getByLabelText('User name'));
    type('User name', 'orders');
    type('Password', 'demo');
    type('Send from', 'sales..team@example.com');
    await press('Test and save');
    expect(document.activeElement).toBe(screen.getByLabelText('Send from'));
    type('Send from', 'sales@example.com');
    type('Campaign mails a day', '1e3');
    await press('Test and save');
    expect(document.activeElement).toBe(screen.getByLabelText('Campaign mails a day'));
    expect(call.mock.calls.filter(([name]) => name === 'saveCompanyMail')).toHaveLength(0);
  });

  it('reveals only the typed password and clears it on a different server or user', async () => {
    state.mail = { account, shared_mail: true };
    await show();
    type('Password', 'demo');
    const password = screen.getByLabelText('Password');
    await press('Show password');
    expect(password).toHaveProperty('type', 'text');
    await press('Hide password');
    expect(password).toHaveProperty('type', 'password');
    type('Mail server', 'smtp.other.example.com');
    expect(password).toHaveProperty('value', '');
    type('Password', 'demo');
    type('User name', 'another');
    expect(password).toHaveProperty('value', '');
    await press('Discard changes');
    expect(screen.getByLabelText('Mail server')).toHaveProperty('value', account.host);
    expect(screen.getByLabelText('User name')).toHaveProperty('value', account.username);
    expect(screen.getByRole('button', { name: 'Test again' })).toBeTruthy();
  });

  it('retains a draft when refreshed settings change and blocks testing until it is reset', async () => {
    state.mail = { account, shared_mail: true };
    await show();
    type('Campaign mails a day', '500');
    state.mail = { account: { ...account, campaign_per_day: 300 }, shared_mail: true };
    await press('Refresh');
    expect(screen.getByLabelText('Campaign mails a day')).toHaveProperty('value', '500');
    expect(screen.getByRole('button', { name: 'Test and save' })).toHaveProperty('disabled', true);
    expect(screen.getByText(/saved settings changed/)).toBeTruthy();
    await press('Discard changes');
    expect(screen.getByLabelText('Campaign mails a day')).toHaveProperty('value', '300');
    expect(screen.getByRole('button', { name: 'Test again' })).toHaveProperty('disabled', false);
  });

  it('uses the returned saved account once even when the test timestamp is unchanged', async () => {
    state.mail = { account, shared_mail: true };
    await show();
    type('Password', 'demo');
    type('Campaign mails a day', '600');
    const form = screen.getByLabelText('Password').closest('form')!;
    await act(async () => {
      fireEvent.submit(form);
      fireEvent.submit(form);
    });
    expect(call.mock.calls.filter(([name]) => name === 'saveCompanyMail')).toHaveLength(1);
    expect(screen.getByLabelText('Password')).toHaveProperty('value', '');
    expect(screen.getByLabelText('Campaign mails a day')).toHaveProperty('value', '400');
    expect(screen.getByRole('button', { name: 'Test again' })).toBeTruthy();
  });

  it('says where mail leaves from and takes a server after a test', async () => {
    await show();
    expect(screen.getByText(/shared address of this system/)).toBeTruthy();
    await press('Test and save');
    expect(screen.getByText('Enter the name of the mail server.')).toBeTruthy();
    type('Mail server', ' smtp.nile.example.com ');
    type('User name', 'shop');
    await press('Test and save');
    expect(screen.getByText('Enter the password for this server.')).toBeTruthy();
    type('Password', 'secret');
    type('Send from', 'hello@nile.example.com');
    type('Campaign mails a day', '0');
    await press('Test and save');
    expect(screen.getByText('Enter a number from 1 to 100,000.')).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith('saveCompanyMail', expect.anything());
    type('Campaign mails a day', '250');
    await press('Test and save');
    expect(call).toHaveBeenCalledWith('saveCompanyMail', {
      host: 'smtp.nile.example.com',
      port: 587,
      username: 'shop',
      password: 'secret',
      from_address: 'hello@nile.example.com',
      campaign_per_day: 250,
    });
    expect(await screen.findByText('Working')).toBeTruthy();
    expect((screen.getByLabelText('Password') as HTMLInputElement).value).toBe('');
  });

  it('shows why the server stopped working and asks for the password of a new one', async () => {
    state.mail = {
      account: {
        ...account,
        problem: 'The mail server did not accept the user name and password.',
      },
      shared_mail: true,
    };
    await show();
    expect(screen.getByRole('alert').textContent).toContain('did not accept the user name');
    expect(screen.getByText('Leave empty to keep the one you saved.')).toBeTruthy();
    type('Mail server', 'smtp.other.example.com');
    await press('Test and save');
    expect(screen.getByText('Enter the password for this server.')).toBeTruthy();
  });

  it('keeps what was typed when the test fails', async () => {
    await show();
    type('Mail server', 'smtp.nile.example.com');
    type('Send from', 'hello@nile.example.com');
    call.mockRejectedValueOnce(new Error('The mail server could not be reached.'));
    await press('Test and save');
    expect(screen.getByText('The mail server could not be reached.')).toBeTruthy();
    expect((screen.getByLabelText('Mail server') as HTMLInputElement).value).toBe(
      'smtp.nile.example.com',
    );
  });

  it('goes back to the shared address', async () => {
    state.mail = { account, shared_mail: true };
    await show();
    await press('Stop using it');
    const buttons = screen.getAllByRole('button', { name: 'Stop using it' });
    await act(async () => fireEvent.click(buttons[buttons.length - 1]!));
    expect(call).toHaveBeenCalledWith('removeCompanyMail', {});
    expect(await screen.findByText(/shared address of this system/)).toBeTruthy();
  });
});
