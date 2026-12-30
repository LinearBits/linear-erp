/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { addDays, dayLongLabel, localIsoDay } from '@erp/kit/days';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  push: vi.fn(),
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
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));

import { getAuditRetention, periodChoices, periodLabel } from '../lib/auditRetention';
import { LogRetentionSection } from './SecurityLogSection';

const standard = { days: 2557, standard: true, standardDays: 2557, minDays: 365 };

beforeEach(() => {
  mocks.resource = { data: standard };
  mocks.call.mockResolvedValue({
    audit_retention_days: 731,
    audit_retention_is_standard: false,
    audit_retention_standard_days: 2557,
    audit_retention_min_days: 365,
  });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const picker = () => screen.getByRole<HTMLSelectElement>('combobox', { name: /Keep entries for/ });

describe('Audit log period', () => {
  it('names whole years as years and anything else in days', () => {
    expect([365, 366, 731, 2557, 3653].map(periodLabel)).toEqual([
      '1 year',
      '1 year',
      '2 years',
      '7 years',
      '10 years',
    ]);
    expect(periodLabel(400)).toBe('400 days');
  });

  it('offers nothing below the shortest period, and the workspace its own', () => {
    expect(periodChoices(standard).map((c) => c.label)).toEqual([
      'Standard (7 years)',
      '1 year',
      '2 years',
      '3 years',
      '5 years',
      '7 years',
      '10 years',
    ]);
    const own = periodChoices({ ...standard, days: 900, standard: false, minDays: 700 });
    expect(own.map((c) => c.value)).toEqual([0, 731, 900, 1096, 1827, 2557, 3653]);
  });

  it('warns that a shorter period deletes entries, then saves it', async () => {
    render(<LogRetentionSection canEdit />);
    expect(picker().value).toBe('0');
    fireEvent.change(picker(), { target: { value: '731' } });
    const dialog = screen.getByRole('alertdialog');
    expect(dialog.textContent).toContain(dayLongLabel(addDays(localIsoDay(), -731)));
    expect(within(dialog).getByText(/older than 2 years are deleted the next night/)).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Keep for less time' }));
    });
    expect(mocks.call).toHaveBeenCalledWith('updateTenantWorkspacePolicies', {
      audit_retention_days: 731,
    });
    expect(mocks.push).toHaveBeenCalledWith('The audit log is kept for 2 years', 'success');
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('withdraws a pending change if the policy is refreshed or access is lost', () => {
    const view = render(<LogRetentionSection canEdit />);
    expect(screen.getByText(/Workspace standard · 2557 days/)).toBeTruthy();
    fireEvent.change(picker(), { target: { value: '731' } });
    mocks.resource = { data: { ...standard, days: 1096, standard: false } };
    view.rerender(<LogRetentionSection canEdit />);
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByText(/The retention policy changed/)).toBeTruthy();
    fireEvent.change(picker(), { target: { value: '731' } });
    view.rerender(<LogRetentionSection canEdit={false} />);
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('does not warn about a longer period, and keeps the old one when saving fails', async () => {
    mocks.call.mockRejectedValue(new Error('No connection'));
    render(<LogRetentionSection canEdit />);
    fireEvent.change(picker(), { target: { value: '3653' } });
    const dialog = screen.getByRole('alertdialog');
    expect(within(dialog).queryByText(/are deleted the next night/)).toBeNull();
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Apply' }));
    });
    expect(mocks.push).toHaveBeenCalledWith(expect.any(String), 'error');
    expect(picker().value).toBe('0');
  });

  it('is read only for anyone but the owner, and says when it could not load', () => {
    const view = render(<LogRetentionSection canEdit={false} />);
    expect(picker().disabled).toBe(true);
    expect(screen.getByText('Only the workspace owner changes this.')).toBeTruthy();
    mocks.resource = { error: 'Network down' };
    view.rerender(<LogRetentionSection canEdit={false} />);
    expect(screen.getByText('The period could not load')).toBeTruthy();
    expect(screen.getByRole('button', { name: /try again|retry/i })).toBeTruthy();
  });

  it('refuses an answer without a period instead of showing a made-up one', async () => {
    mocks.call.mockResolvedValue({ mfa_enforcement: 'off' });
    await expect(getAuditRetention(new AbortController().signal)).rejects.toThrow(/did not say/);
  });
});
