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
  denied: new Set<string>(),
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
      : key.startsWith('entity:')
        ? mocks.row
        : key.startsWith('customers:campaign-preview')
          ? mocks.preview
          : key.startsWith('customers:campaign-progress')
            ? mocks.progress
            : {
                total: 1,
                people: [
                  {
                    customer: { id: 'c1', full_name: 'Amal', email: 'amal@example.com' },
                    status: 'failed',
                    reason: 'The address does not exist.',
                  },
                ],
              },
    error: key?.startsWith('entity:') && !mocks.row ? 'gone' : null,
    errorStatus: mocks.row ? null : 404,
    loading: false,
    reload: vi.fn(),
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
  mocks.denied.clear();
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
    });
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
