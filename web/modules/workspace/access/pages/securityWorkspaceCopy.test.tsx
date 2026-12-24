/** @vitest-environment happy-dom */
import { apiUrl } from '@linearbits/shared/api/request';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  push: vi.fn(),
  reload: vi.fn(),
  resource: {} as { data?: unknown; error?: string | null },
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.push }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: mocks.resource.data,
    error: mocks.resource.error ?? null,
    errorStatus: null,
    loading: false,
    reload: mocks.reload,
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));

import { copyContents } from '../lib/workspaceCopy';
import { DangerZoneSection } from './SecurityDangerZone';
import { WorkspaceCopySection } from './SecurityWorkspaceCopy';

const ready = {
  id: 'copy-1',
  status: 'ready' as const,
  created_at: '2026-12-20T09:00:00Z',
  expires_at: '2026-12-27T09:00:00Z',
  requested_by: 'Mona Adel',
  record_count: 12480,
  file_count: 310,
  size_bytes: 88_290_000,
};

beforeEach(() => {
  mocks.resource = { data: { copies: [], restoreDays: 30 } };
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('Copy of the workspace', () => {
  it('names what a copy holds', () => {
    expect(copyContents(ready)).toBe('12,480 records · 310 files · 84.2 MB');
    expect(copyContents({ ...ready, record_count: 1, file_count: 0, size_bytes: 900 })).toBe(
      '1 record · 1 KB',
    );
  });

  it('starts one', async () => {
    mocks.call.mockResolvedValue({ id: 'copy-1', status: 'queued' });
    render(<WorkspaceCopySection />);
    fireEvent.click(screen.getByRole('button', { name: 'Make a copy' }));
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith('requestWorkspaceExport', {});
  });

  it('asks the server again while one is being made, and lets nobody start a second', () => {
    vi.useFakeTimers();
    mocks.resource = {
      data: { copies: [{ ...ready, status: 'running' }], restoreDays: 30 },
    };
    render(<WorkspaceCopySection />);
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'A copy is being made' }).disabled,
    ).toBe(true);
    act(() => vi.advanceTimersByTime(5_000));
    expect(mocks.reload).toHaveBeenCalledTimes(1);
  });

  it('downloads a finished one through a fresh link', async () => {
    const assign = vi.fn();
    vi.stubGlobal('location', {
      hostname: 'localhost',
      protocol: 'http:',
      origin: 'http://localhost',
      assign,
    });
    mocks.call.mockResolvedValue({ url: '/api/v1/public/system/workspace-exports/copy-1?sig=x' });
    mocks.resource = {
      data: { copies: [ready, { ...ready, id: 'old', status: 'expired' }], restoreDays: 30 },
    };
    render(<WorkspaceCopySection />);
    const list = screen.getByRole('list', { name: 'Copies of the workspace' });
    fireEvent.click(within(list).getByRole('button', { name: /Download the copy of/ }));
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith('getWorkspaceExportLink', { id: 'copy-1' });
    expect(assign).toHaveBeenCalledWith(
      apiUrl('/api/v1/public/system/workspace-exports/copy-1?sig=x'),
    );
  });

  it('says when the list could not load', () => {
    mocks.resource = { error: 'Server is busy' };
    render(<WorkspaceCopySection />);
    expect(screen.getByText('Your copies could not load')).toBeTruthy();
  });
});

describe('Deleting the workspace', () => {
  it('says until when it can be brought back, and asks for the name', async () => {
    mocks.call.mockResolvedValue({ success: true });
    render(
      <MemoryRouter>
        <DangerZoneSection workspaceName="Corner Shop" />
      </MemoryRouter>,
    );
    expect(
      screen.getByText(/You can bring it back from your list of workspaces until/),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Delete workspace' }));
    const dialog = within(screen.getByRole('alertdialog', { name: 'Delete Corner Shop?' }));
    const button = dialog.getByRole<HTMLButtonElement>('button', { name: 'Delete workspace' });
    expect(button.disabled).toBe(true);
    expect(mocks.call).not.toHaveBeenCalled();
    fireEvent.change(dialog.getByRole('textbox'), { target: { value: 'Corner Shop' } });
    fireEvent.click(button);
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith('deleteTenantWorkspace', {
      confirmation_name: 'Corner Shop',
    });
  });

  it.each(['', '   '])('cannot start while the workspace name is blank (%j)', (workspaceName) => {
    render(
      <MemoryRouter>
        <DangerZoneSection workspaceName={workspaceName} />
      </MemoryRouter>,
    );
    const start = screen.getByRole<HTMLButtonElement>('button', { name: 'Delete workspace' });
    expect(start.disabled).toBe(true);
    fireEvent.click(start);
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(mocks.call).not.toHaveBeenCalled();
  });
});
