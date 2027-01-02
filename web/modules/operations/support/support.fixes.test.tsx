// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const capturedFetchers = vi.hoisted(() => [] as (() => Promise<unknown>)[]);
const listEntitiesMock = vi.hoisted(() => vi.fn(async () => ({ items: [], total: 0 })));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  listEntities: listEntitiesMock,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null, fetcher: (signal: AbortSignal) => Promise<unknown>) => {
    if (key?.startsWith('entity:') && key.endsWith(':desk:active')) {
      capturedFetchers.push(() => fetcher(new AbortController().signal));
    }
    return {
      data: { items: [], total: 0 },
      error: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: null,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { enabledModules: new Set(['tickets', 'support']) } }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import supportModule from './module';
import { StepSheet } from './components/StepSheet';
import SupportDeskPage from './pages/SupportDeskPage';

afterEach(() => {
  cleanup();
  capturedFetchers.length = 0;
  listEntitiesMock.mockClear();
});

describe('support fixes', () => {
  it('allows supportcases:view-only access to Support desk and Queue routes', () => {
    const desk = supportModule.pages.find((p) => p.path === '');
    const queue = supportModule.pages.find((p) => p.path === 'queue');
    expect(desk?.permission).toBeUndefined();
    expect(queue?.permission).toBeUndefined();
  });

  it('requests raw_payload and updated_at on SupportDeskPage active/done queries', async () => {
    render(
      <MemoryRouter initialEntries={['/erp/support']}>
        <SupportDeskPage />
      </MemoryRouter>,
    );
    expect(capturedFetchers.length).toBeGreaterThan(0);
    await capturedFetchers[0]!();
    expect(listEntitiesMock).toHaveBeenCalledWith(
      'Ticket',
      expect.objectContaining({
        fields: expect.arrayContaining(['raw_payload', 'updated_at']),
      }),
    );
  });

  it('disables the resolution textarea in StepSheet while saving', () => {
    render(
      <StepSheet
        name="Ticket"
        state={{
          move: { label: 'Resolve', action: 'resolveTicket', step: 'resolve', reason: 'required' },
          note: 'Fixed',
          setNote: vi.fn(),
          busy: true,
          error: null,
          close: vi.fn(),
          submit: vi.fn(),
        }}
      />,
    );
    expect((screen.getByRole('textbox') as HTMLTextAreaElement).disabled).toBe(true);
  });
});
