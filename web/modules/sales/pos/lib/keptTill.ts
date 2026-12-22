import { forgetKeptReads } from '@erp-platform/api/terminalReads';
import { forgetCashiers, rememberCashier } from './offlineUnlock';
import { clearPosSnapshot, readPosSnapshot, savePosSnapshotMeta } from './posSnapshot';
import type { CashierSignIn, PairedTerminal, TerminalCashier } from './terminalAuth';

/** Which till this device is, kept so it can start with no connection. */

const LAST_TILL = 'linearbits:pos:last-device';

/** The till this device was paired as when the server last answered. */
export async function lastTill(): Promise<PairedTerminal | null> {
  try {
    const raw = window.localStorage.getItem(LAST_TILL);
    if (!raw) return null;
    const key = JSON.parse(raw) as { tenantId: string; companyId: string; registerId: string };
    const meta = (await readPosSnapshot(key))?.meta;
    if (!meta) return null;
    const { deviceId, registerId, registerName, warehouseId, tenantId, companyId } = meta;
    return {
      deviceId,
      registerId,
      registerName,
      warehouseId,
      tenantId,
      companyId,
      expiresAt: 0,
    };
  } catch {
    return null;
  }
}

/** Keeps the pairing, and drops the saved PIN checks of people no longer on the staff list. */
export async function keepTill(
  till: PairedTerminal,
  cashiers: readonly TerminalCashier[],
): Promise<void> {
  const { deviceId, registerId, registerName, warehouseId, tenantId, companyId } = till;
  try {
    window.localStorage.setItem(LAST_TILL, JSON.stringify({ tenantId, companyId, registerId }));
  } catch {
    // Private mode.
  }
  await savePosSnapshotMeta(till, {
    deviceId,
    registerId,
    registerName,
    warehouseId,
    tenantId,
    companyId,
    syncedAt: new Date().toISOString(),
  });
  await forgetCashiers(till, cashiers);
}

export async function tillSignedIn(
  till: PairedTerminal,
  signIn: CashierSignIn,
  cashier: TerminalCashier,
  pin: string,
): Promise<void> {
  await rememberCashier(till, signIn, cashier, pin).catch(() => undefined);
}

/** The till was unpaired: nothing it knew stays on the device, except sales still to be sent. */
export async function forgetTill(till: PairedTerminal): Promise<void> {
  try {
    window.localStorage.removeItem(LAST_TILL);
  } catch {
    // Private mode.
  }
  const { tenantId, companyId } = till;
  await Promise.all([
    forgetCashiers(till),
    forgetKeptReads(tenantId),
    clearPosSnapshot(till),
    clearPosSnapshot({ tenantId, companyId, registerId: 'shared' }),
  ]);
}
