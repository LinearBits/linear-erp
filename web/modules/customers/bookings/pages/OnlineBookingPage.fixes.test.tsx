// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { BookingPageSettings } from '../lib/onlineBooking';
import OnlineBookingPage from './OnlineBookingPage';

const settings: BookingPageSettings = {
  link: 'demo-salon',
  open: true,
  hours: [{ day: 1, from: '09:00', to: '17:00' }],
  staff_ids: ['e1'],
  service_ids: ['s1'],
  slot_minutes: 30,
  notice_hours: 2,
  days_ahead: 30,
  message: '',
  emails_on: false,
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key === 'fn:getBookingPage:') {
      return {
        data: settings,
        loading: false,
        error: null,
        lastError: null,
        reload: vi.fn(),
        mutateOptimistic: vi.fn(),
        updatedAt: Date.now(),
      };
    }
    if (key === 'entity:BookingService:online-booking') {
      return {
        data: { items: [{ id: 's1', name: 'Cut', duration_minutes: 30, price: 40 }], total: 1 },
        loading: false,
        error: null,
        reload: vi.fn(),
      };
    }
    if (key === 'entity:Employee:online-booking') {
      return {
        data: { items: [{ id: 'e1', full_name: 'Ada Lovelace' }], total: 1 },
        loading: false,
        error: null,
        reload: vi.fn(),
      };
    }
    return { data: undefined, loading: false, error: null, reload: vi.fn() };
  },
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));

vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { readonly children: ReactNode }) => <div>{children}</div>,
}));

vi.mock('@erp/components/Sheet', () => ({
  ConfirmDialog: () => null,
}));

afterEach(() => {
  cleanup();
});

describe('OnlineBookingPage numeric rule inputs', () => {
  it('clears blank numeric rule inputs to empty string instead of 0', () => {
    render(
      <MemoryRouter>
        <OnlineBookingPage />
      </MemoryRouter>,
    );
    const slotInput = screen.getByLabelText('Offer a time every (minutes)') as HTMLInputElement;
    const noticeInput = screen.getByLabelText('Notice (hours)') as HTMLInputElement;
    const daysInput = screen.getByLabelText('Days ahead') as HTMLInputElement;

    fireEvent.change(slotInput, { target: { value: '' } });
    fireEvent.change(noticeInput, { target: { value: '' } });
    fireEvent.change(daysInput, { target: { value: '' } });

    expect(slotInput.value).toBe('');
    expect(noticeInput.value).toBe('');
    expect(daysInput.value).toBe('');
  });
});
