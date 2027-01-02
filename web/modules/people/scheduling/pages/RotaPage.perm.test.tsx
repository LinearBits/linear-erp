// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import RotaPage from './RotaPage';

const seenKeys: Array<string | null> = [];

vi.mock('@erp/hooks/useErpSession', async (original) => ({
  ...(await original<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (perm?: string) => perm !== 'schedules:view',
}));

vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map<string, string>(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    seenKeys.push(key);
    return {
      data: key?.startsWith('entity:Shift:')
        ? { items: [], total: 0, truncated: false }
        : undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
    };
  },
}));

beforeEach(() => {
  seenKeys.length = 0;
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('RotaPage permission gating', () => {
  it('omits Schedule filter and skips Schedule fetch when schedules:view is denied', () => {
    render(
      <MemoryRouter initialEntries={['/erp/scheduling/rota']}>
        <RotaPage />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('combobox', { name: 'Schedule' })).toBeNull();
    expect(seenKeys.some((k) => k?.includes('entity:Schedule:'))).toBe(false);
  });
});
