// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { printElement } from '@erp/components/printFrame';
import { StaffBadgeCardSheet } from './StaffBadgeCardSheet';

vi.mock('@erp/components/printFrame', () => ({ printElement: vi.fn(() => true) }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('StaffBadgeCardSheet', () => {
  it('renders badge details on the left, live preview on the right, and prints the badge card', () => {
    render(
      <StaffBadgeCardSheet
        member={{
          id: 'm1',
          name: 'Omar Ali',
          role: 'cashier',
          badgeId: 'BADGE-9',
          active: true,
        }}
        onClose={vi.fn()}
      />,
    );

    const preview = screen.getByRole('region', { name: 'Print preview' });
    expect(within(preview).getByRole('img', { name: 'QR badge for Omar Ali' })).toBeTruthy();
    expect(within(preview).getByText('lb-badge:BADGE-9')).toBeTruthy();

    fireEvent.click(screen.getByRole('switch', { name: 'Show encoded payload' }));
    expect(within(preview).queryByText('lb-badge:BADGE-9')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Print badge' }));
    expect(printElement).toHaveBeenCalledWith(expect.any(HTMLElement), 'Omar Ali QR badge');
  });
});
