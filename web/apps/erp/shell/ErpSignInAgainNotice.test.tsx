/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { refreshAccountSession } from '@/lib/session/accountSession';
import { authDialogRequest, resetAuthDialogForTests } from '@/platform/session/authDialogStore';
import { ErpApiError, sendJson } from '@erp-platform/api/http';
import { clearSignInRefusal } from '@erp-platform/api/signInRefusal';
import * as erpResource from '@erp-platform/api/useErpResource';
import { ErpSignInAgainNotice } from './ErpSignInAgainNotice';

const REFUSED = 'This workspace opens only for people who signed in with Google.';

function answer(status: number, error: object): void {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => new Response(JSON.stringify({ error }), { status })),
  );
}

const read = (tenantId: string) =>
  act(async () => {
    await expect(
      sendJson('/api/v1/entities/Product', { headers: { 'X-Tenant-ID': tenantId } }),
    ).rejects.toBeInstanceOf(ErpApiError);
  });

function show(tenantId = 't-1') {
  render(
    <MemoryRouter>
      <ErpSignInAgainNotice tenantId={tenantId} />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  clearSignInRefusal();
  resetAuthDialogForTests();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('ErpSignInAgainNotice', () => {
  it('says once what the workspace asks for, and opens a sign-in that stays open', async () => {
    answer(403, { code: 'forbidden', message: REFUSED, details: { sign_in_again: 'method' } });
    show();
    expect(screen.queryByRole('alert')).toBeNull();
    await read('t-1');
    await read('t-1');
    expect(screen.getAllByRole('alert')).toHaveLength(1);
    expect(screen.getByText(REFUSED)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Sign in again' }));
    expect(authDialogRequest()).toMatchObject({ tab: 'login', signInAgain: true });
  });

  it('goes away and reads everything again after the new sign-in', async () => {
    const invalidate = vi
      .spyOn(erpResource, 'invalidateErpResources')
      .mockImplementation(() => undefined);
    answer(403, { message: REFUSED, details: { sign_in_again: 'age' } });
    show();
    await read('t-1');
    act(() => refreshAccountSession());
    expect(screen.queryByRole('alert')).toBeNull();
    expect(invalidate).toHaveBeenCalledExactlyOnceWith('');
    act(() => refreshAccountSession());
    expect(invalidate).toHaveBeenCalledTimes(1);
  });

  it('is silent about another workspace and about an ordinary refusal', async () => {
    answer(403, { message: REFUSED, details: { sign_in_again: 'method' } });
    show();
    await read('t-2');
    expect(screen.queryByRole('alert')).toBeNull();
    answer(403, { message: 'You need the settings permission.' });
    await read('t-1');
    expect(screen.queryByRole('alert')).toBeNull();
  });
});
