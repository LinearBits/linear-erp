/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const cashierPinLogin = vi.fn();
const clockAtTill = vi.fn();
vi.mock('../lib/terminalAuth', () => ({
  cashierPinLogin: (...args: unknown[]) => cashierPinLogin(...args) as unknown,
  clockAtTill: (...args: unknown[]) => clockAtTill(...args) as unknown,
  fetchTerminalCashiers: vi.fn(),
}));

import { ErpApiError } from '@erp-platform/api/http';
import { signInProblem, TerminalLock } from './TerminalLock';

const staff = [
  {
    userId: 'u-karim',
    employeeId: 'e1',
    fullName: 'Karim Cashier',
    roleTier: 'cashier',
    role: 'cashier',
    roleName: '',
    badgeIds: ['7788001'],
    accessEndsAt: 0,
  },
  {
    userId: 'u-mona',
    employeeId: 'e2',
    fullName: 'Mona Manager',
    roleTier: 'supervisor',
    role: 'manager',
    roleName: 'Shift lead',
    badgeIds: [],
    accessEndsAt: 0,
  },
];
const onSignedIn = vi.fn();
const lock = (cashiers = staff) =>
  render(
    <TerminalLock
      register="Register 1"
      cashiers={cashiers}
      loading={false}
      problem={null}
      onRefresh={vi.fn()}
      onSignedIn={onSignedIn}
    />,
  );
const pinBox = () => screen.getByLabelText<HTMLInputElement>('PIN');
const unlock = () => screen.getByRole<HTMLButtonElement>('button', { name: /unlock/i });
const typePin = (pin: string) => fireEvent.change(pinBox(), { target: { value: pin } });

/** Keys as a badge reader sends them: a few milliseconds apart, then Enter. */
function scan(code: string) {
  [...code, 'Enter'].forEach((key, i) => {
    const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
    Object.defineProperty(event, 'timeStamp', { value: 1000 + i * 5 });
    fireEvent(pinBox(), event);
  });
}

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

describe('TerminalLock', () => {
  it('names a custom role by its own name and never shows a code', () => {
    lock();
    expect(screen.getByRole('radio', { name: /Mona Manager.*Shift lead/ })).toBeTruthy();
    expect(screen.getByRole('radio', { name: /Karim Cashier.*Cashier/ })).toBeTruthy();
  });

  it('needs a person and at least four digits', () => {
    lock();
    typePin('1234');
    expect(unlock().disabled).toBe(true);
    fireEvent.click(screen.getByRole('radio', { name: /Karim/ }));
    expect(pinBox().value).toBe('');
    typePin('123');
    expect(unlock().disabled).toBe(true);
    typePin('1234');
    expect(unlock().disabled).toBe(false);
  });

  it('picks the only cashier there is', async () => {
    cashierPinLogin.mockResolvedValue({ userId: 'u-karim' });
    lock(staff.slice(0, 1));
    typePin('1234');
    fireEvent.click(unlock());
    await waitFor(() =>
      expect(cashierPinLogin).toHaveBeenCalledWith({ pin: '1234', userId: 'u-karim' }),
    );
  });

  it('takes a scanned badge as the person, and still asks for the PIN', async () => {
    cashierPinLogin.mockResolvedValue({ userId: 'u-karim' });
    lock();
    fireEvent.click(screen.getByRole('radio', { name: /Mona/ }));
    typePin('77880');
    scan('7788001');
    expect(cashierPinLogin).not.toHaveBeenCalled();
    expect(pinBox().value).toBe('');
    expect(screen.getByRole('radio', { name: /Karim/, checked: true })).toBeTruthy();
    typePin('1234');
    fireEvent.click(unlock());
    await waitFor(() =>
      expect(cashierPinLogin).toHaveBeenCalledWith({ pin: '1234', badgeId: '7788001' }),
    );
    expect(onSignedIn).toHaveBeenCalledWith({ userId: 'u-karim' }, 'Karim Cashier', '1234');
  });

  it('clears a refused PIN and says what to do', async () => {
    cashierPinLogin.mockRejectedValue(new ErpApiError('invalid PIN', 401));
    lock();
    fireEvent.click(screen.getByRole('radio', { name: /Karim/ }));
    typePin('9999');
    fireEvent.click(unlock());
    expect(await screen.findByText('That PIN is not right. Check it and try again.')).toBeTruthy();
    expect(pinBox().value).toBe('');
    expect(onSignedIn).not.toHaveBeenCalled();
  });

  it.each([
    ['account temporarily locked', 403, /Too many wrong PINs/],
    ['PIN not enrolled', 400, /No PIN is set/],
    ['badge not recognized', 401, /badge is not known/],
    ['cashier is not assigned to this location or register', 403, /does not work at this register/],
    ['invalid PIN', 401, /PIN is not right/],
    ['PIN login is temporarily unavailable', 503, /temporarily unavailable/],
  ])('explains "%s"', (message, status, expected) => {
    expect(signInProblem(new ErpApiError(message, status))).toMatch(expected);
  });

  it('sends people to their name when Quick PIN is locked', () => {
    const locked = new ErpApiError('account temporarily locked', 403);
    expect(signInProblem(locked, true)).toMatch(/Pick your name instead/);
    expect(signInProblem(locked)).not.toMatch(/Pick your name/);
  });

  it('supports Quick PIN sign-in without picking a cashier first', async () => {
    cashierPinLogin.mockResolvedValue({ userId: 'u-karim' });
    render(
      <TerminalLock
        register="Register 1"
        registerId="reg-12345678"
        cashiers={staff}
        loading={false}
        problem={null}
        onRefresh={vi.fn()}
        onSignedIn={onSignedIn}
        quickPinEnabled
      />,
    );
    fireEvent.click(screen.getByRole('tab', { name: /Quick PIN/ }));
    typePin('4821');
    fireEvent.click(unlock());
    await waitFor(() => expect(cashierPinLogin).toHaveBeenCalledWith({ pin: '4821' }));
    expect(onSignedIn).toHaveBeenCalledWith({ userId: 'u-karim' }, 'Karim Cashier', '4821');
  });

  it('toggles PIN visibility and parses lb-badge QR payloads', () => {
    lock();
    fireEvent.click(screen.getByRole('button', { name: 'Show PIN' }));
    expect(pinBox().type).toBe('text');
    fireEvent.click(screen.getByRole('button', { name: 'Hide PIN' }));
    expect(pinBox().type).toBe('password');
    fireEvent.click(screen.getByRole('tab', { name: /Badge/ }));
    fireEvent.change(screen.getByLabelText('Badge number'), {
      target: { value: 'lb-badge:7788001' },
    });
    expect(screen.getByRole('radio', { name: /Karim/, checked: true })).toBeTruthy();
  });
});

describe('Clocking in at the locked till', () => {
  const clockIn = () => screen.getByRole<HTMLButtonElement>('button', { name: 'Clock in' });
  const show = (offline = false) =>
    render(
      <TerminalLock
        register="Register 1"
        cashiers={staff}
        loading={false}
        problem={null}
        onRefresh={vi.fn()}
        onSignedIn={onSignedIn}
        clockEnabled
        offline={offline}
      />,
    );

  it('clocks the person in, says so, and leaves the till locked', async () => {
    clockAtTill.mockResolvedValue({
      userId: 'u-karim',
      clockIn: '2026-12-22T09:02:00Z',
      clockOut: null,
    });
    show();
    expect(clockIn().disabled).toBe(true);
    fireEvent.click(screen.getByRole('radio', { name: /Karim/ }));
    typePin('1234');
    fireEvent.click(clockIn());
    await waitFor(() => expect(screen.getByText(/Karim Cashier clocked in at/)).toBeTruthy());
    expect(clockAtTill).toHaveBeenCalledWith('in', { pin: '1234', userId: 'u-karim' });
    expect(onSignedIn).not.toHaveBeenCalled();
    expect(pinBox().value).toBe('');
    expect(clockIn().disabled).toBe(true);
  });

  it('clocks out by badge and says how long the shift was', async () => {
    clockAtTill.mockResolvedValue({
      userId: 'u-karim',
      clockIn: '2026-12-22T09:00:00Z',
      clockOut: '2026-12-22T17:03:00Z',
    });
    show();
    scan('7788001');
    typePin('1234');
    fireEvent.click(screen.getByRole('button', { name: 'Clock out' }));
    await waitFor(() =>
      expect(screen.getByText(/clocked out at .*, after 8 h 3 min/)).toBeTruthy(),
    );
    expect(clockAtTill).toHaveBeenCalledWith('out', { pin: '1234', badgeId: '7788001' });
  });

  it('shows the reason the clock was refused, not a PIN problem', async () => {
    clockAtTill.mockRejectedValue(new ErpApiError('You are already clocked in.', 409));
    show();
    fireEvent.click(screen.getByRole('radio', { name: /Karim/ }));
    typePin('1234');
    fireEvent.click(clockIn());
    await waitFor(() => expect(screen.getByText('You are already clocked in.')).toBeTruthy());
  });

  it('needs a connection, and says so', () => {
    show(true);
    fireEvent.click(screen.getByRole('radio', { name: /Karim/ }));
    typePin('1234');
    expect(clockIn().disabled).toBe(true);
    expect(screen.getByText('Clocking in and out needs a connection.')).toBeTruthy();
  });

  it('is not offered when the HR app is off', () => {
    lock();
    expect(screen.queryByRole('button', { name: 'Clock in' })).toBeNull();
  });

  it('switches from Quick PIN to badge mode when a wedge badge scan arrives', async () => {
    cashierPinLogin.mockResolvedValue({ userId: 'u-karim' });
    render(
      <TerminalLock
        register="Register 1"
        cashiers={staff}
        loading={false}
        problem={null}
        onRefresh={vi.fn()}
        onSignedIn={onSignedIn}
        quickPinEnabled
      />,
    );
    fireEvent.click(screen.getByRole('tab', { name: /Quick PIN/ }));
    scan('7788001');
    typePin('1234');
    fireEvent.click(unlock());
    await waitFor(() =>
      expect(cashierPinLogin).toHaveBeenCalledWith({ pin: '1234', badgeId: '7788001' }),
    );
  });
});
