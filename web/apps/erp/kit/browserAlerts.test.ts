// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  alertInBackground,
  alertState,
  markTab,
  turnAlertsOff,
  turnAlertsOn,
} from './browserAlerts';

type Permission = 'default' | 'granted' | 'denied';

/** Stands in for the browser: counts what it is asked and what it shows. */
function browser(permission: Permission, answer: Permission = permission) {
  const shown: { title: string; options?: NotificationOptions }[] = [];
  const ask = vi.fn(() => {
    Fake.permission = answer;
    return Promise.resolve(answer);
  });
  class Fake {
    static permission: Permission = permission;
    static requestPermission = ask;
    onclick: (() => void) | null = null;
    constructor(title: string, options?: NotificationOptions) {
      shown.push({ title, options });
    }
    close() {}
  }
  vi.stubGlobal('Notification', Fake);
  return { shown, ask };
}

function setVisible(state: 'visible' | 'hidden') {
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: state });
  document.dispatchEvent(new Event('visibilitychange'));
}

beforeEach(() => {
  window.localStorage.clear();
  document.title = 'Your order · Nile Grill';
});
afterEach(() => {
  setVisible('visible');
  vi.unstubAllGlobals();
});

describe('browser alerts', () => {
  it('are off until somebody asks, and ask the browser only then', async () => {
    const { ask, shown } = browser('default', 'granted');
    expect(alertState('orders')).toBe('off');
    setVisible('hidden');
    expect(alertInBackground('orders', 'Ready')).toBe(false);
    expect(ask).not.toHaveBeenCalled();

    expect(await turnAlertsOn('orders')).toBe('on');
    expect(ask).toHaveBeenCalledTimes(1);
    expect(alertState('orders')).toBe('on');
    // One choice is not another.
    expect(alertState('bookings')).toBe('off');
    expect(alertInBackground('orders', 'Ready', { body: 'Collect it now.', tag: 't' })).toBe(true);
    expect(shown).toEqual([{ title: 'Ready', options: { body: 'Collect it now.', tag: 't' } }]);

    turnAlertsOff('orders');
    expect(alertState('orders')).toBe('off');
    expect(alertInBackground('orders', 'Ready')).toBe(false);
    expect(shown).toHaveLength(1);
  });

  it('do not ask again once the browser allows them', async () => {
    const { ask } = browser('granted');
    expect(alertState('orders')).toBe('off');
    expect(await turnAlertsOn('orders')).toBe('on');
    expect(ask).not.toHaveBeenCalled();
  });

  it('stay off when the person says no, or said no before', async () => {
    const refused = browser('default', 'denied');
    expect(await turnAlertsOn('orders')).toBe('blocked');
    expect(refused.ask).toHaveBeenCalledTimes(1);
    setVisible('hidden');
    expect(alertInBackground('orders', 'Ready')).toBe(false);
    expect(refused.shown).toHaveLength(0);

    const blocked = browser('denied');
    expect(await turnAlertsOn('orders')).toBe('blocked');
    expect(blocked.ask).not.toHaveBeenCalled();

    // Allowed in the browser again, the person still has to choose it here.
    browser('granted');
    expect(alertState('orders')).toBe('off');
  });

  it('show nothing while the page is looked at', async () => {
    const { shown } = browser('granted');
    await turnAlertsOn('orders');
    expect(alertInBackground('orders', 'Ready')).toBe(false);
    expect(shown).toHaveLength(0);
  });

  it('do nothing in a browser without notifications', async () => {
    vi.stubGlobal('Notification', undefined);
    Reflect.deleteProperty(window, 'Notification');
    expect(alertState('orders')).toBe('unsupported');
    expect(await turnAlertsOn('orders')).toBe('unsupported');
    setVisible('hidden');
    expect(alertInBackground('orders', 'Ready')).toBe(false);
  });

  it('do not break the page where a notification cannot be made', async () => {
    browser('granted');
    await turnAlertsOn('orders');
    const made = vi.fn(() => {
      throw new TypeError('Illegal constructor');
    });
    vi.stubGlobal(
      'Notification',
      Object.assign(made, { permission: 'granted', requestPermission: vi.fn() }),
    );
    setVisible('hidden');
    expect(() => alertInBackground('orders', 'Ready')).not.toThrow();
    expect(made).toHaveBeenCalled();
  });

  it('mark the tab until it is looked at again', () => {
    markTab('Your order is ready');
    expect(document.title).toBe('Your order · Nile Grill');
    setVisible('hidden');
    markTab('Your order is being prepared');
    markTab('Your order is ready');
    expect(document.title).toBe('● Your order is ready');
    setVisible('visible');
    expect(document.title).toBe('Your order · Nile Grill');
  });
});
