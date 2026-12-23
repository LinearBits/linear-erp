import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError, sendJson } from '@erp-platform/api/http';
import {
  cashierLogout,
  cashierPinLogin,
  claimPairingCode,
  clockAtTill,
  fetchTerminalRoster,
  refreshCashierSession,
  verifyTerminal,
} from './terminalAuth';

vi.mock('@erp-platform/api/http', async (actual) => ({
  ...(await actual<typeof import('@erp-platform/api/http')>()),
  sendJson: vi.fn(),
}));

const send = vi.mocked(sendJson);
const answer = (data: unknown) => ({ status: 200, data: { success: true, data } });

beforeEach(() => send.mockReset());

describe('POS terminal pairing and cashier PIN sign-in', () => {
  it('claims a pairing code on the public route, with the terminal fingerprint', async () => {
    send.mockResolvedValue(
      answer({ device_id: 'dev-1', register_id: 'reg-1', tenant_id: 't1', expires_at: 1900000000 }),
    );
    const paired = await claimPairingCode(' 1234 5678 ');
    expect(paired).toMatchObject({ deviceId: 'dev-1', registerId: 'reg-1', tenantId: 't1' });
    const [path, options] = send.mock.calls[0] ?? [];
    expect(path).toBe('/api/v1/public/auth/device-link/claim');
    expect(options?.body).toMatchObject({ pairing_token: '12345678' });
    expect((options?.body as Record<string, unknown>)['fingerprint']).toBeTypeOf('object');
    const header = options?.headers?.['X-POS-Device-Fingerprint'] ?? '';
    expect(JSON.parse(atob(header))).toHaveProperty('timezone_offset');
  });

  it('reads an unpaired terminal as null on a cold start', async () => {
    send.mockImplementationOnce(async () => {
      throw new ErpApiError('device token required', 401);
    });
    await expect(verifyTerminal()).resolves.toBeNull();
    send.mockImplementationOnce(async () => {
      throw new ErpApiError('offline', 0);
    });
    await expect(verifyTerminal()).rejects.toThrow('offline');
  });

  it('signs a cashier in with a PIN and keeps their own permissions', async () => {
    send.mockResolvedValue(
      answer({
        session_token: 'jwt',
        expires_at: 1800000000,
        user_id: 'u1',
        role_tier: 'cashier',
        register_id: 'reg-1',
        effective_permissions: { sale: { create: true } },
      }),
    );
    await expect(cashierPinLogin({ pin: '', userId: 'u1' })).rejects.toThrow('Enter the PIN.');
    expect(send).not.toHaveBeenCalled();
    const signIn = await cashierPinLogin({ pin: '4321', badgeId: 'B-7' });
    expect(signIn).toMatchObject({ sessionToken: 'jwt', roleTier: 'cashier', registerId: 'reg-1' });
    expect(signIn.permissions).toEqual({ sale: { create: true } });
    expect(send).toHaveBeenCalledWith(
      '/api/v1/public/pos/sessions/cashier-login',
      expect.objectContaining({ method: 'POST', body: { pin: '4321', badge_id: 'B-7' } }),
    );
  });

  it('clocks a person in without signing them in, where the server offers it', async () => {
    send.mockResolvedValueOnce(answer({ cashiers: [], clock_enabled: true }));
    await expect(fetchTerminalRoster()).resolves.toMatchObject({ clockEnabled: true });
    send.mockResolvedValueOnce(answer({ user_id: 'u1', clock_in: '2026-12-22T09:00:00Z' }));
    await expect(clockAtTill('in', { pin: '4321', userId: 'u1' })).resolves.toEqual({
      userId: 'u1',
      clockIn: '2026-12-22T09:00:00Z',
      clockOut: null,
    });
    expect(send).toHaveBeenLastCalledWith(
      '/api/v1/public/pos/sessions/clock',
      expect.objectContaining({ body: { action: 'in', pin: '4321', user_id: 'u1' } }),
    );
    send.mockResolvedValueOnce(answer(null));
    await expect(clockAtTill('out', { pin: '4321' })).rejects.toThrow('did not confirm');
  });

  it('refreshes and ends a cashier session by its token', async () => {
    send.mockResolvedValueOnce(answer({ session_token: 'jwt-2', expires_at: 5 }));
    await expect(refreshCashierSession('jwt')).resolves.toEqual({
      sessionToken: 'jwt-2',
      expiresAt: 5,
    });
    send.mockResolvedValueOnce(answer({ ok: true }));
    await cashierLogout('jwt-2');
    expect(send.mock.calls.map((c) => [c[0], c[1]?.body])).toEqual([
      ['/api/v1/public/pos/sessions/cashier-refresh', { session_token: 'jwt' }],
      ['/api/v1/public/pos/sessions/cashier-logout', { session_token: 'jwt-2' }],
    ]);
  });
});
