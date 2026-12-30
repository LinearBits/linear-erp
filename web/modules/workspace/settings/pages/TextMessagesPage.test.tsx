// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import TextMessagesPage from './TextMessagesPage';

const state = vi.hoisted(() => ({ texts: {} as Record<string, unknown> }));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
}));
const call = vi.mocked(callErpFunction);

const SID = 'AC' + 'a'.repeat(32);
const account = {
  account_sid: SID,
  sender: '+15550100000',
  per_day: 200,
  order_texts: false,
  reply_url: 'https://shop.example.com/api/v1/public/text-replies/key123',
  takes_replies: true,
  checked_at: '2026-12-20T10:00:00Z',
  problem: '',
  sent_today: 3,
  stopped: 2,
};

beforeEach(() => {
  state.texts = { account: null };
  call.mockImplementation(async (name: string, payload?: unknown) => {
    if (name === 'saveCompanyText') {
      const sent = payload as { per_day: number; order_texts: boolean };
      state.texts = {
        account: { ...account, per_day: sent.per_day, order_texts: sent.order_texts },
      };
    }
    if (name === 'removeCompanyText') state.texts = { account: null };
    return state.texts;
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
      <TextMessagesPage />
    </MemoryRouter>,
  );
  await screen.findByText('What is used now');
};
const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string) =>
  act(async () => fireEvent.click(screen.getByRole('button', { name })));

describe('Text messages', () => {
  it('says nothing is texted, and takes a Twilio account after a test text', async () => {
    await show();
    expect(screen.getByText(/No text messages are sent/)).toBeTruthy();
    expect(screen.queryByText('Let customers stop the texts')).toBeNull();
    await press('Test and save');
    expect(screen.getByText(/starts with AC and has 34 characters/)).toBeTruthy();
    type('Account SID', ` ${SID} `);
    await press('Test and save');
    expect(screen.getByText('Enter the Auth Token of this account.')).toBeTruthy();
    type('Auth Token', '0123456789abcdef0123456789abcdef');
    type('Send from', '555 0100');
    await press('Test and save');
    expect(screen.getByText(/Twilio number with its country code/)).toBeTruthy();
    type('Send from', '+1 555 010 0000');
    type('Texts a day', '0');
    await press('Test and save');
    expect(screen.getByText('Enter a number from 1 to 10,000.')).toBeTruthy();
    type('Texts a day', '50');
    await press('Test and save');
    expect(screen.getByText('Enter your own mobile number for the test text.')).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith('saveCompanyText', expect.anything());
    type('Your mobile number', '(555) 010-3000');
    fireEvent.click(screen.getByRole('switch', { name: /Text guests about online orders/ }));
    await press('Test and save');
    expect(call).toHaveBeenCalledWith('saveCompanyText', {
      account_sid: SID,
      auth_token: '0123456789abcdef0123456789abcdef',
      sender: '+1 555 010 0000',
      per_day: 50,
      order_texts: true,
      test_to: '(555) 010-3000',
    });
    expect(await screen.findByText('Working')).toBeTruthy();
    expect((screen.getByLabelText('Auth Token') as HTMLInputElement).value).toBe('');
    expect((screen.getByLabelText('Address for answers') as HTMLInputElement).value).toBe(
      account.reply_url,
    );
  });

  it('changes the daily limit without a test text or the token', async () => {
    state.texts = { account };
    await show();
    expect(screen.getByText(/Sent today: 3 of 200/)).toBeTruthy();
    expect(screen.getByText(/asked you to stop, and get no texts: 2/)).toBeTruthy();
    expect(screen.getByText('Leave empty to keep the one you saved.')).toBeTruthy();
    type('Texts a day', '500');
    await press('Save');
    expect(call).toHaveBeenCalledWith('saveCompanyText', {
      account_sid: SID,
      auth_token: '',
      sender: '+15550100000',
      per_day: 500,
      order_texts: false,
      test_to: '',
    });
  });

  it('asks for the token and a test when the account or the sender changes', async () => {
    state.texts = { account };
    await show();
    type('Send from', '+15550100009');
    await press('Test and save');
    expect(screen.getByText('Enter your own mobile number for the test text.')).toBeTruthy();
    type('Account SID', 'AC' + 'b'.repeat(32));
    await press('Test and save');
    expect(screen.getByText('Enter the Auth Token of this account.')).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith('saveCompanyText', expect.anything());
  });

  it('shows why texts stopped going out, and what a sender name means for STOP', async () => {
    state.texts = {
      account: {
        ...account,
        sender: 'NileCafe',
        takes_replies: false,
        problem: 'Twilio did not accept the Account SID and Auth Token.',
      },
    };
    await show();
    expect(screen.getByText('Not working')).toBeTruthy();
    expect(screen.getByRole('alert').textContent).toContain('did not accept the Account SID');
    expect(screen.getByText(/nobody can answer a name/)).toBeTruthy();
    expect(screen.queryByLabelText('Address for answers')).toBeNull();
  });

  it('keeps what was typed when the test text fails', async () => {
    await show();
    type('Account SID', SID);
    type('Auth Token', '0123456789abcdef0123456789abcdef');
    type('Send from', '+15550100000');
    type('Your mobile number', '+15550103000');
    call.mockRejectedValueOnce(new Error('The test text was not sent, so nothing was saved.'));
    await press('Test and save');
    expect(screen.getByText('The test text was not sent, so nothing was saved.')).toBeTruthy();
    expect((screen.getByLabelText('Account SID') as HTMLInputElement).value).toBe(SID);
  });

  it('stops texting', async () => {
    state.texts = { account };
    await show();
    await press('Stop texting');
    const buttons = screen.getAllByRole('button', { name: 'Stop texting' });
    await act(async () => fireEvent.click(buttons[buttons.length - 1]!));
    expect(call).toHaveBeenCalledWith('removeCompanyText', {});
    expect(await screen.findByText(/No text messages are sent/)).toBeTruthy();
  });

  it('refreshes daily usage without losing edits and blocks stale saves until reset', async () => {
    state.texts = { account };
    await show();
    expect(screen.getByText(/197 remaining today/)).toBeTruthy();
    type('Texts a day', '500');
    state.texts = { account: { ...account, sent_today: 200 } };
    await press('Refresh');
    expect(screen.getByText(/Daily limit reached/)).toBeTruthy();
    expect(screen.getByDisplayValue('500')).toBeTruthy();
    state.texts = { account: { ...account, sender: 'NileCafe', takes_replies: false } };
    await press('Refresh');
    expect(screen.getByText(/The saved settings changed/)).toBeTruthy();
    await press('Save');
    expect(call).not.toHaveBeenCalledWith('saveCompanyText', expect.anything());
    await press('Discard edits');
    expect(screen.getByDisplayValue('NileCafe')).toBeTruthy();
    expect(screen.getByDisplayValue('200')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Copy reply webhook' })).toBeNull();
  });

  it('copies the reply address and clears credentials when switching accounts', async () => {
    state.texts = { account };
    await show();
    const copy = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    try {
      await press('Copy reply webhook');
      expect(copy).toHaveBeenCalledWith(account.reply_url);
    } finally {
      copy.mockRestore();
    }
    type('Auth Token', '0123456789abcdef0123456789abcdef');
    type('Account SID', 'AC' + 'c'.repeat(32));
    expect((screen.getByLabelText('Auth Token') as HTMLInputElement).value).toBe('');
    await press('Test and save');
    expect(document.activeElement).toBe(screen.getByLabelText('Auth Token'));
  });

  it('requires a test for sender name changes and validates the recipient and token', async () => {
    state.texts = { account: { ...account, sender: 'Nile Cafe', takes_replies: false } };
    await show();
    type('Send from', 'NileCafe');
    type('Your mobile number', 'invalid');
    await press('Test and save');
    expect(document.activeElement).toBe(screen.getByLabelText('Your mobile number'));
    type('Auth Token', 'too-short');
    await press('Test and save');
    expect(document.activeElement).toBe(screen.getByLabelText('Auth Token'));
    expect(call).not.toHaveBeenCalledWith('saveCompanyText', expect.anything());
  });

  it('sends one test on repeated submits and clears the recipient even when settings match', async () => {
    state.texts = { account };
    await show();
    type('Your mobile number', '+15550103000');
    const form = screen.getByLabelText('Your mobile number').closest('form')!;
    await act(async () => {
      fireEvent.submit(form);
      fireEvent.submit(form);
    });
    expect(call.mock.calls.filter(([name]) => name === 'saveCompanyText')).toHaveLength(1);
    expect((screen.getByLabelText('Your mobile number') as HTMLInputElement).value).toBe('');
    expect(screen.getByRole('button', { name: 'Save' })).toBeTruthy();
  });
});
