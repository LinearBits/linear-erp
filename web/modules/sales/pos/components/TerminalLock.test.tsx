/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const cashierPinLogin = vi.fn();
vi.mock('../lib/terminalAuth', () => ({
  cashierPinLogin: (...args: unknown[]) => cashierPinLogin(...args) as unknown,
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
  },
  {
    userId: 'u-mona',
    employeeId: 'e2',
    fullName: 'Mona Manager',
    roleTier: 'supervisor',
    role: 'manager',
    roleName: 'Shift lead',
    badgeIds: [],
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
    ['badge not recognised', 401, /badge is not known/],
    ['cashier is not assigned to this location or register', 403, /does not work at this register/],
    ['invalid PIN', 401, /PIN is not right/],
    ['PIN login is temporarily unavailable', 503, /temporarily unavailable/],
  ])('explains "%s"', (message, status, expected) => {
    expect(signInProblem(new ErpApiError(message, status))).toMatch(expected);
  });
});
