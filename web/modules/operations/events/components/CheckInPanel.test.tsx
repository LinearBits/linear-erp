// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const callErpFunction = vi.fn();
const listEntities = vi.fn();
const invalidateErpResources = vi.fn();
const failing = new Set<string>();
const cached = new Map<string, unknown>();
const rereading = new Set<string>();
const reloads = new Map<string, ReturnType<typeof vi.fn>>();
const reloadOf = (key: string) => {
  const existing = reloads.get(key);
  if (existing) return existing;
  const fresh = vi.fn();
  reloads.set(key, fresh);
  return fresh;
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: (...args: unknown[]) => invalidateErpResources(...args),
  useErpResource: (key: string | null) => {
    const failed = key !== null && failing.has(key);
    return {
      data: key && !failed ? (cached.get(key) ?? { items: [], total: 0 }) : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: key !== null && rereading.has(key),
      updatedAt: null,
      reload: key ? reloadOf(key) : vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
  listEntities: (...args: unknown[]) => listEntities(...args),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'USD' }));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));

import { CheckInPanel } from './CheckInPanel';

afterEach(() => {
  cleanup();
  failing.clear();
  cached.clear();
  rereading.clear();
  reloads.clear();
  callErpFunction.mockReset();
  listEntities.mockReset();
  invalidateErpResources.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

const issued = (status = 'issued') => ({
  id: 'k1',
  ticket_code: 'ABC123',
  event_id: 'e1',
  name: 'Ana Ruiz',
  status,
});

function renderPanel() {
  render(
    <MemoryRouter>
      <CheckInPanel canCheckIn eventId="e1" />
    </MemoryRouter>,
  );
  return screen.getByRole<HTMLInputElement>('textbox', { name: 'Ticket code' });
}

function scan(code: HTMLInputElement, value: string) {
  code.focus();
  fireEvent.change(code, { target: { value } });
  fireEvent.submit(code.closest('form')!);
}

describe('CheckInPanel', () => {
  it('looks up a ticket by holder and requires a separate check-in action', () => {
    cached.set('entity:IssuedTicket:holder:e1:Ana', { items: [issued()], total: 1 });
    cached.set('entity:IssuedTicket:code:ABC123', { items: [issued()], total: 1 });
    renderPanel();
    fireEvent.click(screen.getByText('Find by holder name'));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Ticket holder' }), {
      target: { value: 'Ana' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Search' }));
    fireEvent.click(screen.getByRole('button', { name: /Ana Ruiz · ABC123/ }));
    expect(screen.getByText('Ana Ruiz')).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('retries a failed scan as a manual lookup without automatically redeeming it', async () => {
    listEntities.mockRejectedValue(new Error('Offline'));
    cached.set('entity:IssuedTicket:code:ABC123', { items: [issued()], total: 1 });
    const code = renderPanel();
    scan(code, 'ABC123');
    fireEvent.click(await screen.findByRole('button', { name: 'Look up ABC123 again' }));
    expect(screen.getByText('Ana Ruiz')).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('explains a missing code on manual lookup', () => {
    const code = renderPanel();
    fireEvent.click(screen.getByRole('switch', { name: 'Admit on scan' }));
    scan(code, 'UNKNOWN');
    expect(screen.getByText('No ticket has this code.')).toBeTruthy();
  });

  it('keeps the reason for a refusal after the next scan', async () => {
    listEntities.mockResolvedValueOnce({ items: [issued('checked_in')], total: 1 });
    listEntities.mockResolvedValueOnce({ items: [issued()], total: 1 });
    const code = renderPanel();
    scan(code, 'ABC123');
    await screen.findByText(/^Refused Ana Ruiz/);
    scan(code, 'ABC123');
    await screen.findByText(/^Admitted Ana Ruiz/);
    expect(screen.getByRole('list', { name: 'Recent at the door' }).textContent).toContain(
      'Already checked in.',
    );
  });

  it('admits a valid code on scan and leaves the field ready for the next one', async () => {
    listEntities.mockResolvedValue({ items: [issued()], total: 1 });
    callErpFunction.mockResolvedValue(null);
    const code = renderPanel();
    scan(code, ' ABC123 ');
    await waitFor(() => expect(screen.getByText(/^Admitted Ana Ruiz/)).toBeTruthy());
    expect(listEntities).toHaveBeenCalledWith(
      'IssuedTicket',
      expect.objectContaining({ filter: { ticket_code: 'ABC123' } }),
    );
    expect(callErpFunction).toHaveBeenCalledWith('redeemTicket', { id: 'k1' });
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:IssuedTicket:');
    expect(code.value).toBe('');
    expect(document.activeElement).toBe(code);
  });

  it('keeps the next code typed while the last ticket is still being checked in', async () => {
    listEntities.mockResolvedValue({ items: [issued()], total: 1 });
    let admit = () => {};
    callErpFunction.mockReturnValue(
      new Promise<null>((resolve) => {
        admit = () => resolve(null);
      }),
    );
    const code = renderPanel();
    scan(code, 'ABC123');
    await waitFor(() => expect(callErpFunction).toHaveBeenCalled());
    fireEvent.change(code, { target: { value: 'XYZ789' } });
    admit();
    await waitFor(() => expect(screen.getByText(/^Admitted Ana Ruiz/)).toBeTruthy());
    expect(code.value).toBe('XYZ789');
  });

  it('admits a code scanned while the last ticket is still being checked in, next', async () => {
    listEntities.mockImplementation(
      (_entity: string, params: { filter: { ticket_code: string } }) => {
        const first = params.filter.ticket_code === 'ABC123';
        const ticket = first
          ? issued()
          : { ...issued(), id: 'k2', ticket_code: 'XYZ789', name: 'Bo Chen' };
        return Promise.resolve({ items: [ticket], total: 1 });
      },
    );
    let admit = () => {};
    callErpFunction
      .mockReturnValueOnce(
        new Promise<null>((resolve) => {
          admit = () => resolve(null);
        }),
      )
      .mockResolvedValue(null);
    const code = renderPanel();
    scan(code, 'ABC123');
    await waitFor(() => expect(callErpFunction).toHaveBeenCalledTimes(1));
    fireEvent.change(code, { target: { value: 'XYZ789' } });
    fireEvent.click(screen.getByRole('button', { name: 'Admit' }));
    expect(code.value).toBe('');
    expect(listEntities).toHaveBeenCalledTimes(1);
    admit();
    await waitFor(() => expect(screen.getByText(/^Admitted Bo Chen/)).toBeTruthy());
    expect(callErpFunction.mock.calls).toEqual([
      ['redeemTicket', { id: 'k1' }],
      ['redeemTicket', { id: 'k2' }],
    ]);
    expect(listEntities).toHaveBeenLastCalledWith(
      'IssuedTicket',
      expect.objectContaining({ filter: { ticket_code: 'XYZ789' } }),
    );
  });

  it('holds Check in while a ticket looked up before is being read again', () => {
    const key = 'entity:IssuedTicket:code:ABC123';
    cached.set(key, { items: [issued()], total: 1 });
    rereading.add(key);
    const code = renderPanel();
    fireEvent.click(screen.getByRole('switch', { name: 'Admit on scan' }));
    scan(code, 'ABC123');
    const checkIn = () =>
      screen
        .getAllByRole<HTMLButtonElement>('button', { name: 'Check in' })
        .find((button) => button.dataset['variant'] === 'good');
    expect(checkIn()?.disabled).toBe(true);
    rereading.delete(key);
    fireEvent.change(code, { target: { value: 'A' } });
    expect(checkIn()?.disabled).toBe(false);
  });

  it('finds a code typed in lower case, as codes are issued in capitals', async () => {
    listEntities.mockResolvedValue({ items: [issued()], total: 1 });
    callErpFunction.mockResolvedValue(null);
    const code = renderPanel();
    scan(code, 'abc123');
    await waitFor(() => expect(screen.getByText(/^Admitted Ana Ruiz/)).toBeTruthy());
    expect(listEntities).toHaveBeenCalledWith(
      'IssuedTicket',
      expect.objectContaining({ filter: { ticket_code: 'ABC123' } }),
    );
  });

  it('refuses a used ticket on scan without checking it in', async () => {
    listEntities.mockResolvedValue({ items: [issued('checked_in')], total: 1 });
    const code = renderPanel();
    scan(code, 'ABC123');
    await waitFor(() =>
      expect(screen.getByText(/^Refused Ana Ruiz/).textContent).toContain('Already checked in.'),
    );
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('says quietly that a scan could not be looked up, keeping the code field focused', async () => {
    listEntities.mockRejectedValue(new Error('Offline'));
    const code = renderPanel();
    scan(code, 'ABC123');
    await waitFor(() => expect(screen.getByText('Offline')).toBeTruthy());
    expect(screen.queryByRole('alert')).toBeNull();
    expect(document.activeElement).toBe(code);
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toBe('Offline'),
    );
  });

  it('shows a failed manual lookup with a retry, keeping the code field focused', () => {
    failing.add('entity:IssuedTicket:code:ABC123');
    const code = renderPanel();
    fireEvent.click(screen.getByRole('switch', { name: 'Admit on scan' }));
    expect(screen.getByRole('button', { name: 'Find' })).toBeTruthy();
    scan(code, 'ABC123');
    expect(listEntities).not.toHaveBeenCalled();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not look the ticket up');
    expect(alert.textContent).toContain('Offline');
    expect(document.activeElement).toBe(code);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads.get('entity:IssuedTicket:code:ABC123')).toHaveBeenCalledTimes(1);
  });
});
