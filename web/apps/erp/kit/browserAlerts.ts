import { useMemo, useState } from 'react';

/* Notifications shown by a page that is open in a tab. There is no push
 * service behind them: nothing arrives once the tab is closed. */

export type AlertState = 'unsupported' | 'blocked' | 'off' | 'on';

const STORE = 'erp:alerts:';
const MARK = '● ';

function notifications(): typeof Notification | null {
  if (typeof window === 'undefined' || !('Notification' in window)) return null;
  return typeof Notification.requestPermission === 'function' ? Notification : null;
}

function chosen(key: string): boolean {
  try {
    return window.localStorage.getItem(STORE + key) === '1';
  } catch {
    return false;
  }
}

function choose(key: string, on: boolean): void {
  try {
    if (on) window.localStorage.setItem(STORE + key, '1');
    else window.localStorage.removeItem(STORE + key);
  } catch {
    // Without storage the choice lasts as long as the permission does not.
  }
}

/** Whether this browser notifies about `key`: the person chose it here and the browser allows it. */
export function alertState(key: string): AlertState {
  const api = notifications();
  if (!api) return 'unsupported';
  if (api.permission === 'denied') return 'blocked';
  return api.permission === 'granted' && chosen(key) ? 'on' : 'off';
}

/** Asks the browser for permission. Call it from a click: browsers refuse the question otherwise. */
export async function turnAlertsOn(key: string): Promise<AlertState> {
  const api = notifications();
  if (!api) return 'unsupported';
  let permission = api.permission;
  if (permission === 'default') {
    permission = await new Promise<NotificationPermission>((resolve) => {
      try {
        // Older Safari answers through the callback and returns nothing.
        const asked = api.requestPermission(resolve) as Promise<NotificationPermission> | undefined;
        asked?.then(resolve, () => resolve(api.permission));
      } catch {
        resolve(api.permission);
      }
    });
  }
  if (permission === 'granted') choose(key, true);
  return alertState(key);
}

export function turnAlertsOff(key: string): void {
  choose(key, false);
}

function show(title: string, options: NotificationOptions): void {
  try {
    const shown = new Notification(title, options);
    shown.onclick = () => {
      window.focus();
      shown.close();
    };
  } catch {
    // Chrome on Android shows a notification through the page's service worker only.
    void navigator.serviceWorker
      ?.getRegistration()
      .then((worker) => worker?.showNotification(title, options))
      .catch(() => undefined);
  }
}

/**
 * Notifies about `key` when the person chose that and the page is out of
 * sight. Reports whether it tried.
 */
export function alertInBackground(
  key: string,
  title: string,
  options: { readonly body?: string; readonly tag?: string } = {},
): boolean {
  if (typeof document === 'undefined' || document.visibilityState !== 'hidden') return false;
  if (alertState(key) !== 'on') return false;
  show(title, options);
  return true;
}

/** Marks the tab with `text` while it is out of sight, until the person looks at it again. */
export function markTab(text: string): void {
  if (typeof document === 'undefined' || document.visibilityState !== 'hidden') return;
  const root = document.documentElement;
  root.dataset.erpTitle ??= document.title;
  document.title = MARK + text;
  const back = () => {
    if (document.visibilityState === 'hidden') return;
    document.removeEventListener('visibilitychange', back);
    const before = root.dataset.erpTitle;
    if (before === undefined) return;
    delete root.dataset.erpTitle;
    if (document.title.startsWith(MARK)) document.title = before;
  };
  document.addEventListener('visibilitychange', back);
}

export interface BrowserAlerts {
  readonly state: AlertState;
  /** Call it from a click. */
  readonly turnOn: () => void;
  readonly turnOff: () => void;
}

/** The person's choice about `key` in this browser, and the buttons that change it. */
export function useBrowserAlerts(key: string): BrowserAlerts {
  const [state, setState] = useState<AlertState>(() => alertState(key));
  return useMemo(
    () => ({
      state,
      turnOn: () => void turnAlertsOn(key).then(setState),
      turnOff: () => {
        turnAlertsOff(key);
        setState(alertState(key));
      },
    }),
    [key, state],
  );
}
