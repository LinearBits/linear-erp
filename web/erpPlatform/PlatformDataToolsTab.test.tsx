// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpPlatformAccessProvider } from './access';
import { PlatformDataToolsTab } from './PlatformDataToolsTab';

const { browse } = vi.hoisted(() => ({ browse: vi.fn() }));
vi.mock('./api/platformApi', () => ({
  browsePlatformEntity: browse,
  fetchPlatformTenants: vi.fn(),
  exportErpEntities: vi.fn(),
}));
vi.mock('./api/useErpResource', () => ({
  useErpResource: () => ({
    data: [{ id: 'org', name: 'Acme' }],
    loading: false,
    error: null,
    reload: vi.fn(),
  }),
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

afterEach(() => {
  cleanup();
  browse.mockReset();
});
const screenFor = (isOwner: boolean) => (
  <ErpPlatformAccessProvider canManage isOwner={isOwner}>
    <PlatformDataToolsTab />
  </ErpPlatformAccessProvider>
);
const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

describe('Platform record inspector', () => {
  it('loads distinct pages and closes a preview when owner access is revoked', async () => {
    browse
      .mockResolvedValueOnce({ items: [{ id: 'one', name: 'First' }], total: 26 })
      .mockResolvedValueOnce({ items: [{ id: 'two', name: 'Second' }], total: 26 });
    const view = render(screenFor(true));
    click('Inspect records');
    await screen.findByText('Page 1 of 2');
    click('Next');
    await screen.findByText('Page 2 of 2');
    expect(browse.mock.calls[1]?.[1]).toBe(2);
    click('Inspect record 1');
    expect(within(screen.getByRole('dialog')).getByText('Second')).toBeTruthy();
    view.rerender(screenFor(false));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByText('Second')).toBeNull();
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Inspect records' }).disabled,
    ).toBe(true);
  });

  it('shows every field of an inspected record', async () => {
    const fields = ['id', 'name', 'code', 'slug', 'status', 'plan', 'suspended_reason'];
    browse.mockResolvedValueOnce({
      items: [{ id: 'one' }, Object.fromEntries(fields.map((field) => [field, `${field} of two`]))],
      total: 2,
    });
    render(screenFor(true));
    click('Inspect records');
    await screen.findByText('one');
    click('Inspect record 2');
    const record = within(screen.getByRole('dialog'));
    for (const field of fields) expect(record.getByText(`${field} of two`)).toBeTruthy();
  });

  it('cancels a pending read when the requested scope changes and ignores late results', async () => {
    const pending = Promise.withResolvers<unknown>();
    browse.mockReturnValueOnce(pending.promise);
    render(screenFor(true));
    click('Inspect records');
    const signal = browse.mock.calls[0]?.[3] as AbortSignal;
    fireEvent.change(screen.getByLabelText('Target tenant'), { target: { value: 'org' } });
    expect(signal.aborted).toBe(true);
    await act(async () => pending.resolve({ items: [{ id: 'secret' }], total: 1 }));
    expect(screen.queryByText('secret')).toBeNull();
    expect(screen.getByText('No records loaded yet')).toBeTruthy();
  });

  it('distinguishes failed reads from a successful empty response', async () => {
    browse
      .mockRejectedValueOnce(new Error('No permission'))
      .mockResolvedValueOnce({ items: [], total: 0 });
    render(screenFor(true));
    click('Inspect records');
    await screen.findByRole('alert');
    expect(screen.queryByText('No records found')).toBeNull();
    click('Try again');
    await screen.findByText('No records found');
  });
});
