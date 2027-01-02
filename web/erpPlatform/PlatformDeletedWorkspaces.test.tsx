/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  restore: vi.fn(),
  hold: vi.fn(),
  push: vi.fn(),
  list: {} as Record<string, unknown>,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.push }),
}));
vi.mock('./api/platformApi', () => ({
  fetchPlatformDeletedWorkspaces: vi.fn(),
  fetchPlatformDeletedWorkspaceContents: vi.fn(),
  restorePlatformTenant: mocks.restore,
  holdPlatformWorkspaceErasure: mocks.hold,
}));
vi.mock('./api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data:
      key === 'platform:deleted-workspaces'
        ? mocks.list
        : key
          ? { rows: { customers: 40, sales_orders: 1200 }, total: 1240, files: 3 }
          : undefined,
    loading: false,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
  }),
}));

import { ErpPlatformAccessProvider } from './access';
import { PlatformDeletedWorkspaces } from './PlatformDeletedWorkspaces';

const row = {
  id: 'd-1',
  tenant_id: 't-1',
  name: 'Corner Shop',
  status: 'deleted',
  deleted_at: '2026-01-01T00:00:00Z',
  deleted_by: 'Mona',
  erase_after: '2026-01-31T00:00:00Z',
  erasable: true,
  on_hold: false,
  files_removed: 0,
};
const show = (isOwner = true, canManage = true) =>
  render(
    <ErpPlatformAccessProvider canManage={canManage} isOwner={isOwner}>
      <PlatformDeletedWorkspaces />
    </ErpPlatformAccessProvider>,
  );
const open = () => fireEvent.click(screen.getByRole('button', { name: 'Corner Shop' }));

beforeEach(() => {
  mocks.list = { workspaces: [row], erasure_enabled: false, grace_days: 30 };
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('Deleted workspaces of the platform', () => {
  it('says that nothing is erased while the server is not told to', () => {
    show();
    expect(screen.getByText('Kept, erasing is off')).toBeTruthy();
    cleanup();
    mocks.list = { ...mocks.list, erasure_enabled: true };
    show();
    expect(screen.getByText('Erased tonight')).toBeTruthy();
  });

  it('shows what erasing would remove, and restores', async () => {
    mocks.restore.mockResolvedValue({ name: 'Corner Shop' });
    show();
    open();
    expect(screen.getByText('1,240 records and 3 files')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Restore workspace' }));
    await act(async () => {});
    expect(mocks.restore).toHaveBeenCalledWith('t-1');
  });

  it('puts the data on hold only with a reason', async () => {
    mocks.hold.mockResolvedValue({ on_hold: true });
    show();
    open();
    const hold = screen.getByRole<HTMLButtonElement>('button', { name: 'Put on hold' });
    expect(hold.disabled).toBe(true);
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Court order' } });
    fireEvent.click(hold);
    await act(async () => {});
    expect(mocks.hold).toHaveBeenCalledWith('t-1', true, 'Court order');
  });

  it('is for the platform owner alone', () => {
    show(false);
    open();
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Restore workspace' }).disabled,
    ).toBe(true);
  });

  it('disables restore and hold controls in view-only mode even for owners', () => {
    show(true, false);
    open();
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Restore workspace' }).disabled,
    ).toBe(true);
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Put on hold' }).disabled).toBe(
      true,
    );
  });

  it('shows what was erased', () => {
    mocks.list = {
      workspaces: [
        {
          ...row,
          name: 'Erased workspace',
          status: 'erased',
          erased_at: '2026-02-01T00:00:00Z',
          removed: { customers: 5 },
          files_removed: 1,
        },
      ],
      erasure_enabled: true,
      grace_days: 30,
    };
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Erased workspace' }));
    expect(screen.getByText('What was erased')).toBeTruthy();
    expect(screen.getByText('5 records and 1 file')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Restore workspace' })).toBeNull();
  });
});
