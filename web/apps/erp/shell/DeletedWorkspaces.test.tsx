/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ restore: vi.fn(), push: vi.fn(), invalidate: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.push }),
}));
vi.mock('@erp/platform/bridgeApi', () => ({ restoreErpWorkspace: mocks.restore }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: mocks.invalidate }));

import { DeletedWorkspaces } from './DeletedWorkspaces';

const shop = {
  tenantId: 't-1',
  tenantName: 'Corner Shop',
  deletedAt: '2026-12-01T10:00:00Z',
  restoreUntil: '2026-12-31T10:00:00Z',
};
const restore = async () => {
  fireEvent.click(screen.getByRole('button', { name: 'Restore Corner Shop' }));
  await act(async () => {});
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('Deleted workspaces', () => {
  it('shows nothing without one', () => {
    const { container } = render(<DeletedWorkspaces workspaces={[]} />);
    expect(container.childElementCount).toBe(0);
  });

  it('says until when it can come back, and brings it back', async () => {
    mocks.restore.mockResolvedValue({ tenantId: 't-1' });
    render(<DeletedWorkspaces workspaces={[shop]} />);
    expect(
      screen.getByText(/bring it back until .*31.*2026|bring it back until .*Dec/),
    ).toBeTruthy();
    await restore();
    expect(mocks.restore).toHaveBeenCalledWith('t-1');
    expect(mocks.push).toHaveBeenCalledWith('Corner Shop is back', 'success');
    expect(mocks.invalidate).toHaveBeenCalledWith('pad:workspaces');
  });

  it('says when another workspace took the web address', async () => {
    mocks.restore.mockResolvedValue({ tenantId: 't-1', lostHost: 'corner' });
    render(<DeletedWorkspaces workspaces={[shop]} />);
    await restore();
    expect(mocks.push.mock.calls[0]?.[0]).toContain('web address "corner" was taken');
  });

  it('keeps the row and shows why when it fails', async () => {
    mocks.restore.mockRejectedValue(new Error('the time to restore this workspace is over'));
    render(<DeletedWorkspaces workspaces={[shop]} />);
    await restore();
    expect(screen.getByRole('alert').textContent).toContain('the time to restore');
    expect(mocks.invalidate).not.toHaveBeenCalled();
  });
});
