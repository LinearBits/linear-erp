// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpPlatformAccessProvider } from './access';
import { PlatformGovernanceTab } from './PlatformGovernanceTab';
import type { PlatformAuditLogRow } from './api/platformApi';

interface MockReadState<T> {
  data: T | undefined;
  loading: boolean;
  error: string | null;
  lastError?: string | null;
  reload: () => void;
  updatedAt: number | null;
}

const reads = vi.hoisted(() => new Map<string, MockReadState<unknown>>());

vi.mock('./api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    if (!key) {
      return {
        data: undefined,
        loading: false,
        error: null,
        reload: vi.fn(),
        updatedAt: null,
      };
    }
    return (
      reads.get(key) ?? {
        data: undefined,
        loading: false,
        error: null,
        reload: vi.fn(),
        updatedAt: null,
      }
    );
  },
}));

afterEach(() => {
  cleanup();
  reads.clear();
});

function renderGovernance(isOwner = true) {
  return render(
    <ErpPlatformAccessProvider canManage isOwner={isOwner}>
      <PlatformGovernanceTab />
    </ErpPlatformAccessProvider>,
  );
}

describe('PlatformGovernanceTab detail sheet persistence across reloads', () => {
  it('keeps an open Audit Event detail sheet open and updates its payload on background reload', () => {
    const initialLogs: PlatformAuditLogRow[] = [
      {
        id: 'log-1',
        action: 'tenant_updated',
        entity_name: 'Tenant',
        entity_id: 't-1',
        actor_email: 'before@acme.example',
        tenant_id: 't-1',
      },
    ];
    reads.set('platform:audit-logs', {
      data: initialLogs,
      loading: false,
      error: null,
      reload: vi.fn(),
      updatedAt: 1,
    });

    const view = renderGovernance(true);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect tenant_updated log-1' }));

    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByText(/before@acme\.example/)).toBeTruthy();

    // Simulate in-flight reload where loading flips true before fresh snapshot arrives.
    reads.set('platform:audit-logs', {
      data: undefined,
      loading: true,
      error: null,
      reload: vi.fn(),
      updatedAt: 1,
    });
    view.rerender(
      <ErpPlatformAccessProvider canManage isOwner>
        <PlatformGovernanceTab />
      </ErpPlatformAccessProvider>,
    );
    expect(screen.getByRole('dialog')).toBeTruthy();

    // Deliver a fresh array with brand-new object references and updated fields.
    reads.set('platform:audit-logs', {
      data: [
        {
          id: 'log-1',
          action: 'tenant_updated',
          entity_name: 'Tenant',
          entity_id: 't-1',
          actor_email: 'after@acme.example',
          tenant_id: 't-1',
        },
      ],
      loading: false,
      error: null,
      reload: vi.fn(),
      updatedAt: 2,
    });
    view.rerender(
      <ErpPlatformAccessProvider canManage isOwner>
        <PlatformGovernanceTab />
      </ErpPlatformAccessProvider>,
    );

    const refreshedDialog = screen.getByRole('dialog');
    expect(within(refreshedDialog).getByText(/after@acme\.example/)).toBeTruthy();
  });

  it('keeps an open Cross-Tenant Entity detail sheet open with fresh row data across reload', () => {
    reads.set('platform:audit-logs', {
      data: [],
      loading: false,
      error: null,
      reload: vi.fn(),
      updatedAt: 1,
    });
    reads.set('platform:governance:tenants', {
      data: [{ id: 't-1', name: 'Acme' }],
      loading: false,
      error: null,
      reload: vi.fn(),
      updatedAt: 1,
    });
    reads.set('platform:entity:Tenant:', {
      data: { items: [{ id: 't-1', name: 'Acme v1', tenant_id: 't-1' }], total: 1 },
      loading: false,
      error: null,
      reload: vi.fn(),
      updatedAt: 1,
    });

    const view = renderGovernance(true);
    fireEvent.click(screen.getByRole('button', { name: 'Cross-Tenant Entities' }));
    fireEvent.click(screen.getByRole('button', { name: 'Acme v1' }));

    expect(
      within(screen.getByRole('dialog')).getByLabelText('Record details').textContent,
    ).toContain('Acme v1');

    // Background refresh completes with new item object reference.
    reads.set('platform:entity:Tenant:', {
      data: { items: [{ id: 't-1', name: 'Acme v2', tenant_id: 't-1' }], total: 1 },
      loading: false,
      error: null,
      reload: vi.fn(),
      updatedAt: 2,
    });
    view.rerender(
      <ErpPlatformAccessProvider canManage isOwner>
        <PlatformGovernanceTab />
      </ErpPlatformAccessProvider>,
    );

    expect(
      within(screen.getByRole('dialog')).getByLabelText('Record details').textContent,
    ).toContain('Acme v2');
  });
});
