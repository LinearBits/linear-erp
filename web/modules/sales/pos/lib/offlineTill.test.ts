// @vitest-environment happy-dom
import { webcrypto } from 'node:crypto';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import {
  connectPosTerminalSession,
  resetErpSessionForTests,
  terminalAwaitsSignIn,
  updatePosTerminalBearerToken,
} from '@erp-platform/api/session';
import { forgetKeptReads, keptRead } from '@erp-platform/api/terminalReads';
import { memoryIndexedDb } from './memoryIndexedDb.testkit';
import { forgetCashiers, offlineCashiers, rememberCashier, unlockOffline } from './offlineUnlock';
import type { CashierSignIn, TerminalCashier } from './terminalAuth';

const TILL = { tenantId: 't-1', companyId: 'c-1', registerId: 'r-1' };
const cashier = (userId: string): TerminalCashier => ({
  userId,
  employeeId: `e-${userId}`,
  fullName: userId,
  roleTier: 'cashier',
  role: '',
  roleName: '',
  badgeIds: [`badge-${userId}`],
  accessEndsAt: 0,
});
const signIn = (userId: string): CashierSignIn => ({
  sessionToken: 'server-token',
  expiresAt: 1,
  userId,
  employeeId: `e-${userId}`,
  roleTier: 'cashier',
  registerId: 'r-1',
  companyId: 'c-1',
  permissions: null,
});

beforeEach(() => {
  vi.useRealTimers();
  vi.stubGlobal('crypto', webcrypto);
  const idb = memoryIndexedDb();
  vi.stubGlobal('indexedDB', idb.indexedDB);
  vi.stubGlobal('IDBKeyRange', idb.IDBKeyRange);
  resetErpSessionForTests();
});

describe('unlocking a till with no connection', () => {
  it('opens for the PIN the server last took, with no server sign-in and no PIN kept', async () => {
    await rememberCashier(TILL, signIn('mona'), cashier('mona'), '4821');
    const opened = await unlockOffline(TILL, { pin: '4821', userId: 'mona' });
    expect(opened).toMatchObject({ userId: 'mona', employeeId: 'e-mona', sessionToken: '' });
    expect((await unlockOffline(TILL, { pin: '4821', badgeId: 'badge-mona' })).userId).toBe('mona');
    expect(JSON.stringify(await offlineCashiers(TILL))).not.toMatch(/4821|server-token/);
  });

  it('locks after five wrong PINs, even for the right one', async () => {
    await rememberCashier(TILL, signIn('mona'), cashier('mona'), '4821');
    for (let i = 0; i < 5; i += 1) {
      await expect(unlockOffline(TILL, { pin: '0000', userId: 'mona' })).rejects.toMatchObject({
        status: 401,
      });
    }
    await expect(unlockOffline(TILL, { pin: '4821', userId: 'mona' })).rejects.toMatchObject({
      status: 423,
    });
  });

  it('opens neither another till nor after three days', async () => {
    await rememberCashier(TILL, signIn('mona'), cashier('mona'), '4821');
    const other = { ...TILL, registerId: 'r-2' };
    await expect(unlockOffline(other, { pin: '4821', userId: 'mona' })).rejects.toThrow(/3 days/);
    vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 73 * 60 * 60_000);
    expect(await offlineCashiers(TILL)).toEqual([]);
    vi.restoreAllMocks();
  });

  it('forgets people who left the staff list', async () => {
    await rememberCashier(TILL, signIn('mona'), cashier('mona'), '4821');
    await rememberCashier(TILL, signIn('ali'), cashier('ali'), '7777');
    await forgetCashiers(TILL, [cashier('ali')]);
    expect((await offlineCashiers(TILL)).map((c) => c.userId)).toEqual(['ali']);
  });
});

describe('a cashier whose last working day is set', () => {
  it('opens the till until it ends and never after, by PIN or by badge', async () => {
    const ends = Math.floor(Date.now() / 1000) + 3600;
    await rememberCashier(TILL, signIn('mona'), cashier('mona'), '4821');
    // The roster learned of it after her last sign-in.
    await forgetCashiers(TILL, [{ ...cashier('mona'), accessEndsAt: ends }]);
    expect((await unlockOffline(TILL, { pin: '4821', userId: 'mona' })).userId).toBe('mona');
    vi.spyOn(Date, 'now').mockReturnValue(ends * 1000);
    expect(await offlineCashiers(TILL)).toEqual([]);
    for (const who of [{ userId: 'mona' }, { badgeId: 'badge-mona' }, {}]) {
      await expect(unlockOffline(TILL, { pin: '4821', ...who })).rejects.toThrow(/no connection/);
    }
    vi.restoreAllMocks();
  });

  it('locks Quick PIN after five wrong guesses without locking out named cashiers and updates roleTier', async () => {
    await rememberCashier(TILL, signIn('mona'), cashier('mona'), '4821');
    for (let i = 0; i < 5; i += 1) {
      await expect(unlockOffline(TILL, { pin: '0000' })).rejects.toMatchObject({ status: 401 });
    }
    await expect(unlockOffline(TILL, { pin: '4821' })).rejects.toMatchObject({ status: 423 });
    await forgetCashiers(TILL, [{ ...cashier('mona'), roleTier: 'supervisor' }]);
    const named = await unlockOffline(TILL, { pin: '4821', userId: 'mona' });
    expect(named.roleTier).toBe('supervisor');
  });
});

describe('what a till keeps of its setup', () => {
  const down = () => Promise.reject(new ErpApiError('down', 0));
  const open = (tenantId: string, person: string) =>
    connectPosTerminalSession({ tenantId, companyId: 'c-1' }, 'token', person);

  it('answers with the last reading only while the server is out of reach', async () => {
    open('t-1', 'mona');
    await keptRead('tax', async () => ({ rate: 14 }));
    expect(await keptRead('tax', down)).toEqual({ rate: 14 });
    await expect(
      keptRead('tax', () => Promise.reject(new ErpApiError('no', 403))),
    ).rejects.toMatchObject({ status: 403 });
  });

  it('never crosses a cashier or a shop, and goes when the till is unpaired', async () => {
    open('t-1', 'mona');
    await keptRead('bootstrap', async () => 'mona at 1');
    open('t-1', 'ali');
    await expect(keptRead('bootstrap', down)).rejects.toThrow('down');
    open('t-2', 'mona');
    await expect(keptRead('bootstrap', down)).rejects.toThrow('down');
    open('t-1', 'mona');
    await forgetKeptReads('t-1');
    await expect(keptRead('bootstrap', down)).rejects.toThrow('down');
  });

  it('keeps nothing for a back-office session', async () => {
    expect(await keptRead('tax', async () => 1)).toBe(1);
    await expect(keptRead('tax', down)).rejects.toThrow('down');
  });

  it('waits for a server sign-in after an offline unlock', () => {
    connectPosTerminalSession({ tenantId: 't-1', companyId: 'c-1' }, '', 'mona');
    expect(terminalAwaitsSignIn()).toBe(true);
    updatePosTerminalBearerToken('fresh');
    expect(terminalAwaitsSignIn()).toBe(false);
  });
});
