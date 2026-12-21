// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { publishAccountSession, resetAccountSessionForTests } from '@/lib/session/accountSession';
import {
  connectErpWorkspace,
  connectPosTerminalSession,
  currentSelection,
  currentSessionOwner,
  getErpSessionState,
  readStoredSelection,
  resetErpSessionForTests,
} from './session';

beforeEach(() => {
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetErpSessionForTests();
  publishAccountSession({ id: 'pad-1', anonymous: false });
});

afterEach(() => {
  resetErpSessionForTests();
  resetAccountSessionForTests();
});

describe('ERP session follows the LinearBits account', () => {
  it('ends the moment another account signs in, before any screen renders under it', () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    expect(currentSelection()).toEqual({ tenantId: 't-1', companyId: 'c-1' });

    publishAccountSession({ id: 'pad-2', anonymous: false });

    expect(getErpSessionState().status).toBe('idle');
    expect(currentSessionOwner()).toBeNull();
    // The workspace stays remembered for the account that chose it.
    expect(readStoredSelection('pad-1')).toEqual({ tenantId: 't-1', companyId: 'c-1' });
  });

  it('ends on sign-out', () => {
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    publishAccountSession({ id: null, anonymous: true });
    expect(getErpSessionState().status).toBe('idle');
  });

  it('keeps the session when the same account is re-read', () => {
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    publishAccountSession({ id: 'pad-1', anonymous: false });
    expect(currentSelection()).toEqual({ tenantId: 't-1' });
    expect(currentSessionOwner()).toBe('pad-1');
  });

  it('scopes POS terminal sessions per cashier id so shared tills stay isolated', () => {
    connectPosTerminalSession({ tenantId: 't-1', companyId: 'c-1' }, 'tok-a', 'cashier-a');
    expect(currentSessionOwner()).toBe('__pos_terminal__:cashier-a');
    connectPosTerminalSession({ tenantId: 't-1', companyId: 'c-1' }, 'tok-b', 'cashier-b');
    expect(currentSessionOwner()).toBe('__pos_terminal__:cashier-b');
  });
});
