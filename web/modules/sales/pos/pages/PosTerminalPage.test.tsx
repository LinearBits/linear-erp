/**
 * @vitest-environment happy-dom
 */
import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from '@testing-library/react';
import { publishSessionUnauthorized } from '@linearbits/shared/api/sessionSignal';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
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
  fetchTerminalRoster: async () => ({
    cashiers: await fetchTerminalCashiers(),
    quickPinEnabled: false,
    clockEnabled: false,
  }),
  cashierPinLogin: (...args: unknown[]) => cashierPinLogin(...args),
  cashierLogout: (...args: unknown[]) => cashierLogout(...args),
  refreshCashierSession: (...args: unknown[]) => refreshCashierSession(...args),
}));

vi.mock('@erp/platform/bridgeApi', () => ({
  fetchErpHostContext: (...args: unknown[]) => fetchErpHostContext(...args),
}));

vi.mock('@erp-platform/api/session', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/session')>()),
  connectPosTerminalSession: (...args: unknown[]) => connectPosTerminalSession(...args),
  clearPosTerminalSession: (...args: unknown[]) => clearPosTerminalSession(...args),
  updatePosTerminalBearerToken: (...args: unknown[]) => updatePosTerminalBearerToken(...args),
}));

vi.mock('@erp-platform/api/useErpResource', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/useErpResource')>()),
  invalidateErpResources: vi.fn(),
}));

const fetchIdleMinutes = vi.fn();
vi.mock('../lib/posApi', () => ({
  fetchIdleMinutes: (...args: unknown[]) => fetchIdleMinutes(...args) as unknown,
}));

vi.mock('../components/GiftCardSale', () => ({
  useOnline: () => true,
}));

vi.mock('../components/QrCodeScannerSheet', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../components/QrCodeScannerSheet')>()),
  isCameraScannerSupported: () => true,
  QrCodeScannerSheet: ({ onDetected }: { onDetected: (raw: string) => void }) => (
    <>
      <button type="button" tabIndex={0} onClick={() => onDetected('1234567890123')}>
        Scan product
      </button>
      <button type="button" tabIndex={0} onClick={() => onDetected('1234 5678')}>
        Scan code
      </button>
    </>
  ),
}));

vi.mock('../lib/posCatalogReads', () => ({
  CATALOG_REFRESH_MS: 1_800_000,
  downloadPosCatalog: vi.fn(async () => undefined),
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
import { memoryIndexedDb } from '../lib/memoryIndexedDb.testkit';
import { lastTill } from '../lib/keptTill';
import { offlineCashiers } from '../lib/offlineUnlock';
import { useTillReconnect } from '../lib/useTillReconnect';
import PosTerminalPage from './PosTerminalPage';

beforeEach(() => {
  vi.clearAllMocks();
  fetchIdleMinutes.mockResolvedValue(0);
  fetchErpHostContext.mockResolvedValue({
    matched: true,
    tenantId: 't-1',
    tenantName: 'Alpha Roastery',
    host: 'alpha-roastery',
  });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.history.replaceState(null, '', '/');
});

describe('Till reconnect', () => {
  it('retries once after the connection returns during an outstanding attempt', async () => {
    const first = Promise.withResolvers<never>();
    const onRefused = vi.fn();
    cashierPinLogin
      .mockReturnValueOnce(first.promise)
      .mockRejectedValue(new ErpApiError('wrong pin', 401));
    renderHook(() =>
      useTillReconnect({
        awaiting: true,
        waitingLocked: false,
        signIn: () => ({ pin: '4821', userId: 'dana' }),
        onSignedIn: vi.fn(),
        onRefused,
        onServerBack: vi.fn(),
      }),
    );
    for (let i = 0; i < 3; i++) window.dispatchEvent(new Event('online'));
    expect(cashierPinLogin).toHaveBeenCalledTimes(1);
    await act(async () => first.reject(new ErpApiError('offline', 0)));
    expect(cashierPinLogin).toHaveBeenCalledTimes(2);
    expect(onRefused).toHaveBeenCalledTimes(1);
  });

  it('ignores a refusal once the cashier has changed or the session has ended', async () => {
    const onRefused = vi.fn();
    const first = Promise.withResolvers<never>();
    const second = Promise.withResolvers<never>();
    cashierPinLogin.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
    let userId = 'dana';
    const { unmount } = renderHook(() =>
      useTillReconnect({
        awaiting: true,
        waitingLocked: false,
        signIn: () => ({ pin: '4821', userId }),
        onSignedIn: vi.fn(),
        onRefused,
        onServerBack: vi.fn(),
      }),
    );
    window.dispatchEvent(new Event('online'));
    userId = 'alex';
    await act(async () => first.reject(new ErpApiError('wrong pin', 401)));
    window.dispatchEvent(new Event('online'));
    expect(cashierPinLogin).toHaveBeenCalledTimes(2);
    unmount();
    await act(async () => second.reject(new ErpApiError('wrong pin', 401)));
    expect(onRefused).not.toHaveBeenCalled();
  });
});

describe('PosTerminalPage', () => {
  it('prefills the pairing field from a scanned link and removes the credential from the address', async () => {
    verifyTerminal.mockResolvedValueOnce(null);
    const token = 'a'.repeat(64);
    window.history.replaceState(null, '', `/erp/pos/pair?lang=en#pair=${token}`);
    render(<PosTerminalPage />);
    expect(await screen.findByDisplayValue(token)).toBeTruthy();
    expect(window.location.search).toBe('?lang=en');
    expect(window.location.hash).toBe('');
    expect(claimPairingCode).not.toHaveBeenCalled();
  });

  it('clears a pairing link even when this device is already paired', async () => {
    verifyTerminal.mockResolvedValueOnce({ registerId: 'reg-1', registerName: 'Front till' });
    fetchTerminalCashiers.mockResolvedValueOnce([]);
    window.history.replaceState(null, '', '/erp/pos/pair?lang=en&token=secret#pair=code');
    render(<PosTerminalPage />);
    expect(await screen.findByText('Nobody can sell here yet')).toBeTruthy();
    expect(window.location.search).toBe('?lang=en');
    expect(window.location.hash).toBe('');
    expect(claimPairingCode).not.toHaveBeenCalled();
  });

  it('validates camera scans before offering a confirmation', async () => {
    verifyTerminal.mockResolvedValueOnce(null);
    render(<PosTerminalPage />);
    const scan = await screen.findByRole('button', { name: 'Scan QR code' });
    fireEvent.click(scan);
    fireEvent.click(screen.getByRole('button', { name: 'Scan product' }));
    expect(screen.getByText(/Use an 8-digit pairing code/)).toBeTruthy();
    fireEvent.click(scan);
    fireEvent.click(screen.getByRole('button', { name: 'Scan code' }));
    expect(screen.getByDisplayValue('12345678')).toBeTruthy();
    expect(claimPairingCode).not.toHaveBeenCalled();
  });

  it('reads a pairing image locally and requires confirmation before claiming it', async () => {
    verifyTerminal.mockResolvedValueOnce(null);
    const token = 'b'.repeat(64);
    const detect = vi.fn(async () => [{ rawValue: `/erp/pos/pair#pair=${token}` }]);
    const bitmap = { close: vi.fn() };
    const decode = vi.fn(async () => bitmap);
    vi.stubGlobal('createImageBitmap', decode);
    vi.stubGlobal(
      'BarcodeDetector',
      class {
        detect = detect;
      },
    );
    render(<PosTerminalPage />);
    const input = await screen.findByLabelText('Pairing QR image');
    const file = new File(['image'], 'pair.png', { type: 'image/png' });
    fireEvent.change(input, { target: { files: [file] } });
    expect(await screen.findByDisplayValue(token)).toBeTruthy();
    expect(decode).toHaveBeenCalledWith(file);
    expect(detect).toHaveBeenCalledWith(bitmap);
    expect(bitmap.close).toHaveBeenCalledOnce();
    expect(claimPairingCode).not.toHaveBeenCalled();
  });

  it('refuses unrelated clipboard content and accepts a spaced numeric code', async () => {
    verifyTerminal.mockResolvedValueOnce(null);
    const readText = vi
      .fn()
      .mockResolvedValueOnce('unrelated text')
      .mockResolvedValueOnce('1234 5678');
    vi.stubGlobal('navigator', { ...navigator, clipboard: { readText } });
    render(<PosTerminalPage />);
    const paste = await screen.findByRole('button', { name: 'Paste code or link' });
    fireEvent.click(paste);
    expect(await screen.findByText(/Use an 8-digit pairing code/)).toBeTruthy();
    fireEvent.click(paste);
    expect(await screen.findByDisplayValue('12345678')).toBeTruthy();
    expect(claimPairingCode).not.toHaveBeenCalled();
  });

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
    expect(await screen.findByRole('heading', { name: 'Who is selling?' })).toBeTruthy();
    expect(document.title).toBe('Till · Downtown Till 1 · LinearBits');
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
        role: 'cashier',
        roleName: '',
        badgeIds: ['BADGE-1'],
      },
      {
        userId: 'u-fadi',
        employeeId: 'emp-fadi',
        fullName: 'Fadi Float',
        roleTier: 'supervisor',
        role: 'manager',
        roleName: '',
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

    // Step 1: Unpaired terminal asks for a pairing code, under the workspace's name.
    const codeInput = await screen.findByPlaceholderText('1234 5678');
    expect(screen.getByText(/Alpha Roastery/i)).toBeTruthy();
    expect(screen.getByRole('button', { name: /install as an app/i })).toBeTruthy();

    fireEvent.change(codeInput, { target: { value: 'PAIR-1234' } });
    fireEvent.click(screen.getByRole('button', { name: /pair this device/i }));

    // Step 2: Paired terminal loads eligible cashier roster and shows keypad.
    await waitFor(() => expect(claimPairingCode).toHaveBeenCalledWith('PAIR-1234'));
    expect(await screen.findByText('Dana Downtown')).toBeTruthy();
    expect(screen.getByRole('radio', { name: /Fadi Float.*Manager/ })).toBeTruthy();
    expect(screen.queryByText(/supervisor/i)).toBeNull();

    // Nobody is picked while there is a choice, so a PIN cannot go to the wrong name.
    expect(screen.queryByRole('radio', { checked: true })).toBeNull();
    fireEvent.click(screen.getByRole('radio', { name: /Dana Downtown/ }));

    // Tap PIN 1-1-1-1 on touch keypad and unlock.
    const digitOne = screen.getByRole('button', { name: '1' });
    fireEvent.click(digitOne);
    fireEvent.click(digitOne);
    fireEvent.click(digitOne);
    fireEvent.click(digitOne);
    fireEvent.click(screen.getByRole('button', { name: /unlock/i }));

    await waitFor(() =>
      expect(cashierPinLogin).toHaveBeenCalledWith({
        pin: '1111',
        userId: 'u-dana',
      }),
    );
    expect(connectPosTerminalSession).toHaveBeenCalledWith(
      { tenantId: 't-1', companyId: 'c-1' },
      'jwt-dana',
      'u-dana',
    );

    // Step 3: Active SellPage renders with Lock / Switch cashier button.
    expect(await screen.findByTestId('mock-sell-page')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Lock' }));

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
      {
        userId: 'u-dana',
        employeeId: 'e',
        fullName: 'Dana',
        roleTier: 'cashier',
        role: 'cashier',
        roleName: '',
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

    // One refused request is not proof: the sign-in is asked about, and holds.
    refreshCashierSession.mockResolvedValueOnce({ sessionToken: 'jwt-2', expiresAt: 9999999999 });
    await act(async () => publishSessionUnauthorized('/api/v1/functions/resolveBulkPrices'));
    expect(screen.getByTestId('mock-sell-page')).toBeTruthy();

    // Somebody took Dana off the till: the next refused request locks it.
    refreshCashierSession.mockRejectedValueOnce(new ErpApiError('Signed out', 401));
    await act(async () => publishSessionUnauthorized('/api/v1/functions/resolveBulkPrices'));
    expect(screen.queryByTestId('mock-sell-page')).toBeNull();
    expect(clearPosTerminalSession).toHaveBeenCalled();
  });

  it('locks itself after the idle minutes its register sets', async () => {
    verifyTerminal.mockResolvedValue({
      deviceId: 'dev-1',
      registerId: 'reg-dt-1',
      registerName: 'Downtown Till 1',
      tenantId: 't-1',
      companyId: 'c-1',
    });
    const dana = {
      userId: 'u-dana',
      employeeId: 'e',
      fullName: 'Dana',
      roleTier: 'cashier',
      role: 'cashier',
      roleName: '',
      badgeIds: [],
    };
    fetchTerminalCashiers.mockResolvedValue([dana]);
    cashierPinLogin.mockResolvedValueOnce({ sessionToken: 'jwt-dana', userId: 'u-dana' });
    cashierLogout.mockResolvedValue(undefined);
    fetchIdleMinutes.mockResolvedValue(9);
    refreshCashierSession.mockResolvedValue({ sessionToken: 'jwt-dana', expiresAt: 1 });
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      render(<PosTerminalPage />);
      fireEvent.change(await screen.findByLabelText('PIN'), { target: { value: '1111' } });
      fireEvent.click(screen.getByRole('button', { name: /unlock/i }));
      await screen.findByTestId('mock-sell-page');
      await waitFor(() =>
        expect(fetchIdleMinutes).toHaveBeenCalledWith('reg-dt-1', expect.anything()),
      );
      await act(async () => vi.advanceTimersByTimeAsync(8 * 60_000));
      expect(screen.getByTestId('mock-sell-page')).toBeTruthy();
      await act(async () => vi.advanceTimersByTimeAsync(61_000));
      expect(screen.queryByTestId('mock-sell-page')).toBeNull();
      expect(cashierLogout).toHaveBeenCalledWith('jwt-dana');
    } finally {
      vi.useRealTimers();
    }
  });

  it('asks for a new code when the back office unpairs a locked till', async () => {
    verifyTerminal.mockResolvedValue({
      deviceId: 'dev-1',
      registerId: 'reg-dt-1',
      registerName: 'Downtown Till 1',
      tenantId: 't-1',
      companyId: 'c-1',
    });
    fetchTerminalCashiers.mockResolvedValueOnce([]);
    render(<PosTerminalPage />);
    expect(await screen.findByText('Nobody can sell here yet')).toBeTruthy();
    fetchTerminalCashiers.mockRejectedValueOnce(new ErpApiError('device revoked', 401));
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(await screen.findByPlaceholderText('1234 5678')).toBeTruthy();
  });

  describe('started again with no connection', () => {
    const restart = () => {
      currentAppRuntime().queryClient.removeQueries({ queryKey: ['erp', 'pos', 'terminal-boot'] });
    };
    const till = {
      deviceId: 'dev-1',
      registerId: 'reg-dt-1',
      registerName: 'Downtown Till 1',
      warehouseId: 'wh',
      tenantId: 't-1',
      companyId: 'c-1',
      expiresAt: 1,
    };
    const dana = {
      userId: 'u-dana',
      employeeId: 'e',
      fullName: 'Dana',
      roleTier: 'cashier',
      role: 'cashier',
      roleName: '',
      badgeIds: [],
    };
    const signIn = {
      sessionToken: 'jwt-dana',
      expiresAt: 1,
      userId: 'u-dana',
      employeeId: 'e',
      roleTier: 'cashier',
      registerId: 'reg-dt-1',
      companyId: 'c-1',
      permissions: null,
    };
    const down = () => new ErpApiError('no server', 0);
    const enterPin = async (pin: string) => {
      fireEvent.change(await screen.findByLabelText('PIN'), { target: { value: pin } });
      fireEvent.click(screen.getByRole('button', { name: /unlock/i }));
    };

    beforeEach(async () => {
      const idb = memoryIndexedDb();
      vi.stubGlobal('indexedDB', idb.indexedDB);
      vi.stubGlobal('IDBKeyRange', idb.IDBKeyRange);
      window.localStorage.clear();
      cashierLogout.mockResolvedValue(undefined);
      // One morning with a connection: paired, and Dana unlocked it.
      verifyTerminal.mockResolvedValueOnce(till);
      fetchTerminalCashiers.mockResolvedValueOnce([dana]);
      cashierPinLogin.mockResolvedValueOnce(signIn);
      const first = render(<PosTerminalPage />);
      await enterPin('4821');
      await screen.findByTestId('mock-sell-page');
      await waitFor(async () => {
        expect(await lastTill()).toMatchObject({ registerId: till.registerId });
        expect(await offlineCashiers(till)).toMatchObject([{ userId: dana.userId }]);
      });
      first.unmount();
      restart();
      vi.clearAllMocks();
      verifyTerminal.mockRejectedValue(down());
      fetchTerminalCashiers.mockRejectedValue(down());
      cashierPinLogin.mockRejectedValue(down());
    });

    it('opens for her PIN, then signs her in without a break once the server answers', async () => {
      render(<PosTerminalPage />);
      await enterPin('0000');
      expect(await screen.findByText(/That PIN is not right/)).toBeTruthy();
      expect(screen.queryByTestId('mock-sell-page')).toBeNull();
      await enterPin('4821');
      expect(await screen.findByTestId('mock-sell-page')).toBeTruthy();
      expect(connectPosTerminalSession).toHaveBeenLastCalledWith(
        { tenantId: 't-1', companyId: 'c-1' },
        '',
        'u-dana',
      );

      cashierPinLogin.mockResolvedValue({ ...signIn, sessionToken: 'jwt-back' });
      fetchTerminalCashiers.mockResolvedValue([dana]);
      await act(async () => void window.dispatchEvent(new Event('online')));
      await waitFor(() => expect(updatePosTerminalBearerToken).toHaveBeenCalledWith('jwt-back'));
      expect(cashierPinLogin).toHaveBeenLastCalledWith({ pin: '4821', userId: 'u-dana' });
      expect(screen.getByTestId('mock-sell-page')).toBeTruthy();
    });

    it('locks when the server no longer takes the PIN', async () => {
      render(<PosTerminalPage />);
      await enterPin('4821');
      await screen.findByTestId('mock-sell-page');
      cashierPinLogin.mockRejectedValue(new ErpApiError('wrong pin', 401));
      await act(async () => void window.dispatchEvent(new Event('online')));
      await waitFor(() => expect(screen.queryByTestId('mock-sell-page')).toBeNull());
      expect(toastPush).toHaveBeenCalledWith(expect.stringMatching(/PIN again/), 'warn');
    });

    it('forgets the shop once the back office unpaired it', async () => {
      verifyTerminal.mockResolvedValue(null);
      const { unmount } = render(<PosTerminalPage />);
      expect(await screen.findByPlaceholderText('1234 5678')).toBeTruthy();
      await waitFor(async () => {
        expect(await lastTill()).toBeNull();
        expect(await offlineCashiers(till)).toEqual([]);
      });
      unmount();
      restart();
      verifyTerminal.mockRejectedValue(down());
      render(<PosTerminalPage />);
      expect(await screen.findByText('This till cannot reach the server')).toBeTruthy();
      expect(screen.queryByLabelText('PIN')).toBeNull();
    });
  });

  it('clears an active cashier session on 401 roster reload and hides Admin direct bind when idle', async () => {
    verifyTerminal.mockResolvedValue({
      deviceId: 'dev-1',
      registerId: 'reg-dt-1',
      registerName: 'Downtown Till 1',
      tenantId: 't-1',
      companyId: 'c-1',
    });
    fetchTerminalCashiers.mockResolvedValueOnce([
      {
        userId: 'u-dana',
        employeeId: 'e',
        fullName: 'Dana',
        roleTier: 'cashier',
        role: 'cashier',
        roleName: '',
        badgeIds: [],
      },
    ]);
    cashierPinLogin.mockResolvedValueOnce({
      sessionToken: '',
      expiresAt: 0,
      userId: 'u-dana',
      roleTier: 'cashier',
      registerId: 'reg-dt-1',
      companyId: 'c-1',
      permissions: null,
    });
    render(<PosTerminalPage />);
    fireEvent.change(await screen.findByLabelText('PIN'), { target: { value: '1111' } });
    fireEvent.click(screen.getByRole('button', { name: /unlock/i }));
    await screen.findByTestId('mock-sell-page');
    clearPosTerminalSession.mockClear();

    cashierPinLogin.mockResolvedValueOnce({
      sessionToken: 'jwt-reconnected',
      expiresAt: 9999999999,
      userId: 'u-dana',
      roleTier: 'cashier',
      registerId: 'reg-dt-1',
      companyId: 'c-1',
      permissions: null,
    });
    fetchTerminalCashiers.mockRejectedValueOnce(new ErpApiError('device revoked', 401));
    await act(async () => void window.dispatchEvent(new Event('online')));
    expect(await screen.findByPlaceholderText('1234 5678')).toBeTruthy();
    expect(clearPosTerminalSession).toHaveBeenCalled();
    expect(screen.queryByRole('tab', { name: /Admin direct bind/ })).toBeNull();
  });
});
