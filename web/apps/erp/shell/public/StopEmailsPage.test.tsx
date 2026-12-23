// @vitest-environment happy-dom
import { type ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { StopEmailsPage } from './StopEmailsPage';

const api = vi.hoisted(() => ({ fetchStopEmailsLink: vi.fn(), stopEmails: vi.fn() }));
vi.mock('@erp/platform/stopEmailsApi', () => api);
vi.mock('./PublicSiteFrame', () => ({
  PublicSiteFrame: ({ children }: { children: ReactNode }) => children,
  useErpPageTitle: () => undefined,
}));

const open = (hash: string) =>
  render(
    <MemoryRouter initialEntries={[`/erp/stop-emails#${hash}`]}>
      <StopEmailsPage />
    </MemoryRouter>,
  );

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it('stops the offers only when the reader says so', async () => {
  api.fetchStopEmailsLink.mockResolvedValue({ company: 'Nile', stopped: false });
  api.stopEmails
    .mockRejectedValueOnce(new Error('Please try again.'))
    .mockResolvedValue({ company: 'Nile', stopped: true });
  open('secret');
  const stop = await screen.findByRole('button', { name: 'Stop the offers' });
  expect(api.stopEmails).not.toHaveBeenCalled();
  await act(async () => fireEvent.click(stop));
  expect(screen.getByText('Please try again.')).toBeTruthy();
  await act(async () => fireEvent.click(stop));
  expect(api.stopEmails).toHaveBeenLastCalledWith('secret');
  expect(screen.getByText('Nile will not send you offers any more')).toBeTruthy();
});

it('says when the link is not valid, and what a test mail is', async () => {
  api.fetchStopEmailsLink.mockRejectedValue(new Error('This link is not valid any more.'));
  open('old');
  expect(await screen.findByText('This link is not valid any more.')).toBeTruthy();
  cleanup();
  api.fetchStopEmailsLink.mockClear();
  open('example');
  expect(screen.getByText('This was a test email')).toBeTruthy();
  expect(api.fetchStopEmailsLink).not.toHaveBeenCalled();
});
