/**
 * The ERP session for this tab. The LinearBits session cookie is the only
 * credential: the backend signs `/api/v1/*`, `/api/platform/*`, and `/api/v1/ws`
 * in from it, so a session here is just which workspace (and company) the tab
 * works in. Opening one is instant; the server still authorizes every call.
 *
 * The open workspace is remembered per browser and per LinearBits account so
 * a reload goes straight back into it.
 */

import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';

export interface ErpWorkspaceSelection {
  readonly tenantId: string;
  readonly companyId?: string | undefined;
}

export type ErpSessionState =
  | { readonly status: 'idle' }
  | {
      readonly status: 'ready';
      readonly selection: ErpWorkspaceSelection;
      /** Changes on every open, switch, and reset. */
      readonly epoch: number;
    };

const STORAGE_KEY = 'linear-erp:workspace:v1';
const PERSONAL_SENTINEL = '__personal__';
const POS_TERMINAL_OWNER = '__pos_terminal__';

function isPosTerminalOwner(value: string | null): boolean {
  return (
    value === POS_TERMINAL_OWNER || (value !== null && value.startsWith(`${POS_TERMINAL_OWNER}:`))
  );
}

let state: ErpSessionState = { status: 'idle' };
let owner: string | null = null;
let terminalBearerToken: string | null = null;
let epoch = 0;
const listeners = new Set<() => void>();
let unfollowAccount: (() => void) | null = null;

function setState(next: ErpSessionState): void {
  state = next;
  for (const listener of listeners) listener();
}

export function getErpSessionState(): ErpSessionState {
  return state;
}

export function subscribeErpSession(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** The workspace this LinearBits account last opened in this browser. */
export function readStoredSelection(padUserId: string): ErpWorkspaceSelection | null {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<ErpWorkspaceSelection> & { padUserId?: unknown };
    if (parsed.padUserId !== padUserId) return null;
    if (
      typeof parsed.tenantId !== 'string' ||
      !parsed.tenantId ||
      parsed.tenantId === PERSONAL_SENTINEL
    )
      return null;
    return {
      tenantId: parsed.tenantId,
      ...(typeof parsed.companyId === 'string' && parsed.companyId
        ? { companyId: parsed.companyId }
        : {}),
    };
  } catch {
    return null;
  }
}

function storeSelection(selection: ErpWorkspaceSelection, padUserId: string): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ ...selection, padUserId }));
  } catch {
    // Private mode: the selection just won't survive a reload.
  }
}

/**
 * Ends the session the moment another account (or none) replaces its owner,
 * before any screen renders a request under the previous account's workspace.
 */
function followAccountSession(): void {
  if (unfollowAccount) return;
  unfollowAccount = subscribeAccountSession(() => {
    if (
      owner !== null &&
      !isPosTerminalOwner(owner) &&
      owner !== currentAccountSession().accountId
    ) {
      resetErpSession();
    }
  });
}

/** Opens (or switches to) a workspace for the LinearBits account `padUserId`. */
export function connectErpWorkspace(selection: ErpWorkspaceSelection, padUserId: string): void {
  followAccountSession();
  terminalBearerToken = null;
  owner = padUserId;
  epoch += 1;
  const resolved: ErpWorkspaceSelection = {
    tenantId: selection.tenantId,
    ...(selection.companyId ? { companyId: selection.companyId } : {}),
  };
  storeSelection(resolved, padUserId);
  setState({ status: 'ready', selection: resolved, epoch });
}

/**
 * Ends the ERP session without forgetting the workspace: the LinearBits
 * account changed, or a stale session from another account was found.
 */
export function resetErpSession(): void {
  epoch += 1;
  owner = null;
  terminalBearerToken = null;
  if (state.status !== 'idle') setState({ status: 'idle' });
}

/**
 * Opens an in-memory POS terminal session authenticated by a cashier PIN JWT
 * on a paired shop device (without requiring a LinearBits back-office login).
 * Passing `cashierId` scopes offline queue ownership per cashier so another
 * cashier unlocking the same shared till cannot turn their queued sale into a
 * permanent conflict. An empty token is a till unlocked with no connection:
 * nothing is sent until `updatePosTerminalBearerToken` brings a real one.
 */
export function connectPosTerminalSession(
  selection: ErpWorkspaceSelection,
  bearerToken: string,
  cashierId?: string,
): void {
  epoch += 1;
  const cleanCashier = cashierId?.trim();
  owner = cleanCashier ? `${POS_TERMINAL_OWNER}:${cleanCashier}` : POS_TERMINAL_OWNER;
  terminalBearerToken = bearerToken;
  setState({
    status: 'ready',
    selection: {
      tenantId: selection.tenantId,
      ...(selection.companyId ? { companyId: selection.companyId } : {}),
    },
    epoch,
  });
}

/** Rotates the in-memory cashier JWT after a background session refresh. */
export function updatePosTerminalBearerToken(bearerToken: string): void {
  if (isPosTerminalOwner(owner)) {
    terminalBearerToken = bearerToken;
  }
}

/** Clears the active cashier session on a paired terminal (keeps device paired). */
export function clearPosTerminalSession(): void {
  if (isPosTerminalOwner(owner)) {
    resetErpSession();
  }
}

/** Whether this tab is a paired till with a cashier on it. */
export function isTerminalSession(): boolean {
  return state.status === 'ready' && isPosTerminalOwner(owner);
}

/** A till unlocked with no connection has not signed in with the server yet. */
export function terminalAwaitsSignIn(): boolean {
  return isTerminalSession() && !terminalBearerToken;
}

/** Returns the active POS terminal cashier bearer token, or null in back-office mode. */
export function currentTerminalBearerToken(): string | null {
  return terminalBearerToken;
}

/** The LinearBits account the open ERP session belongs to. */
export function currentSessionOwner(): string | null {
  return owner;
}

export function currentSelection(): ErpWorkspaceSelection | null {
  return state.status === 'ready' ? state.selection : null;
}

/** Changes on every open, switch, and reset: a request started under another value is stale. */
export function currentSessionSeq(): number {
  return epoch;
}

/** Scopes cached reads to one account's one session, so nothing crosses accounts or workspaces. */
export function currentSessionScope(): string {
  return `${owner ?? '-'}:${epoch}`;
}

/** Scopes account-level (non-workspace) cached reads to the active signed-in account and identity epoch. */
export function currentAccountScope(): string {
  const account = currentAccountSession();
  return `${account.accountId ?? '-'}:${account.identityEpoch}`;
}

export function resetErpSessionForTests(): void {
  unfollowAccount?.();
  unfollowAccount = null;
  owner = null;
  terminalBearerToken = null;
  epoch = 0;
  listeners.clear();
  state = { status: 'idle' };
}
