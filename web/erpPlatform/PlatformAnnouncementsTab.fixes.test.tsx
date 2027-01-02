// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PlatformAnnouncementsTab } from './PlatformAnnouncementsTab';
import { savePlatformAnnouncement } from './api/platformApi';

vi.mock('./api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: [], error: null, loading: false, reload: vi.fn() }),
}));
vi.mock('./api/platformApi', async (original) => ({
  ...(await original<typeof import('./api/platformApi')>()),
  savePlatformAnnouncement: vi.fn(async () => ({ id: 'a1' })),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('PlatformAnnouncementsTab action URL validation', () => {
  it('accepts relative /erp/ action URLs and blocks unsafe schemes', async () => {
    render(
      <PlatformAnnouncementsTab
        canManage
        pendingFor={() => false}
        onMutate={async (spec) => {
          await spec.execute();
        }}
        onConfirmRemoval={async () => undefined}
      />,
    );

    fireEvent.change(screen.getByLabelText(/Title/), { target: { value: 'Notice' } });
    fireEvent.change(screen.getByLabelText(/Message/), { target: { value: 'Body' } });
    fireEvent.change(screen.getByLabelText(/Action URL/), {
      target: { value: 'javascript:alert(1)' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Publish' }));
    expect(savePlatformAnnouncement).not.toHaveBeenCalled();
    expect(screen.getByText(/https:\/\/ URL or a path starting with \//)).toBeTruthy();

    fireEvent.change(screen.getByLabelText(/Action URL/), { target: { value: '/erp/billing' } });
    fireEvent.click(screen.getByRole('button', { name: 'Publish' }));
    await waitFor(() =>
      expect(savePlatformAnnouncement).toHaveBeenCalledWith({
        title: 'Notice',
        message: 'Body',
        severity: 'info',
        action_url: '/erp/billing',
      }),
    );
  });
});
