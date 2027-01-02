// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ShareSettings } from '../lib/sharing';

const SETTINGS: ShareSettings = {
  visibility: 'private',
  members: [],
  linkEnabled: false,
  token: '',
  linkExpiresAt: '',
};

const mocks = vi.hoisted(() => ({
  getSharing: vi.fn(),
  addShareMember: vi.fn(),
}));

vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('../lib/sharing', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/sharing')>()),
  getSharing: mocks.getSharing,
  addShareMember: mocks.addShareMember,
}));

import { ShareSheet } from './ShareSheet';

const settle = () => act(() => new Promise<void>((done) => setTimeout(done, 5)));

afterEach(() => {
  cleanup();
  mocks.getSharing.mockReset();
  mocks.addShareMember.mockReset();
});

describe('ShareSheet stale apply cache guard', () => {
  it('does not write stale workflow settings into another workflow cache after switching workflows', async () => {
    mocks.getSharing.mockResolvedValue(SETTINGS);
    let resolveAdd!: (v: ShareSettings) => void;
    mocks.addShareMember.mockImplementationOnce(
      () =>
        new Promise<ShareSettings>((resolve) => {
          resolveAdd = resolve;
        }),
    );

    const view = render(<ShareSheet workflow={{ id: 'w1', name: 'Flow One' }} onClose={vi.fn()} />);
    await settle();
    fireEvent.change(screen.getByRole('textbox', { name: 'Email of a workspace member' }), {
      target: { value: 'leaked@example.com' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));

    // Switch to w2 before addShareMember for w1 resolves.
    view.rerender(<ShareSheet workflow={{ id: 'w2', name: 'Flow Two' }} onClose={vi.fn()} />);
    await settle();

    await act(async () => {
      resolveAdd({
        visibility: 'private',
        members: [
          {
            userId: 'u-leaked',
            name: 'Leaked Member',
            email: 'leaked@example.com',
            role: 'editor',
            addedAt: '',
          },
        ],
        linkEnabled: false,
        token: '',
        linkExpiresAt: '',
      });
    });
    expect(screen.queryByText('Leaked Member')).toBeNull();
  });
});
