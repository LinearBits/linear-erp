// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import GenerateTaxReturnPage from './GenerateTaxReturnPage';

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: undefined, error: null, loading: false, reload: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
  useErpSession: () => ({ status: 'ready', selection: { companyId: 'co-1' } }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
  ErpPanel: ({ children }: { children: ReactNode }) => <section>{children}</section>,
}));
vi.mock('../components/TaxReturnPreview', () => ({ TaxReturnPreview: () => null }));

afterEach(() => {
  cleanup();
  setCompanyTimeZone(undefined);
  vi.useRealTimers();
});

describe('GenerateTaxReturnPage', () => {
  it.each([
    ['Pacific/Pago_Pago', '2026-10-01', '2026-10-31'],
    ['Pacific/Kiritimati', '2026-11-01', '2026-11-30'],
  ])("defaults to the month before the company's in %s", (zone, start, end) => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-01T05:00:00Z'));
    setCompanyTimeZone(zone);
    render(
      <MemoryRouter initialEntries={['/erp/finance/generate-tax-return']}>
        <GenerateTaxReturnPage />
      </MemoryRouter>,
    );
    expect(screen.getByLabelText<HTMLInputElement>(/^From/).value).toBe(start);
    expect(screen.getByLabelText<HTMLInputElement>(/^To/).value).toBe(end);
  });
});
