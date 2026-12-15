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

let state: ErpSessionState = { status: 'idle' };
let owner: string | null = null;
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

/** True when this user explicitly switched to Personal & Learning Mode without a company tenant. */
export function isPersonalModePreferred(padUserId: string): boolean {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return false;
    const parsed = JSON.parse(raw) as { padUserId?: unknown; tenantId?: unknown };
    return parsed.padUserId === padUserId && parsed.tenantId === PERSONAL_SENTINEL;
  } catch {
    return false;
  }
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

/** Switches the active browser workspace to tenantless Personal & Learning Mode. */
export function enterPersonalWorkspace(padUserId: string): void {
  try {
    window.localStorage.setItem(
      STORAGE_KEY,
      JSON.stringify({ tenantId: PERSONAL_SENTINEL, padUserId }),
    );
  } catch {
    // Private mode
  }
  resetErpSession();
}

/**
 * Ends the session the moment another account (or none) replaces its owner,
 * before any screen renders a request under the previous account's workspace.
 */
function followAccountSession(): void {
  if (unfollowAccount) return;
  unfollowAccount = subscribeAccountSession(() => {
    if (owner !== null && owner !== currentAccountSession().accountId) resetErpSession();
  });
}

/** Opens (or switches to) a workspace for the LinearBits account `padUserId`. */
export function connectErpWorkspace(selection: ErpWorkspaceSelection, padUserId: string): void {
  followAccountSession();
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
  if (state.status !== 'idle') setState({ status: 'idle' });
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
  epoch = 0;
  listeners.clear();
  state = { status: 'idle' };
}
