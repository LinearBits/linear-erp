/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  data: undefined as unknown,
  error: null as string | null,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: mocks.data,
    error: mocks.error,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));

import { ErasedNotice, PrivacyRequestLink } from '@erp/components/PersonPrivacy';
import { ConsentSection } from './ConsentSection';

const answers = [
  {
    kind: 'marketing',
    granted: true,
    source: 'paper',
    recorded_by: 'Mona Adel',
    recorded_at: '2026-12-20T09:00:00Z',
  },
  {
    kind: 'marketing',
    granted: false,
    source: 'not_stated',
    recorded_at: '2026-11-02T09:00:00Z',
  },
];

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.data = undefined;
  mocks.error = null;
});

describe('Consent', () => {
  it('shows the current answer, how it was given and the earlier ones', () => {
    mocks.data = answers;
    render(<ConsentSection customerId="c1" record={{ id: 'c1', consent_marketing: true }} />);
    const list = screen.getByRole('list', { name: 'What they agreed to' });
    expect(within(list).getByText('Agreed')).toBeTruthy();
    expect(within(list).getByText('Not asked')).toBeTruthy();
    expect(within(list).getByText(/On a paper form · recorded by Mona Adel/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show every answer' }));
    expect(screen.getByText(/said no · .*Not stated how/)).toBeTruthy();
  });

  it('says when an answer is older than the history', () => {
    mocks.data = [];
    render(<ConsentSection customerId="c1" record={{ id: 'c1', consent_marketing: true }} />);
    expect(screen.getByText('Recorded before answers were dated.')).toBeTruthy();
  });

  it('records a new answer with how it was given', async () => {
    mocks.data = answers;
    mocks.call.mockResolvedValue({ consents: [] });
    render(<ConsentSection customerId="c1" record={{ id: 'c1', consent_marketing: true }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Record an answer' }));
    fireEvent.change(screen.getByLabelText('How they answered'), { target: { value: 'phone' } });
    fireEvent.click(screen.getByRole('button', { name: 'Record' }));
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith('recordCustomerConsent', {
      customer_id: 'c1',
      kind: 'marketing',
      granted: false,
      source: 'phone',
    });
  });

  it('takes no answer for somebody who was erased, and says so', () => {
    mocks.data = [];
    const record = { id: 'c1', anonymized_at: '2026-12-20T09:00:00Z' };
    render(
      <MemoryRouter>
        <ErasedNotice record={record} />
        <PrivacyRequestLink kind="customer" id="c1" record={record} />
        <ConsentSection customerId="c1" record={record} />
      </MemoryRouter>,
    );
    expect(screen.getByText(/Erased at their request/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Record an answer' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Privacy request' })).toBeNull();
  });
});
