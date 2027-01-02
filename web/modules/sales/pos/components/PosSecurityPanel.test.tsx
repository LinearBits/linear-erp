// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import {
  fetchPosSecurityPolicy,
  updatePosSecurityPolicy,
  type PosSecurityPolicy,
} from '../lib/posDeviceApi';
import { PosSecurityPanel } from './PosSecurityPanel';

vi.mock('../lib/posDeviceApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/posDeviceApi')>()),
  fetchPosSecurityPolicy: vi.fn(),
  updatePosSecurityPolicy: vi.fn(),
}));

const STRICT: PosSecurityPolicy = {
  pairingMode: 'admin_only',
  deviceTtlDays: 7,
  allowedCidrs: ['192.168.1.0/24'],
  fingerprintRequired: true,
};
const show = () => {
  render(<PosSecurityPanel canManage />);
  fireEvent.click(screen.getByRole('button', { name: /Till security/ }));
};
const days = () => screen.findByLabelText<HTMLInputElement>(/days/i);
const leaving = () => {
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
};

beforeEach(() => {
  window.localStorage.clear();
  resetErpResourcesForTests();
  vi.mocked(fetchPosSecurityPolicy).mockReset().mockResolvedValue(STRICT);
  vi.mocked(updatePosSecurityPolicy).mockReset();
});
afterEach(cleanup);

describe('PosSecurityPanel', () => {
  it('offers no form to save over rules it could not read', async () => {
    vi.mocked(fetchPosSecurityPolicy).mockRejectedValueOnce(new Error('Server down'));
    show();
    expect(await screen.findByText(/Could not load the till security rules/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Save/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect((await days()).value).toBe('7');
  });

  it('keeps an edit when the rules are read again, and asks before the tab closes', async () => {
    show();
    fireEvent.change(await days(), { target: { value: '14' } });
    vi.mocked(fetchPosSecurityPolicy).mockResolvedValue({ ...STRICT, deviceTtlDays: 5 });
    await act(async () => {
      invalidateErpResources('pos:tenant-security');
      await new Promise((resolve) => setTimeout(resolve, 20));
    });
    expect((await days()).value).toBe('14');
    expect(leaving()).toBe(true);

    vi.mocked(updatePosSecurityPolicy).mockResolvedValue({ ...STRICT, deviceTtlDays: 14 });
    vi.mocked(fetchPosSecurityPolicy).mockResolvedValue({ ...STRICT, deviceTtlDays: 14 });
    fireEvent.submit((await days()).closest('form')!);
    await waitFor(() => expect(leaving()).toBe(false));
    expect((await days()).value).toBe('14');
  });

  it('uses "any" mode, validates TTL and CIDR format, and syncs draft with server response', async () => {
    vi.mocked(fetchPosSecurityPolicy).mockResolvedValue({
      pairingMode: 'any',
      deviceTtlDays: 30,
      allowedCidrs: [],
      fingerprintRequired: false,
    });
    show();
    const select = (await screen.findByLabelText(/How a till is paired/)) as HTMLSelectElement;
    expect(select.value).toBe('any');

    fireEvent.change(await days(), { target: { value: '0' } });
    fireEvent.submit((await days()).closest('form')!);
    expect(await screen.findByText(/whole number of days from 1 to 3650/)).toBeTruthy();
    expect(updatePosSecurityPolicy).not.toHaveBeenCalled();

    fireEvent.change(await days(), { target: { value: '400' } });
    const cidrs = screen.getByLabelText(/Allowed networks/);
    fireEvent.change(cidrs, { target: { value: '192.168.1.10' } });
    fireEvent.submit((await days()).closest('form')!);
    expect(await screen.findByText(/Use CIDR notation with a mask/)).toBeTruthy();
    expect(updatePosSecurityPolicy).not.toHaveBeenCalled();

    fireEvent.change(cidrs, { target: { value: '192.168.1.10/32' } });
    vi.mocked(updatePosSecurityPolicy).mockResolvedValue({
      pairingMode: 'any',
      deviceTtlDays: 365,
      allowedCidrs: ['192.168.1.10/32'],
      fingerprintRequired: false,
    });
    fireEvent.submit((await days()).closest('form')!);
    await waitFor(() => expect(updatePosSecurityPolicy).toHaveBeenCalled());
    expect((await days()).value).toBe('365');
  });
});
