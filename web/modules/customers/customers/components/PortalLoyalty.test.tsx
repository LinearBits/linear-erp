/** @vitest-environment happy-dom */
import { cleanup, render, screen } from '@testing-library/react';
import { isValidElement, type ReactElement } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { EntityPage } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import type { LoyaltyBalance } from '../lib/customer360';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
const held = vi.hoisted(() => ({
  grants: new Set<string>(['loyaltyreward:edit', 'loyalty:edit']),
  columns: [] as { key: string; render?: (row: Record<string, unknown>) => unknown }[],
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => held.grants.has(permission),
}));
vi.mock('./PortalTable', () => ({
  PortalTable: (props: { columns: typeof held.columns }) => {
    held.columns = props.columns;
    return null;
  },
}));

import { PortalLoyalty } from './PortalLoyalty';

const read = <T,>(data: T): ErpResource<T> => ({
  data,
  error: null,
  errorStatus: null,
  loading: false,
  reload: vi.fn(),
});

const balance = (tier: string): LoyaltyBalance => ({
  points: 120,
  earned: 200,
  redeemed: 80,
  tier,
  status: 'active',
  joinedAt: '2026-01-05',
});

function renderLoyalty(tier: string) {
  render(
    <MemoryRouter>
      <PortalLoyalty
        customerId="c1"
        loyalty={read<LoyaltyBalance | null>(balance(tier))}
        rewards={read<EntityPage>({ items: [], total: 0 } as unknown as EntityPage)}
      />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  held.grants = new Set(['loyaltyreward:edit', 'loyalty:edit']);
  held.columns = [];
});

function redeemButton(
  cost: number,
  extra: Record<string, unknown> = {},
): ReactElement<{ disabled?: boolean }> | null {
  const actions = held.columns.find((c) => c.key === 'actions');
  const out = actions?.render?.({ id: 'r1', name: 'Mug', points_cost: cost, ...extra });
  return isValidElement<{ disabled?: boolean }>(out) ? out : null;
}

describe('PortalLoyalty', () => {
  it('names the tier the account holds', () => {
    renderLoyalty('Gold');
    expect(screen.getByText('Gold')).toBeTruthy();
  });

  it('names the starting tier for an account with no tier set', () => {
    renderLoyalty('');
    expect(screen.getByText('Bronze')).toBeTruthy();
  });

  it('offers redeem only with the reward permission', () => {
    held.grants = new Set(['loyalty:edit']);
    renderLoyalty('Gold');
    expect(held.columns.some((c) => c.key === 'actions')).toBe(false);
  });

  it('keeps a reward that costs points out of reach without the points permission', () => {
    held.grants = new Set(['loyaltyreward:edit']);
    renderLoyalty('Gold');
    expect(redeemButton(50)?.props.disabled).toBe(true);
    expect(redeemButton(0)?.props.disabled).toBe(false);
  });

  it('lets a holder of both permissions redeem an affordable reward', () => {
    renderLoyalty('Gold');
    expect(redeemButton(50)?.props.disabled).toBe(false);
    expect(redeemButton(500)?.props.disabled).toBe(true);
  });

  it('keeps a reward past its expiry out of reach, as the server refuses it', () => {
    renderLoyalty('Gold');
    const past = new Date(Date.now() - 60_000).toISOString();
    const future = new Date(Date.now() + 86_400_000).toISOString();
    expect(redeemButton(50, { expires_at: past })?.props.disabled).toBe(true);
    expect(redeemButton(50, { expires_at: future })?.props.disabled).toBe(false);
  });
});
