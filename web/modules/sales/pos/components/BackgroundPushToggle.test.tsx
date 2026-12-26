// @vitest-environment happy-dom
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { BackgroundPushToggle } from './BackgroundPushToggle';

const callErpFunction = vi.fn();
const toastPush = vi.fn();

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<object>()),
  useToast: () => ({ push: toastPush }),
}));

const KEY_A = btoa(String.fromCharCode(1, 2, 3, 4))
  .replace(/\+/g, '-')
  .replace(/\//g, '_')
  .replace(/=+$/, '');
const OLD_KEY_BYTES = new Uint8Array([9, 8, 7, 6]).buffer;

describe('BackgroundPushToggle', () => {
  const origSW = Object.getOwnPropertyDescriptor(navigator, 'serviceWorker');
  const origPushManager = Object.getOwnPropertyDescriptor(window, 'PushManager');
  const origNotification = Object.getOwnPropertyDescriptor(window, 'Notification');

  beforeEach(() => {
    callErpFunction.mockReset();
    Object.defineProperty(window, 'PushManager', {
      configurable: true,
      value: function PushManager() {},
    });
    Object.defineProperty(window, 'Notification', {
      configurable: true,
      value: { requestPermission: vi.fn().mockResolvedValue('granted') },
    });
  });

  afterEach(() => {
    if (origSW) Object.defineProperty(navigator, 'serviceWorker', origSW);
    else delete (navigator as unknown as Record<string, unknown>).serviceWorker;
    if (origPushManager) Object.defineProperty(window, 'PushManager', origPushManager);
    else delete (window as unknown as Record<string, unknown>).PushManager;
    if (origNotification) Object.defineProperty(window, 'Notification', origNotification);
    else delete (window as unknown as Record<string, unknown>).Notification;
  });

  it('waits for installing service worker activation and replaces rotated VAPID subscriptions', async () => {
    const oldUnsubscribe = vi.fn().mockResolvedValue(true);
    const newSub = {
      endpoint: 'https://push.example/new',
      options: { applicationServerKey: new Uint8Array([1, 2, 3, 4]).buffer },
      getKey: () => new Uint8Array([5, 6]).buffer,
      unsubscribe: vi.fn(),
    };
    const oldSub = {
      endpoint: 'https://push.example/old',
      options: { applicationServerKey: OLD_KEY_BYTES },
      unsubscribe: oldUnsubscribe,
    };

    const listeners = new Set<() => void>();
    const installing = {
      state: 'installing',
      addEventListener: (_e: string, fn: () => void) => listeners.add(fn),
      removeEventListener: (_e: string, fn: () => void) => listeners.delete(fn),
    };
    const subscribe = vi.fn().mockResolvedValue(newSub);
    const reg = {
      active: null,
      waiting: null,
      installing,
      pushManager: {
        getSubscription: vi.fn().mockResolvedValue(oldSub),
        subscribe,
      },
    };
    const register = vi.fn().mockResolvedValue(reg);

    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      value: {
        getRegistration: vi.fn().mockResolvedValue(undefined),
        register,
      },
    });

    callErpFunction.mockImplementation((name: string) => {
      if (name === 'getOnlineOrderPushConfig') {
        return Promise.resolve({ enabled: true, public_key: KEY_A, subscribed: false });
      }
      return Promise.resolve({ enabled: true, public_key: KEY_A, subscribed: true });
    });

    render(<BackgroundPushToggle registerId="reg-1" />);

    const btn = await screen.findByRole('button', { name: /alert me when the tab is closed/i });
    fireEvent.click(btn);

    await waitFor(() =>
      expect(register).toHaveBeenCalledWith('/erp-push-sw.js', { scope: '/erp-push/' }),
    );
    // Should NOT subscribe before the worker activates.
    expect(subscribe).not.toHaveBeenCalled();

    await act(async () => {
      installing.state = 'activated';
      for (const fn of listeners) fn();
    });

    await waitFor(() => expect(oldUnsubscribe).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(subscribe).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith(
        'subscribeOnlineOrderPush',
        expect.objectContaining({ register_id: 'reg-1', endpoint: 'https://push.example/new' }),
      ),
    );
    expect(await screen.findByText(/background alerts stay on/i)).toBeTruthy();
  });
});
