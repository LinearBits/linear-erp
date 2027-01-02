import { ErpApiError } from '@erp-platform/api/http';
import type { CashierSignIn, PairedTerminal, TerminalCashier } from './terminalAuth';

/**
 * Unlocking a paired till while the server cannot be reached.
 *
 * After each PIN the server accepts, the till keeps a check value for that
 * cashier: PBKDF2 over the PIN, sealed with a key the browser will not export.
 * It opens this till only, for `MAX_AGE_MS` after the server last accepted the
 * PIN and never after the person's last working day, and wrong PINs lock it. It is not a sign-in: the till sends nothing until
 * the server has checked the PIN itself.
 */

const DB_NAME = 'linearbits-pos-unlock';
const KEYS = 'keys';
const CASHIERS = 'cashiers';
const SEAL = 'seal';
const ITERATIONS = 310_000;
const MAX_AGE_MS = 72 * 60 * 60_000;
const MAX_WRONG = 5;
const LOCKED_MS = 5 * 60_000;

interface KeptCashier {
  readonly id: string;
  readonly till: string;
  readonly cashier: TerminalCashier;
  readonly signIn: Omit<CashierSignIn, 'sessionToken' | 'expiresAt'>;
  readonly salt: Uint8Array<ArrayBuffer>;
  readonly check: string;
  readonly acceptedAt: number;
  readonly wrong: number;
  readonly lockedUntil: number;
}

type Till = Pick<PairedTerminal, 'tenantId' | 'companyId' | 'registerId'>;

const tillKey = (till: Till) => `${till.tenantId}|${till.companyId}|${till.registerId}`;

const supported = () =>
  typeof indexedDB !== 'undefined' && typeof crypto !== 'undefined' && !!crypto.subtle;

async function withDb<T>(
  mode: IDBTransactionMode,
  use: (tx: IDBTransaction) => IDBRequest<T> | null,
): Promise<T | undefined> {
  const db = await new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => {
      req.result.createObjectStore(KEYS);
      req.result.createObjectStore(CASHIERS, { keyPath: 'id' });
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('Could not open the till’s saved sign-ins.'));
  });
  try {
    return await new Promise<T | undefined>((resolve, reject) => {
      const tx = db.transaction([KEYS, CASHIERS], mode);
      const req = use(tx);
      tx.oncomplete = () => resolve(req?.result);
      tx.onerror = () => reject(tx.error ?? new Error('The till’s saved sign-ins failed.'));
      tx.onabort = () =>
        reject(tx.error ?? new Error('The till’s saved sign-ins were interrupted.'));
    });
  } finally {
    db.close();
  }
}

/** This browser's own key; two tabs making one at once both end up with the first. */
async function sealKey(): Promise<CryptoKey> {
  const read = () =>
    withDb<CryptoKey>('readonly', (tx) => tx.objectStore(KEYS).get(SEAL) as IDBRequest<CryptoKey>);
  const kept = await read();
  if (kept) return kept;
  const made = await crypto.subtle.generateKey({ name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  await withDb('readwrite', (tx) => tx.objectStore(KEYS).add(made, SEAL)).catch(() => undefined);
  return (await read()) ?? made;
}

async function checkValue(pin: string, salt: Uint8Array<ArrayBuffer>): Promise<string> {
  const typed = await crypto.subtle.importKey(
    'raw',
    new TextEncoder().encode(pin),
    'PBKDF2',
    false,
    ['deriveBits'],
  );
  const bits = await crypto.subtle.deriveBits(
    { name: 'PBKDF2', hash: 'SHA-256', salt, iterations: ITERATIONS },
    typed,
    256,
  );
  const sealed = await crypto.subtle.sign('HMAC', await sealKey(), bits);
  return btoa(String.fromCharCode(...new Uint8Array(sealed)));
}

async function keptFor(till: Till): Promise<readonly KeptCashier[]> {
  if (!supported()) return [];
  const rows = await withDb<KeptCashier[]>(
    'readonly',
    (tx) => tx.objectStore(CASHIERS).getAll() as IDBRequest<KeptCashier[]>,
  ).catch(() => undefined);
  const now = Date.now();
  return (rows ?? []).filter(
    (row) =>
      row.till === tillKey(till) &&
      Math.abs(now - row.acceptedAt) <= MAX_AGE_MS &&
      !(row.cashier.accessEndsAt > 0 && now >= row.cashier.accessEndsAt * 1000),
  );
}

const put = (row: KeptCashier) => withDb('readwrite', (tx) => tx.objectStore(CASHIERS).put(row));

/** Called after the server accepted `pin`, so the same person can unlock this till offline. */
export async function rememberCashier(
  till: Till,
  signIn: CashierSignIn,
  cashier: TerminalCashier,
  pin: string,
): Promise<void> {
  if (!supported()) return;
  const salt = crypto.getRandomValues(new Uint8Array(16));
  const { sessionToken: _token, expiresAt: _expiresAt, ...person } = signIn;
  await put({
    id: `${tillKey(till)}|${cashier.userId}`,
    till: tillKey(till),
    cashier,
    signIn: person,
    salt,
    check: await checkValue(pin.trim(), salt),
    acceptedAt: Date.now(),
    wrong: 0,
    lockedUntil: 0,
  });
}

/** Who can unlock this till with no connection. */
export async function offlineCashiers(till: Till): Promise<readonly TerminalCashier[]> {
  return (await keptFor(till)).map((row) => row.cashier);
}

interface QuickPinLockState {
  readonly wrong: number;
  readonly lockedUntil: number;
}

const quickLockKey = (till: Till) => `quick-lock:${tillKey(till)}`;

async function readQuickPinLock(till: Till): Promise<QuickPinLockState> {
  const saved = await withDb<QuickPinLockState>(
    'readonly',
    (tx) => tx.objectStore(KEYS).get(quickLockKey(till)) as IDBRequest<QuickPinLockState>,
  ).catch(() => undefined);
  return saved ?? { wrong: 0, lockedUntil: 0 };
}

async function writeQuickPinLock(till: Till, state: QuickPinLockState): Promise<void> {
  await withDb('readwrite', (tx) => tx.objectStore(KEYS).put(state, quickLockKey(till))).catch(
    () => undefined,
  );
}

/** Checks a PIN on the device. The sign-in it returns has no token: the server has not seen it. */
export async function unlockOffline(
  till: Till,
  input: {
    readonly pin: string;
    readonly userId?: string | undefined;
    readonly badgeId?: string | undefined;
  },
): Promise<CashierSignIn> {
  const rows = await keptFor(till);
  // Quick PIN-only offline unlock: match against the sealed checks cached on this till,
  // tracking Quick PIN lockouts separately so guesses never lock individual cashiers out of Staff + PIN.
  if (!input.badgeId && !input.userId) {
    if (rows.length === 0) {
      throw new ErpApiError(
        'There is no connection, and nobody has unlocked this till in the last 3 days.',
        0,
      );
    }
    const quickLock = await readQuickPinLock(till);
    if (quickLock.lockedUntil > Date.now()) {
      throw new ErpApiError('The PIN is locked.', 423);
    }
    for (const row of rows) {
      if ((await checkValue(input.pin.trim(), row.salt)) === row.check) {
        if (quickLock.wrong > 0 || quickLock.lockedUntil > 0) {
          await writeQuickPinLock(till, { wrong: 0, lockedUntil: 0 });
        }
        return { ...row.signIn, sessionToken: '', expiresAt: 0 };
      }
    }
    const wrong = quickLock.wrong + 1;
    await writeQuickPinLock(
      till,
      wrong >= MAX_WRONG
        ? { wrong: 0, lockedUntil: Date.now() + LOCKED_MS }
        : { wrong, lockedUntil: 0 },
    );
    throw new ErpApiError('Wrong PIN.', 401);
  }
  const row = rows.find((kept) =>
    input.badgeId
      ? kept.cashier.badgeIds.includes(input.badgeId)
      : kept.cashier.userId === input.userId,
  );
  if (!row) {
    throw new ErpApiError(
      'There is no connection, and this person has not unlocked this till in the last 3 days. Somebody who has can sell until it is back.',
      0,
    );
  }
  if (row.lockedUntil > Date.now()) throw new ErpApiError('The PIN is locked.', 423);
  if ((await checkValue(input.pin.trim(), row.salt)) !== row.check) {
    const wrong = row.wrong + 1;
    await put(
      wrong >= MAX_WRONG
        ? { ...row, wrong: 0, lockedUntil: Date.now() + LOCKED_MS }
        : { ...row, wrong },
    );
    throw new ErpApiError('Wrong PIN.', 401);
  }
  if (row.wrong > 0) await put({ ...row, wrong: 0, lockedUntil: 0 });
  return { ...row.signIn, sessionToken: '', expiresAt: 0 };
}

/**
 * Drops people the server no longer lists for this till (everyone when it was
 * unpaired) and keeps what it now says of the others: a last working day may
 * have been set since they last signed in.
 */
export async function forgetCashiers(
  till: Till,
  stillHere: readonly TerminalCashier[] = [],
): Promise<void> {
  if (!supported()) return;
  const listed = new Map(stillHere.map((c) => [`${tillKey(till)}|${c.userId}`, c]));
  await withDb('readwrite', (tx) => {
    const cursor = tx.objectStore(CASHIERS).openCursor();
    cursor.onsuccess = () => {
      const at = cursor.result;
      if (!at) return;
      const row = at.value as KeptCashier;
      if (row.till === tillKey(till)) {
        const cashier = listed.get(row.id);
        if (cashier) {
          at.update({
            ...row,
            cashier,
            signIn: { ...row.signIn, roleTier: cashier.roleTier },
          });
        } else at.delete();
      }
      at.continue();
    };
    return null;
  }).catch(() => undefined);
}
