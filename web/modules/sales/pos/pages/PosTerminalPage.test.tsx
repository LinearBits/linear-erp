/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const verifyTerminal = vi.fn();
const claimPairingCode = vi.fn();
const fetchTerminalCashiers = vi.fn();
const cashierPinLogin = vi.fn();
const cashierLogout = vi.fn();
const refreshCashierSession = vi.fn();
const fetchErpHostContext = vi.fn();
const connectPosTerminalSession = vi.fn();
const clearPosTerminalSession = vi.fn();
const updatePosTerminalBearerToken = vi.fn();
const toastPush = vi.fn();

vi.mock('../lib/terminalAuth', () => ({
  verifyTerminal: (...args: unknown[]) => verifyTerminal(...args),
  claimPairingCode: (...args: unknown[]) => claimPairingCode(...args),
  fetchTerminalCashiers: (...args: unknown[]) => fetchTerminalCashiers(...args),
  cashierPinLogin: (...args: unknown[]) => cashierPinLogin(...args),
  cashierLogout: (...args: unknown[]) => cashierLogout(...args),
  refreshCashierSession: (...args: unknown[]) => refreshCashierSession(...args),
}));

vi.mock('@erp/platform/bridgeApi', () => ({
  fetchErpHostContext: (...args: unknown[]) => fetchErpHostContext(...args),
}));

vi.mock('@erp-platform/api/session', () => ({
  connectPosTerminalSession: (...args: unknown[]) => connectPosTerminalSession(...args),
  clearPosTerminalSession: (...args: unknown[]) => clearPosTerminalSession(...args),
  updatePosTerminalBearerToken: (...args: unknown[]) => updatePosTerminalBearerToken(...args),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
}));

vi.mock('../components/GiftCardSale', () => ({
  useOnline: () => true,
}));

vi.mock('../lib/usePosPwaInstall', () => ({
  usePosPwaInstall: () => ({
    canPromptInstall: true,
    installed: false,
    promptInstall: vi.fn(),
  }),
}));

vi.mock('./SellPage', () => ({
  default: () => <div data-testid="mock-sell-page">Active POS Till</div>,
}));

const stableToast = { push: toastPush };

vi.mock('@linearbits/sdk/ui', async () => {
  const actual = await vi.importActual<typeof import('@linearbits/sdk/ui')>('@linearbits/sdk/ui');
  return {
    ...actual,
    useToast: () => stableToast,
  };
});

import { ErpApiError } from '@erp-platform/api/http';
import PosTerminalPage from './PosTerminalPage';

beforeEach(() => {
  vi.clearAllMocks();
  fetchErpHostContext.mockResolvedValue({
    matched: true,
    tenantId: 't-1',
    tenantName: 'Alpha Roastery',
    host: 'alpha-roastery',
  });
});

afterEach(() => {
  cleanup();
});

describe('PosTerminalPage', () => {
  it('never asks a paired till to pair again when the server cannot be reached', async () => {
    verifyTerminal.mockRejectedValueOnce(new Error('Network error'));
    verifyTerminal.mockResolvedValue({
      deviceId: 'dev-1',
      registerId: 'reg-dt-1',
      registerName: 'Downtown Till 1',
      tenantId: 't-1',
      companyId: 'c-1',
    });
    fetchTerminalCashiers.mockResolvedValue([]);
    render(<PosTerminalPage />);
    expect(await screen.findByText('This till cannot reach the server')).toBeTruthy();
    expect(screen.queryByPlaceholderText('1234 5678')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('heading', { name: 'Downtown Till 1' })).toBeTruthy();
  });

  it('pairs an unpaired shop device, lists eligible cashiers, unlocks till, and locks without unpairing', async () => {
    verifyTerminal.mockResolvedValue(null);
    claimPairingCode.mockResolvedValueOnce({
      deviceId: 'dev-1',
      registerId: 'reg-dt-1',
      registerName: 'Downtown Till 1',
      warehouseId: 'wh-dt',
      tenantId: 't-1',
      companyId: 'c-1',
      expiresAt: 9999999999,
    });
    fetchTerminalCashiers.mockResolvedValue([
      {
        userId: 'u-dana',
        employeeId: 'emp-dana',
        fullName: 'Dana Downtown',
        roleTier: 'cashier',
        badgeIds: ['BADGE-1'],
      },
      {
        userId: 'u-fadi',
        employeeId: 'emp-fadi',
        fullName: 'Fadi Float',
        roleTier: 'cashier',
        badgeIds: [],
      },
    ]);
    cashierPinLogin.mockResolvedValueOnce({
      sessionToken: 'jwt-dana',
      expiresAt: 9999999999,
      userId: 'u-dana',
      roleTier: 'cashier',
      registerId: 'reg-dt-1',
      companyId: 'c-1',
      permissions: { pos: { sell: true } },
    });
    cashierLogout.mockResolvedValueOnce(undefined);

    render(<PosTerminalPage />);

    // Step 1: Unpaired terminal asks for a pairing code and shows workspace name + Install POS button.
    const codeInput = await screen.findByPlaceholderText('1234 5678');
    expect(screen.getByText(/Alpha Roastery/i)).toBeTruthy();
    expect(screen.getByRole('button', { name: /install pos/i })).toBeTruthy();

    fireEvent.change(codeInput, { target: { value: 'PAIR-1234' } });
    fireEvent.click(screen.getByRole('button', { name: /register pos terminal/i }));

    // Step 2: Paired terminal loads eligible cashier roster and shows keypad.
    await waitFor(() => expect(claimPairingCode).toHaveBeenCalledWith('PAIR-1234'));
    expect(await screen.findByText('Dana Downtown')).toBeTruthy();
    expect(screen.getByText('Fadi Float')).toBeTruthy();

    // Tap PIN 1-1-1-1 on touch keypad and unlock.
    const digitOne = screen.getByRole('button', { name: '1' });
    fireEvent.click(digitOne);
    fireEvent.click(digitOne);
    fireEvent.click(digitOne);
    fireEvent.click(digitOne);
    fireEvent.click(screen.getByRole('button', { name: /unlock|sign in/i }));

    await waitFor(() =>
      expect(cashierPinLogin).toHaveBeenCalledWith({
        pin: '1111',
        userId: 'u-dana',
      }),
    );
    expect(connectPosTerminalSession).toHaveBeenCalledWith(
      { tenantId: 't-1', companyId: 'c-1' },
      'jwt-dana',
    );

    // Step 3: Active SellPage renders with Lock / Switch cashier button.
    expect(await screen.findByTestId('mock-sell-page')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /lock|switch/i }));

    // Locking logs the cashier out and returns to the PIN screen (terminal remains paired!).
    await waitFor(() => expect(cashierLogout).toHaveBeenCalledWith('jwt-dana'));
    expect(clearPosTerminalSession).toHaveBeenCalled();
    expect(await screen.findByText('Dana Downtown')).toBeTruthy();
  });

  it('keeps the cashier selling through an outage, and asks for the PIN only when the sign-in ended', async () => {
    verifyTerminal.mockResolvedValue({
      deviceId: 'dev-1',
      registerId: 'reg-dt-1',
      registerName: 'Downtown Till 1',
      tenantId: 't-1',
      companyId: 'c-1',
    });
    fetchTerminalCashiers.mockResolvedValue([
      { userId: 'u-dana', employeeId: 'e', fullName: 'Dana', roleTier: 'cashier', badgeIds: [] },
    ]);
    cashierPinLogin.mockResolvedValueOnce({
      sessionToken: 'jwt-dana',
      expiresAt: 9999999999,
      userId: 'u-dana',
      roleTier: 'cashier',
      registerId: 'reg-dt-1',
      companyId: 'c-1',
      permissions: null,
    });
    render(<PosTerminalPage />);
    const one = await screen.findByRole('button', { name: '1' });
    for (let i = 0; i < 4; i += 1) fireEvent.click(one);
    fireEvent.click(screen.getByRole('button', { name: /unlock|sign in/i }));
    await screen.findByTestId('mock-sell-page');
    clearPosTerminalSession.mockClear();

    for (const failure of [new TypeError('Failed to fetch'), new ErpApiError('Bad gateway', 502)]) {
      refreshCashierSession.mockRejectedValueOnce(failure);
      await act(async () => void window.dispatchEvent(new Event('online')));
    }
    expect(refreshCashierSession).toHaveBeenCalledTimes(2);
    expect(screen.getByTestId('mock-sell-page')).toBeTruthy();
    expect(clearPosTerminalSession).not.toHaveBeenCalled();

    refreshCashierSession.mockRejectedValueOnce(new ErpApiError('Signed out', 401));
    await act(async () => void window.dispatchEvent(new Event('online')));
    expect(screen.queryByTestId('mock-sell-page')).toBeNull();
    expect(clearPosTerminalSession).toHaveBeenCalled();
  });
});
