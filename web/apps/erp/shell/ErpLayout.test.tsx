/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { usePageKeys } from '@erp/components/pageKeys';
import * as erpResource from '@erp-platform/api/useErpResource';
import { connectErpWebSocket } from '@erp/platform/wsClient';
import { ErpLayout, handleErpWsEvent } from './ErpLayout';

const session = vi.hoisted(() => ({ current: { status: 'loading' } as Record<string, unknown> }));
const bootstrap = vi.hoisted(() => ({ current: undefined as Record<string, unknown> | undefined }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => session.current,
  useErpBootstrap: () => ({ data: bootstrap.current }),
}));
vi.mock('@erp/hooks/useErpHost', () => ({ usePlatformHostValue: () => ({}) }));
vi.mock('@erp/platform/wsClient', () => ({ connectErpWebSocket: vi.fn() }));
vi.mock('@erp-platform/api/platformApi', () => ({ fetchActiveAnnouncements: vi.fn() }));

afterEach(cleanup);

const pressQuestion = async () => {
  act(() => {
    document.body.dispatchEvent(
      new KeyboardEvent('keydown', { key: '?', shiftKey: true, bubbles: true, cancelable: true }),
    );
  });
  await act(async () => {
    await new Promise((settle) => setTimeout(settle, 0));
  });
};

function DesignerKeys({ open }: { readonly open: () => void }) {
  usePageKeys({ '?': { run: open, label: 'Designer shortcuts' } });
  return <p>Designer</p>;
}

describe('ErpLayout ?', () => {
  it('opens the ERP shortcuts sheet', async () => {
    render(
      <ErpLayout>
        <p>Page</p>
      </ErpLayout>,
    );
    await pressQuestion();
    expect(screen.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeTruthy();
  });

  it('leaves ? to a page that claims it through usePageKeys', async () => {
    const open = vi.fn();
    render(
      <ErpLayout>
        <DesignerKeys open={open} />
      </ErpLayout>,
    );
    await pressQuestion();
    expect(open).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog', { name: 'Keyboard shortcuts' })).toBeNull();
  });

  it('leaves ? to a page listener on the window registered after the shell', async () => {
    const open = vi.fn();
    const claim = (event: KeyboardEvent) => {
      if (event.key !== '?' || event.defaultPrevented) return;
      event.preventDefault();
      open();
    };
    render(
      <ErpLayout>
        <p>Page</p>
      </ErpLayout>,
    );
    window.addEventListener('keydown', claim);
    try {
      await pressQuestion();
      expect(open).toHaveBeenCalledTimes(1);
      expect(screen.queryByRole('dialog', { name: 'Keyboard shortcuts' })).toBeNull();
    } finally {
      window.removeEventListener('keydown', claim);
    }
  });
});

describe('ErpLayout view shortcuts', () => {
  const pressShiftD = () =>
    act(() => {
      document.body.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'D',
          code: 'KeyD',
          shiftKey: true,
          bubbles: true,
          cancelable: true,
        }),
      );
    });

  it('leaves the page alone while a menu popup is open', () => {
    render(
      <ErpLayout>
        <div data-erp-popup="">Menu</div>
      </ErpLayout>,
    );
    const before = document.documentElement.dataset['erpDensity'];
    pressShiftD();
    expect(document.documentElement.dataset['erpDensity']).toBe(before);
  });

  it('cycles the density otherwise', () => {
    render(
      <ErpLayout>
        <p>Page</p>
      </ErpLayout>,
    );
    const before = document.documentElement.dataset['erpDensity'];
    pressShiftD();
    expect(document.documentElement.dataset['erpDensity']).not.toBe(before);
  });
});

describe('ErpLayout backup warning', () => {
  afterEach(() => {
    bootstrap.current = undefined;
  });

  it('shows why the shop has no recent backup until it is hidden', () => {
    bootstrap.current = {
      lateBackup: {
        lastGoodAt: '2026-12-19T23:30:00Z',
        limitHours: 36,
        lastError: 'the disk is full',
      },
    };
    render(
      <ErpLayout>
        <p>Page</p>
      </ErpLayout>,
    );
    const warning = screen.getByRole('alert');
    expect(warning.textContent).toContain('The last good backup of this shop is from');
    expect(warning.textContent).toContain('The last try failed: the disk is full.');
    act(() => screen.getByRole('button', { name: /Hide the backup warning/ }).click());
    expect(screen.queryByRole('alert')).toBeNull();
  });
});

describe('ErpLayout live updates', () => {
  it('batches a burst of writes without delaying permission changes or losing later writes', () => {
    session.current = { status: 'ready', selection: { tenantId: 't1', companyId: 'c1' } };
    const invalidate = vi
      .spyOn(erpResource, 'invalidateErpResources')
      .mockImplementation(() => undefined);
    vi.useFakeTimers();
    try {
      const { unmount } = render(<ErpLayout>Payments</ErpLayout>);
      const notify = vi.mocked(connectErpWebSocket).mock.calls.at(-1)![0];
      const payment = { type: 'entity_change', entity: 'Payment' };
      for (let i = 0; i < 201; i++) notify(payment);
      notify({ type: 'entity_change', data: { entity_name: 'Payment' } });
      notify({ type: 'entity_change', entity: 'JournalEntry' });
      expect(invalidate).not.toHaveBeenCalled();
      notify({ type: 'permission_changed' });
      expect(invalidate).toHaveBeenCalledWith('auth:');
      invalidate.mockClear();
      act(() => void vi.advanceTimersByTime(250));
      expect(invalidate).toHaveBeenCalledExactlyOnceWith('entity:Payment:', 'entity:JournalEntry:');

      notify(payment);
      act(() => void vi.advanceTimersByTime(250));
      expect(invalidate).toHaveBeenCalledTimes(2);
      expect(invalidate).toHaveBeenLastCalledWith('entity:Payment:');
      notify(payment);
      unmount();
      act(() => void vi.advanceTimersByTime(250));
      expect(invalidate).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
      invalidate.mockRestore();
      session.current = { status: 'loading' };
    }
  });

  it('reads everything again after a dropped connection comes back', () => {
    session.current = { status: 'ready', selection: { tenantId: 't1', companyId: 'c1' } };
    const invalidate = vi
      .spyOn(erpResource, 'invalidateErpResources')
      .mockImplementation(() => undefined);
    try {
      render(
        <ErpLayout>
          <p>Page</p>
        </ErpLayout>,
      );
      const [notify, onStatus] = vi.mocked(connectErpWebSocket).mock.calls.at(-1)!;
      act(() => onStatus?.(true));
      notify({ type: 'entity_change', entity: 'Payment' });
      act(() => onStatus?.(false));
      expect(invalidate).not.toHaveBeenCalled();
      act(() => onStatus?.(true));
      expect(invalidate).toHaveBeenCalledExactlyOnceWith('');
    } finally {
      invalidate.mockRestore();
      session.current = { status: 'loading' };
    }
  });
});

describe('handleErpWsEvent', () => {
  it('invalidates announcements, entities, notifications, and permissions from backend WS payloads', () => {
    const spy = vi.spyOn(erpResource, 'invalidateErpResources').mockImplementation(() => undefined);
    try {
      handleErpWsEvent({
        type: 'entity_change',
        data: { entity_name: 'PlatformAnnouncement', action: 'update' },
      });
      expect(spy).toHaveBeenCalledWith('erp:announcements');

      spy.mockClear();
      handleErpWsEvent({
        type: 'entity_change',
        data: { entity_name: 'Product', action: 'updated', entity_id: 'p1' },
      });
      expect(spy).toHaveBeenCalledWith('entity:Product:');

      spy.mockClear();
      handleErpWsEvent({
        type: 'entity_change',
        entity: 'Notification',
        data: { entity_name: 'Notification' },
      });
      expect(spy).toHaveBeenCalledWith('entity:Notification:');

      spy.mockClear();
      handleErpWsEvent({ type: 'notification_created' });
      expect(spy).toHaveBeenCalledWith('entity:Notification:');

      spy.mockClear();
      handleErpWsEvent({ type: 'permission_changed' });
      expect(spy).toHaveBeenCalledWith('bootstrap:');
      expect(spy).toHaveBeenCalledWith('auth:');
      expect(spy).toHaveBeenCalledWith('access:');
      expect(spy).toHaveBeenCalledWith('entity:Role:');
      expect(spy).toHaveBeenCalledWith('entity:UserRole:');
    } finally {
      spy.mockRestore();
    }
  });
});
