/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  create: vi.fn(),
  row: undefined as Record<string, unknown> | undefined,
  preview: {} as Record<string, unknown>,
  progress: {} as Record<string, unknown>,
  mail: undefined as Record<string, unknown> | undefined,
  keys: [] as string[],
  denied: new Set<string>(),
  stale: '',
  reload: vi.fn(),
  invalidate: vi.fn(),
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
  invalidateErpResources: mocks.invalidate,
  useErpResource: (key: string | null) => ({
    data: !key
      ? undefined
      : key.startsWith('entity:')
        ? mocks.row
        : key.startsWith('customers:campaign-preview')
          ? mocks.preview
          : key.startsWith('customers:campaign-progress')
            ? mocks.progress
            : key.startsWith('customers:campaign-mail')
              ? mocks.mail
              : (mocks.keys.push(key),
                {
                  total: 1,
                  people: [
                    {
                      customer: { id: 'c1', full_name: 'Amal', email: 'amal@example.com' },
                      status: 'failed',
                      reason: 'The address does not exist.',
                      opened_at: '2026-03-02T09:00:00Z',
                    },
                  ],
                }),
    error: key?.startsWith('entity:') && !mocks.row ? 'gone' : null,
    lastError: mocks.stale && key?.startsWith(mocks.stale) ? 'Offline' : null,
    errorStatus: mocks.row ? null : 404,
    loading: false,
    reload: mocks.reload,
    updatedAt: null,
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: (p: { title: string; actions?: ReactNode; children: ReactNode }) => (
    <main>
      <h1>{p.title}</h1>
      {p.actions}
      {p.children}
    </main>
  ),
}));

import CampaignPage from './CampaignPage';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.row = undefined;
  mocks.mail = undefined;
  mocks.keys.length = 0;
  mocks.denied.clear();
  mocks.stale = '';
  mocks.progress = {};
  vi.useRealTimers();
});

const show = (row: Record<string, unknown> = {}, preview: Record<string, unknown> = {}) => {
  mocks.row = {
    id: 'm1',
    name: 'Spring',
    status: 'draft',
    segment_id: 's1',
    subject: 'New',
    message: 'Come and see',
    ...row,
  };
  mocks.preview = {
    members: 5,
    will_get: 3,
    no_consent: 2,
    no_email: 0,
    doubles: 0,
    mail_ready: true,
    per_day: 400,
    ...preview,
  };
  return render(
    <MemoryRouter initialEntries={['/erp/customers/campaign?id=m1']}>
      <CampaignPage />
    </MemoryRouter>,
  );
};
const button = (name: string) => screen.getByRole<HTMLButtonElement>('button', { name });
const press = (name: string) => act(async () => fireEvent.click(button(name)));

describe('An email campaign', () => {
  it('disables test and send when the audience could not refresh', () => {
    mocks.stale = 'customers:campaign-preview';
    show();
    expect(button('Send it').disabled).toBe(true);
    expect(button('Send me a test').disabled).toBe(true);
    expect(screen.getByText(/Could not refresh the audience/)).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('cancels a pending confirmation when publish access changes', async () => {
    const view = show();
    await press('Send it');
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    mocks.denied.add('customercampaign:publish');
    view.rerender(
      <MemoryRouter>
        <CampaignPage />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('refreshes the delivery list during polling and on demand', () => {
    vi.useFakeTimers();
    mocks.progress = { status: 'sending', people: { waiting: 2 }, unsubscribed: 0 };
    show({ status: 'sending' });
    act(() => vi.advanceTimersByTime(20_000));
    expect(mocks.reload).toHaveBeenCalledTimes(1);
    expect(mocks.invalidate).toHaveBeenCalledWith('customers:campaign-people:m1:');
    fireEvent.click(screen.getByRole('button', { name: /Refresh/ }));
    expect(mocks.reload).toHaveBeenCalledTimes(3);
    expect(mocks.invalidate).toHaveBeenCalledWith('customers:campaign-mail:m1:');
  });

  it('opens the delivery status list, searches this page and resets filters', () => {
    mocks.progress = { status: 'sent', people: { sent: 3, failed: 1 }, unsubscribed: 0 };
    show({ status: 'sent' });
    fireEvent.click(button('Not delivered · 1'));
    expect(mocks.keys.at(-1)).toBe('customers:campaign-people:m1:failed::0');
    const search = screen.getByRole('searchbox', { name: 'Search people on this page' });
    fireEvent.change(search, { target: { value: 'amal address' } });
    expect(screen.getByText('Amal')).toBeTruthy();
    fireEvent.change(search, { target: { value: 'missing' } });
    expect(screen.getByText('No matching people on this page')).toBeTruthy();
    fireEvent.click(button('Clear people filters'));
    expect(screen.getByText('Amal')).toBeTruthy();
    expect(mocks.keys.at(-1)).toBe('customers:campaign-people:m1:::0');
  });

  it('says who gets it and asks before it goes out', async () => {
    mocks.call.mockResolvedValue({ status: 'sending', waiting_for: '', people: { waiting: 3 } });
    show();
    expect(screen.getByText('3 people')).toBeTruthy();
    expect(screen.getByText('2 did not agree to offers')).toBeTruthy();
    await press('Send it');
    const dialog = screen.getByRole('alertdialog', { name: 'Send it to 3 people?' });
    expect(mocks.call).not.toHaveBeenCalled();
    await act(async () => fireEvent.click(within(dialog).getByRole('button', { name: 'Send it' })));
    expect(mocks.call).toHaveBeenCalledWith('startCampaign', { campaign_id: 'm1' });
  });

  it('cannot go out before the company has its own mail server or the words are there', () => {
    show({}, { mail_ready: false, mail_problem: 'Set up your own mail server.' });
    expect(screen.getByText('Set up your own mail server.')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Company email' })).toBeTruthy();
    expect(button('Send it').disabled).toBe(true);
    cleanup();
    show({ message: '' });
    expect(screen.getByText('Write the message.')).toBeTruthy();
    expect(button('Send me a test').disabled).toBe(true);
  });

  it('shows how far it got and why someone did not get it', async () => {
    mocks.progress = {
      status: 'sending',
      waiting_for: 'The number of mails you allow in a day is reached.',
      people: { sent: 7, waiting: 2, queued: 1, failed: 1 },
      unsubscribed: 1,
    };
    mocks.call.mockResolvedValue({ status: 'stopped', waiting_for: '', people: {} });
    show({ status: 'sending' });
    expect(screen.getByText('The number of mails you allow in a day is reached.')).toBeTruthy();
    expect(screen.getByText('The address does not exist.')).toBeTruthy();
    await press('Stop it');
    const dialog = screen.getByRole('alertdialog', { name: 'Stop this campaign?' });
    await act(async () => fireEvent.click(within(dialog).getByRole('button', { name: 'Stop it' })));
    expect(mocks.call).toHaveBeenCalledWith('stopCampaign', { campaign_id: 'm1' });
  });

  it('is written again from its words', async () => {
    mocks.progress = { status: 'sent', waiting_for: '', people: { sent: 1 }, unsubscribed: 0 };
    mocks.create.mockResolvedValue({ id: 'm2' });
    show({ status: 'sent' });
    await press('Use it again');
    expect(mocks.create).toHaveBeenCalledWith('CustomerCampaign', {
      name: 'Spring (copy)',
      subject: 'New',
      message: 'Come and see',
      segment_id: 's1',
      track_engagement: false,
    });
    cleanup();
    show({ status: 'sent', track_engagement: true, button_label: '', button_url: '' });
    await press('Use it again');
    expect(mocks.create).toHaveBeenLastCalledWith(
      'CustomerCampaign',
      expect.objectContaining({ track_engagement: true }),
    );
  });

  it('shows the email as the server wrote it, in a frame that runs nothing', () => {
    const html =
      '<html><body><p>Hi <strong>Customer name</strong></p><script>x()</script></body></html>';
    mocks.mail = { subject: 'New for Customer name', html, counted: true };
    const { container } = show({ message: '**Hi** <script>x()</script>', track_engagement: true });
    const frame = screen.getByTitle('The email as a customer gets it');
    expect(frame.tagName).toBe('IFRAME');
    expect(frame.getAttribute('sandbox')).toBe('');
    expect(frame.getAttribute('srcdoc')).toBe(html);
    expect(container.querySelector('script')).toBeNull();
    expect(container.textContent).not.toContain('x()');
    expect(screen.getByText('New for Customer name')).toBeTruthy();
    expect(screen.getByText(/Opens and clicks will be counted, but not for a test\./)).toBeTruthy();
  });

  it('falls back to the words as typed, never as HTML, and says when nothing is counted', () => {
    const { container } = show({ message: 'See <img src=x onerror=x()> **now**' });
    expect(screen.queryByTitle('The email as a customer gets it')).toBeNull();
    expect(screen.getByText('See <img src=x onerror=x()> **now**')).toBeTruthy();
    expect(container.querySelector('img')).toBeNull();
    expect(
      screen.getByText(/Opens and clicks will not be counted\. Edit the campaign/),
    ).toBeTruthy();
  });

  it('shows who opened it, who followed a link and which', async () => {
    mocks.progress = {
      status: 'sent',
      waiting_for: '',
      people: { sent: 8 },
      unsubscribed: 0,
      counted: true,
      opened: 4,
      clicked: 2,
      links: [
        { url: 'https://nile.example/shop', label: 'our shop', people: 2, clicks: 5 },
        { url: 'https://nile.example/blog', people: 0, clicks: 0 },
      ],
    };
    show({ status: 'sent', track_engagement: true });
    const tile = (label: string) =>
      screen.getByText(label, { selector: '.erp-stat *' }).closest('.erp-stat')!;
    expect(tile('Opened').textContent).toContain('4');
    expect(tile('Opened').textContent).toContain('About 50% of those sent. A rough count.');
    expect(tile('Followed a link').textContent).toContain('25% of those sent');
    const links = screen.getByRole('table', { name: 'Links of the email' });
    const rows = within(links).getAllByRole('row');
    expect(rows).toHaveLength(3);
    expect(rows[1]!.textContent).toContain('our shop');
    expect(rows[1]!.textContent).toContain('https://nile.example/shop');
    expect(rows[1]!.textContent).toContain('25% of those sent');
    expect(within(rows[1]!).getAllByRole('cell').at(-1)!.textContent).toBe('5');
    expect(within(links).queryByRole('link')).toBeNull();
    expect(screen.getByText(/Opens are a rough count/)).toBeTruthy();

    const people = screen.getByRole('table', { name: 'People of the campaign' });
    expect(within(people).getByRole('columnheader', { name: 'Opened' })).toBeTruthy();
    expect(within(people).getByRole('columnheader', { name: 'Followed a link' })).toBeTruthy();
    await act(async () =>
      fireEvent.change(screen.getByRole('combobox', { name: 'Opened or not' }), {
        target: { value: 'unopened' },
      }),
    );
    expect(mocks.keys.at(-1)).toBe('customers:campaign-people:m1::unopened:0');
  });

  it('shows no counts for a campaign that did not count', () => {
    mocks.progress = {
      status: 'sent',
      waiting_for: '',
      people: { sent: 8 },
      unsubscribed: 0,
      counted: false,
      opened: 0,
      clicked: 0,
      links: [],
    };
    show({ status: 'sent' });
    expect(screen.getByText('Sent', { selector: '.erp-stat *' })).toBeTruthy();
    expect(screen.queryByText('Opened', { selector: '.erp-stat *' })).toBeNull();
    expect(screen.queryByRole('table', { name: 'Links of the email' })).toBeNull();
    expect(screen.queryByRole('combobox', { name: 'Opened or not' })).toBeNull();
    const people = screen.getByRole('table', { name: 'People of the campaign' });
    expect(within(people).queryByRole('columnheader', { name: 'Opened' })).toBeNull();
    expect(screen.getByText(/Opens and clicks are not counted\./)).toBeTruthy();
    expect(mocks.keys.at(-1)).toBe('customers:campaign-people:m1:::0');
  });

  it('is not sent by who may only write it', () => {
    mocks.denied.add('customercampaign:publish');
    show();
    expect(screen.queryByRole('button', { name: 'Send it' })).toBeNull();
    expect(button('Send me a test')).toBeTruthy();
  });

  it('says when there is no such campaign', () => {
    render(
      <MemoryRouter initialEntries={['/erp/customers/campaign?id=m9']}>
        <CampaignPage />
      </MemoryRouter>,
    );
    expect(screen.getByText('This campaign was not found')).toBeTruthy();
  });
});
