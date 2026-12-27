// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const server = vi.hoisted(() => ({
  request: vi.fn<(path: string, options?: unknown) => Promise<unknown>>(),
  toast: vi.fn<(message: string, tone: string) => void>(),
  mayManage: true,
}));

vi.mock('@erp-platform/api/client', () => ({ erpRequest: server.request }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => server.mayManage }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => {
  const toaster = { push: server.toast };
  return {
    ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
    useToast: () => toaster,
  };
});

import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { CalledStart } from './CalledStart';

const ROUTE = '/api/v1/workflow/tenants/t1/workflows/w1/webhook-secret';
const saved = vi.fn<() => Promise<boolean>>();
const open = (unsaved = false) =>
  render(<CalledStart workflowId="w1" stepId="start" unsaved={unsaved} saved={saved} />);
const press = async (name: string) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }));
    await Promise.resolve();
  });
};

beforeEach(() => {
  server.request.mockReset().mockResolvedValue({ data: { workflowId: 'w1', secret: 'whsec_1' } });
  server.toast.mockClear();
  server.mayManage = true;
  saved.mockReset().mockResolvedValue(true);
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't1', companyId: 'c1' });
});
afterEach(cleanup);

describe('CalledStart', () => {
  it('shows the address another system calls, and how a later step reads what it sends', () => {
    open();
    expect(
      within(screen.getByRole('group', { name: 'Address it calls' })).getByText(
        /^https?:\/\/[^/]+\/api\/v1\/public\/workflow\/trigger\/t1\/workflows\/w1$/,
      ),
    ).toBeTruthy();
    expect(screen.getByText('{{node["start"].outputs.body.order_id}}')).toBeTruthy();
  });

  it('makes a secret once somebody agrees that an older one stops working', async () => {
    open();
    await press('Make a signing secret…');
    expect(server.request).not.toHaveBeenCalled();
    expect(screen.getByText(/One made before stops working at once/)).toBeTruthy();
    await press('Make it');
    expect(server.request).toHaveBeenCalledWith(ROUTE, { method: 'POST', body: {} });
    expect(
      within(screen.getByRole('group', { name: 'Signing secret' })).getByText('whsec_1'),
    ).toBeTruthy();
    expect(screen.getByText('Copy it now: it is not shown again.')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Make a new signing secret…' })).toBeTruthy();
  });

  it('saves first, and makes none when that is refused', async () => {
    saved.mockResolvedValue(false);
    open(true);
    await press('Save and make a signing secret…');
    await press('Save and make it');
    expect(saved).toHaveBeenCalledTimes(1);
    expect(server.request).not.toHaveBeenCalled();
    expect(screen.queryByRole('group', { name: 'Signing secret' })).toBeNull();
  });

  it('says why no secret was made', async () => {
    server.request.mockRejectedValue(new ErpApiError('Try again later', 429));
    open();
    await press('Make a signing secret…');
    await press('Make it');
    expect(server.toast).toHaveBeenCalledWith('Try again later', 'error');
  });

  it('offers no secret to somebody who may not make one', () => {
    server.mayManage = false;
    open();
    expect(screen.queryByRole('button', { name: /signing secret/ })).toBeNull();
    expect(screen.getByText(/Somebody who may manage workflows makes it here/)).toBeTruthy();
  });
});
