import { ErpApiError, sendJson, unwrapData } from '@erp-platform/api/http';

/**
 * The terminal side of POS device pairing and cashier PIN sign-in
 * (pos_session public routes). An admin pairs a register from Devices
 * (`generatePairingCode`); the terminal claims that code here and the server
 * keeps the device token in an HttpOnly cookie, never in a response body.
 * A cashier then signs in at the paired terminal with a PIN and gets a
 * short-lived session token bound to the terminal's register.
 */

const PUBLIC = '/api/v1/public';
const FINGERPRINT_HEADER = 'X-POS-Device-Fingerprint';

/** What the server may check a terminal against (`DeviceFingerprint`). */
export function terminalFingerprint(): Record<string, string | number> {
  const nav = typeof navigator === 'undefined' ? undefined : navigator;
  const scr = typeof screen === 'undefined' ? undefined : screen;
  const out: Record<string, string | number> = {
    timezone_offset: new Date().getTimezoneOffset(),
  };
  if (nav?.userAgent) out['user_agent'] = nav.userAgent;
  if (nav?.language) out['language'] = nav.language;
  if (nav?.platform) out['platform'] = nav.platform;
  if (nav?.hardwareConcurrency) out['hardware_concurrency'] = nav.hardwareConcurrency;
  if (scr?.width) out['screen_width'] = scr.width;
  if (scr?.height) out['screen_height'] = scr.height;
  if (typeof devicePixelRatio === 'number') out['device_pixel_ratio'] = devicePixelRatio;
  return out;
}

function fingerprintHeader(): Record<string, string> {
  const json = JSON.stringify(terminalFingerprint());
  const bytes = new TextEncoder().encode(json);
  let binary = '';
  for (const b of bytes) binary += String.fromCharCode(b);
  return { [FINGERPRINT_HEADER]: btoa(binary) };
}

async function post<T>(path: string, body: Record<string, unknown> = {}): Promise<T> {
  const res = await sendJson<unknown>(`${PUBLIC}${path}`, {
    method: 'POST',
    body,
    headers: fingerprintHeader(),
  });
  return unwrapData<T>(res.data);
}

const text = (v: unknown): string => (typeof v === 'string' ? v : '');
const epoch = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0);

export interface PairedTerminal {
  readonly deviceId: string;
  readonly registerId: string;
  readonly registerName: string;
  readonly warehouseId: string;
  readonly tenantId: string;
  readonly companyId: string;
  /** When the device token runs out (epoch seconds); 0 when not said. */
  readonly expiresAt: number;
}

function pairedTerminal(raw: Record<string, unknown> | null): PairedTerminal {
  return {
    deviceId: text(raw?.['device_id']),
    registerId: text(raw?.['register_id']),
    registerName: text(raw?.['register_name']),
    warehouseId: text(raw?.['warehouse_id']),
    tenantId: text(raw?.['tenant_id']),
    companyId: text(raw?.['company_id']),
    expiresAt: epoch(raw?.['expires_at'] ?? raw?.['device_expires_at']),
  };
}

/** Pairs this terminal with the register an admin generated `code` for. */
export async function claimPairingCode(code: string): Promise<PairedTerminal> {
  const token = code.replace(/\s+/g, '');
  if (!token) throw new ErpApiError('Enter the pairing code.', 400);
  const raw = await post<Record<string, unknown> | null>('/auth/device-link/claim', {
    pairing_token: token,
    fingerprint: terminalFingerprint(),
  });
  const paired = pairedTerminal(raw);
  if (!paired.deviceId || !paired.registerId)
    throw new ErpApiError('The server did not pair this terminal.', 502);
  return paired;
}

/**
 * The terminal's pairing on a cold start (the server rotates its token), or
 * null when it is not paired or was unpaired remotely: show the pairing screen.
 */
export async function verifyTerminal(): Promise<PairedTerminal | null> {
  try {
    return pairedTerminal(await post<Record<string, unknown> | null>('/pos/device/verify'));
  } catch (err) {
    if (err instanceof ErpApiError && err.status === 401) return null;
    throw err;
  }
}

export interface CashierSignIn {
  readonly sessionToken: string;
  /** Epoch seconds. */
  readonly expiresAt: number;
  readonly userId: string;
  readonly employeeId: string;
  readonly roleTier: string;
  readonly registerId: string;
  readonly companyId: string;
  /** The cashier's own grants, for the till's permission checks. */
  readonly permissions: Readonly<Record<string, Readonly<Record<string, boolean>>>> | null;
}

/** Who is at the till: a PIN with a user id or a scanned badge, or the PIN alone. */
export interface TillCredentials {
  readonly pin: string;
  readonly userId?: string | undefined;
  readonly badgeId?: string | undefined;
}

function credentials(input: TillCredentials): Record<string, string> {
  const pin = input.pin.trim();
  const userId = input.userId?.trim() ?? '';
  const badgeId = input.badgeId?.trim() ?? '';
  if (!pin) throw new ErpApiError('Enter the PIN.', 400);
  return {
    pin,
    ...(userId ? { user_id: userId } : {}),
    ...(badgeId ? { badge_id: badgeId } : {}),
  };
}

export type ClockAction = 'in' | 'out';

export interface StaffClock {
  readonly userId: string;
  readonly clockIn: string;
  readonly clockOut: string | null;
}

/** Clocks the person in or out at this terminal, which stays locked. */
export async function clockAtTill(
  action: ClockAction,
  input: TillCredentials,
): Promise<StaffClock> {
  const raw = await post<Record<string, unknown> | null>('/pos/sessions/clock', {
    action,
    ...credentials(input),
  });
  const clockIn = text(raw?.['clock_in']);
  if (!clockIn) throw new ErpApiError('The server did not confirm the clock.', 502);
  return { userId: text(raw?.['user_id']), clockIn, clockOut: text(raw?.['clock_out']) || null };
}

/** Signs a cashier in at this paired terminal. */
export async function cashierPinLogin(input: TillCredentials): Promise<CashierSignIn> {
  const raw = await post<Record<string, unknown> | null>(
    '/pos/sessions/cashier-login',
    credentials(input),
  );
  const token = text(raw?.['session_token']);
  if (!token) throw new ErpApiError('The server did not sign the cashier in.', 502);
  const perms = raw?.['effective_permissions'];
  return {
    sessionToken: token,
    expiresAt: epoch(raw?.['expires_at']),
    userId: text(raw?.['user_id']),
    employeeId: text(raw?.['employee_id']),
    roleTier: text(raw?.['role_tier']),
    registerId: text(raw?.['register_id']),
    companyId: text(raw?.['company_id']),
    permissions:
      perms && typeof perms === 'object'
        ? (perms as Readonly<Record<string, Readonly<Record<string, boolean>>>>)
        : null,
  };
}

/** A fresh token for a cashier still signed in at this terminal. */
export async function refreshCashierSession(
  sessionToken: string,
): Promise<{ readonly sessionToken: string; readonly expiresAt: number }> {
  const raw = await post<Record<string, unknown> | null>('/pos/sessions/cashier-refresh', {
    session_token: sessionToken,
  });
  const token = text(raw?.['session_token']);
  if (!token) throw new ErpApiError('The server did not refresh the cashier sign-in.', 502);
  return { sessionToken: token, expiresAt: epoch(raw?.['expires_at']) };
}

/** Signs the cashier out; the terminal stays paired. */
export async function cashierLogout(sessionToken: string): Promise<void> {
  await post('/pos/sessions/cashier-logout', { session_token: sessionToken });
}

export interface TerminalCashier {
  readonly userId: string;
  readonly employeeId: string;
  readonly fullName: string;
  readonly roleTier: string;
  /** The account or till role behind the tier, and the name of a custom one. */
  readonly role: string;
  readonly roleName: string;
  readonly badgeIds: readonly string[];
  /** When their last working day ends (epoch seconds); 0 when they are not leaving. */
  readonly accessEndsAt: number;
}

export interface TerminalRoster {
  readonly cashiers: readonly TerminalCashier[];
  readonly quickPinEnabled: boolean;
  /** Staff can clock in and out here: the HR app is on. */
  readonly clockEnabled: boolean;
}

/** Lists PIN-enrolled cashiers and terminal unlock capabilities for this paired device. */
export async function fetchTerminalRoster(): Promise<TerminalRoster> {
  const raw = await post<Record<string, unknown> | null>('/pos/device/cashier-bundle');
  const list = Array.isArray(raw?.['cashiers']) ? raw['cashiers'] : [];
  const cashiers = list
    .filter((item): item is Record<string, unknown> => Boolean(item && typeof item === 'object'))
    .map((item) => ({
      userId: text(item['user_id']),
      employeeId: text(item['employee_id']),
      fullName: text(item['full_name']) || 'Cashier',
      roleTier: text(item['role_tier']) || 'cashier',
      role: text(item['role']),
      roleName: text(item['role_name']),
      badgeIds: Array.isArray(item['badge_ids'])
        ? item['badge_ids'].filter((b): b is string => typeof b === 'string' && b.trim() !== '')
        : [],
      accessEndsAt: epoch(item['access_ends_at']),
    }))
    .filter((c) => c.userId !== '');
  return {
    cashiers,
    quickPinEnabled: Boolean(raw?.['quick_pin_enabled']),
    clockEnabled: raw?.['clock_enabled'] === true,
  };
}

/** Lists PIN-enrolled cashiers eligible to sign in at this paired terminal. */
export async function fetchTerminalCashiers(): Promise<readonly TerminalCashier[]> {
  return (await fetchTerminalRoster()).cashiers;
}
