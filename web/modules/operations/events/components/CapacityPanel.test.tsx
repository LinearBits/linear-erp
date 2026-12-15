// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ComponentProps } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { attendance } from '../lib/attendance';
import { CapacityPanel } from './CapacityPanel';

afterEach(cleanup);

const types = [{ id: 'ga', name: 'General', quantity_available: 8 }];
const tickets = [
  { id: 't1', status: 'checked_in', ticket_type_id: 'ga' },
  { id: 't2', status: 'issued', ticket_type_id: 'ga' },
];

function renderPanel(props: Partial<ComponentProps<typeof CapacityPanel>> = {}) {
  return render(
    <MemoryRouter>
      <CapacityPanel
        eventId="ev1"
        attendance={attendance(tickets, types, 20)}
        loading={false}
        error={null}
        onRetry={() => undefined}
        counts={{ pending: false, error: null, onRetry: () => undefined }}
        {...props}
      />
    </MemoryRouter>,
  );
}

describe('CapacityPanel', () => {
  it('draws a meter per ticket type once both reads are in', () => {
    renderPanel();
    expect(screen.getByRole('meter', { name: 'The event' }).getAttribute('aria-valuetext')).toBe(
      '1 in · 2 sold of 20',
    );
    expect(screen.getByRole('meter', { name: 'General' })).toBeTruthy();
  });

  it('never shows the meters as nothing sold while the tickets are still loading', () => {
    renderPanel({
      attendance: attendance([], types, 20),
      counts: { pending: true, error: null, onRetry: () => undefined },
    });
    expect(screen.queryByRole('meter')).toBeNull();
    expect(screen.getByLabelText('Loading the ticket counts')).toBeTruthy();
  });

  it('says the counts failed instead of showing empty meters, without taking focus', () => {
    const retry = vi.fn();
    renderPanel({
      attendance: attendance([], types, 20),
      counts: { pending: false, error: 'Offline', onRetry: retry },
    });
    expect(screen.queryByRole('meter')).toBeNull();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('The ticket counts could not load');
    expect(alert.textContent).toContain('Offline');
    expect(document.activeElement).toBe(document.body);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(retry).toHaveBeenCalledTimes(1);
  });

  it('leaves the retry to the page when it offers one for the counts', () => {
    renderPanel({
      attendance: attendance([], types, 20),
      counts: { pending: false, error: 'Offline' },
    });
    expect(screen.getByRole('alert').textContent).toContain('The ticket counts could not load');
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull();
  });

  it('puts the ticket types failure first', () => {
    renderPanel({
      error: 'Types offline',
      counts: { pending: false, error: 'Offline', onRetry: () => undefined },
    });
    expect(screen.getByRole('alert').textContent).toContain('The ticket types could not load');
  });

  it('offers to add a ticket type to an event without any, whatever the counts', () => {
    renderPanel({
      attendance: attendance([], [], 0),
      counts: { pending: false, error: 'Offline', onRetry: () => undefined },
      addTypeHref: '/erp/events/ticket-types?new=1',
    });
    expect(screen.getByText('This event has no ticket type yet')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Add a ticket type' })).toBeTruthy();
  });
});
