// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { LayoutOccupancy, WaitingParty } from '../lib/floor';

const updateEntity = vi.fn((..._args: unknown[]) => Promise.resolve({}));
const createEntity = vi.fn((..._args: unknown[]) => Promise.resolve({}));
vi.mock('@erp-platform/api/client', () => ({
  createEntity: (...args: unknown[]) => createEntity(...args),
  updateEntity: (...args: unknown[]) => updateEntity(...args),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
const denied = new Set<string>();
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !denied.has(permission),
}));

import { WaitlistPanel } from './WaitlistPanel';

afterEach(() => {
  cleanup();
  denied.clear();
  updateEntity.mockClear();
  createEntity.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

const layout = (id: string, name: string, free: number): LayoutOccupancy => ({
  id,
  name,
  area: '',
  tables: 4,
  seatsPerTable: 0,
  holding: [],
  covers: 0,
  free,
  overbooked: false,
  dayBookings: 0,
  active: true,
});

const waiting: readonly WaitingParty[] = [
  {
    record: { id: 'w1', name: 'Ada', status: 'pending', party_size: 2 },
    party: 2,
    waitedMinutes: 5,
  },
];

function panel(occupancy: readonly LayoutOccupancy[], parties: readonly WaitingParty[] = waiting) {
  return (
    <MemoryRouter>
      <WaitlistPanel waiting={parties} occupancy={occupancy} onOpen={() => {}} />
    </MemoryRouter>
  );
}

describe('WaitlistPanel', () => {
  it('finds guests by name or formatted phone number and shows only parties that fit', () => {
    const parties = [
      { ...waiting[0]!, record: { ...waiting[0]!.record, contact_phone: '+1 (555) 010-1212' } },
      { record: { id: 'w2', name: 'Bo', contact_phone: 'invalid' }, party: 5, waitedMinutes: 4 },
    ];
    render(panel([{ ...layout('a', 'Bar', 2), seatsPerTable: 4 }], parties));
    expect(screen.getByRole('link', { name: 'Call Ada' }).getAttribute('href')).toBe(
      'tel:+15550101212',
    );
    expect(screen.queryByRole('link', { name: 'Call Bo' })).toBeNull();
    const search = screen.getByRole('searchbox', { name: 'Search waitlist' });
    fireEvent.change(search, { target: { value: '0101212' } });
    expect(screen.queryByRole('button', { name: 'Bo' })).toBeNull();
    fireEvent.change(search, { target: { value: 'bO' } });
    expect(screen.queryByRole('button', { name: 'Ada' })).toBeNull();
    fireEvent.click(screen.getByRole('switch', { name: 'Fits now' }));
    expect(screen.getByText('No matching parties.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByRole('button', { name: 'Bo' })).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Fits now' }));
    expect(screen.getByRole('button', { name: 'Ada' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Bo' })).toBeNull();
  });

  it('rejects fractional sizes and accepts only one submission while adding a party', async () => {
    render(panel([layout('a', 'Bar', 3)]));
    const size = screen.getByRole('textbox', { name: 'Party size' });
    const form = size.closest('form')!;
    fireEvent.change(size, { target: { value: '2.5' } });
    fireEvent.submit(form);
    expect(screen.getByText(/Use a whole number/)).toBeTruthy();
    expect(createEntity).not.toHaveBeenCalled();
    fireEvent.change(size, { target: { value: '3' } });
    await act(async () => {
      fireEvent.submit(form);
      fireEvent.submit(form);
    });
    expect(createEntity).toHaveBeenCalledTimes(1);
    expect(createEntity).toHaveBeenCalledWith(
      'Reservation',
      expect.objectContaining({ party_size: 3 }),
    );
  });

  it('seats at the layout shown when the one picked earlier fills up', async () => {
    const { rerender } = render(panel([layout('a', 'Bar', 3), layout('b', 'Patio', 1)]));
    const select = () => screen.getByRole<HTMLSelectElement>('combobox', { name: 'Table for Ada' });
    fireEvent.change(select(), { target: { value: 'b' } });
    expect(select().value).toBe('b');

    rerender(panel([layout('a', 'Bar', 3), layout('b', 'Patio', 0)]));
    expect(select().value).toBe('a');
    fireEvent.click(screen.getByRole('button', { name: 'Seat' }));
    await waitFor(() => expect(updateEntity).toHaveBeenCalledTimes(1));
    expect(updateEntity).toHaveBeenCalledWith('Reservation', 'w1', {
      table_layout_id: 'a',
      status: 'completed',
    });
  });

  it('seats a party in one save, so a refusal leaves it waiting with its message', async () => {
    updateEntity.mockRejectedValueOnce(
      new Error('a reservation can only be completed after it starts'),
    );
    const occupancy = [layout('a', 'Bar', 3)];
    const { rerender } = render(panel(occupancy));
    fireEvent.click(screen.getByRole('button', { name: 'Seat' }));
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toContain('a reservation can only be completed after it starts');
    expect(updateEntity).toHaveBeenCalledTimes(1);
    expect(updateEntity).toHaveBeenCalledWith('Reservation', 'w1', {
      table_layout_id: 'a',
      status: 'completed',
    });

    rerender(panel(occupancy));
    expect(screen.getByRole('alert')).toBe(alert);
    expect(screen.getByRole('button', { name: 'Seat' })).toBeTruthy();
  });

  it('moves focus to the next waiting party once one is seated', async () => {
    const bo: WaitingParty = {
      record: { id: 'w2', name: 'Bo', status: 'pending', party_size: 2 },
      party: 2,
      waitedMinutes: 2,
    };
    const occupancy = [layout('a', 'Bar', 3)];
    const { rerender } = render(panel(occupancy, [...waiting, bo]));
    const seat = screen.getAllByRole('button', { name: 'Seat' })[0]!;
    act(() => seat.focus());
    fireEvent.click(seat);
    await waitFor(() =>
      expect(updateEntity).toHaveBeenCalledWith('Reservation', 'w1', {
        table_layout_id: 'a',
        status: 'completed',
      }),
    );
    expect(document.activeElement).toBe(seat);

    rerender(panel(occupancy, [bo]));
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Bo' }));
  });

  it('moves focus to the waitlist heading when the last party is seated and nobody can be added', async () => {
    denied.add('reservations:create');
    const occupancy = [layout('a', 'Bar', 3)];
    const { rerender } = render(panel(occupancy));
    expect(screen.queryByRole('textbox', { name: 'Name' })).toBeNull();
    const seat = screen.getByRole('button', { name: 'Seat' });
    act(() => seat.focus());
    fireEvent.click(seat);
    await waitFor(() => expect(updateEntity).toHaveBeenCalledTimes(1));

    rerender(panel(occupancy, []));
    expect(screen.getByText('Nobody is waiting.')).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: /^Waitlist/ }));
  });

  it('keeps focus with the party when seating fails', async () => {
    updateEntity.mockRejectedValueOnce(new Error('No table is free there.'));
    render(panel([layout('a', 'Bar', 3)]));
    const seat = screen.getByRole('button', { name: 'Seat' });
    act(() => seat.focus());
    fireEvent.click(seat);
    expect(seat.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(seat);
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toContain('No table is free there.');
    expect(seat.getAttribute('aria-busy')).toBeNull();
    expect(alert.closest('li')?.contains(document.activeElement)).toBe(true);
  });

  it('keeps focus on Seat while seating runs, even when the last fitting table fills meanwhile', async () => {
    let finish = () => {};
    updateEntity.mockImplementationOnce(
      () => new Promise((resolve) => (finish = () => resolve({}))),
    );
    const { rerender } = render(panel([layout('a', 'Bar', 1)]));
    const seat = screen.getByRole('button', { name: 'Seat' });
    act(() => seat.focus());
    fireEvent.click(seat);
    expect(seat.getAttribute('aria-disabled')).toBe('true');

    rerender(panel([layout('a', 'Bar', 0)]));
    expect((seat as HTMLButtonElement).disabled).toBe(false);
    expect(seat.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(seat);

    await act(async () => finish());
    await waitFor(() => expect(seat.getAttribute('aria-busy')).toBeNull());
    expect((seat as HTMLButtonElement).disabled).toBe(true);
  });

  it('keeps a missing party size on its field, then readies the form for the next walk-in', async () => {
    render(panel([layout('a', 'Bar', 3)]));
    const size = screen.getByRole('textbox', { name: 'Party size' });
    fireEvent.change(size, { target: { value: '0' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(size.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(size);
    const hint = document.getElementById(size.getAttribute('aria-describedby') ?? '');
    expect(hint?.textContent).toBe('Enter how many are in the party.');
    expect(screen.getByRole('alert')).toBe(hint);

    fireEvent.change(size, { target: { value: '3' } });
    expect(size.getAttribute('aria-invalid')).toBeNull();
    const name = screen.getByRole('textbox', { name: 'Name' });
    fireEvent.change(name, { target: { value: 'Cy' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(document.activeElement).toBe(name));
    expect((name as HTMLInputElement).value).toBe('');
  });

  it("drops a failed add's message once the party size is the problem", async () => {
    createEntity.mockRejectedValueOnce(new Error('The server is away.'));
    render(panel([layout('a', 'Bar', 3)]));
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(screen.getByText('The server is away.')).toBeTruthy());

    const size = screen.getByRole('textbox', { name: 'Party size' });
    fireEvent.change(size, { target: { value: '' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(screen.queryByText('The server is away.')).toBeNull();
    expect(screen.getByRole('alert').textContent).toBe('Enter how many are in the party.');
  });
});
