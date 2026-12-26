import { useState } from 'react';
import { BellRingIcon } from 'lucide-react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

interface PushConfig {
  readonly enabled: boolean;
  readonly public_key?: string;
  readonly subscribed: boolean;
}

const PUSH_SW_URL = '/erp-push-sw.js';
const PUSH_SW_SCOPE = '/erp-push/';

export function isWebPushSupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    'serviceWorker' in navigator &&
    'PushManager' in window &&
    'Notification' in window
  );
}

function base64UrlToBytes(input: string): Uint8Array<ArrayBuffer> {
  const padding = '='.repeat((4 - (input.length % 4)) % 4);
  const base64 = (input + padding).replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(base64);
  const buffer = new ArrayBuffer(raw.length);
  const out = new Uint8Array(buffer);
  for (let i = 0; i < raw.length; i += 1) out[i] = raw.charCodeAt(i);
  return out;
}

function bufferToBase64Url(buf: ArrayBuffer | null): string {
  if (!buf) return '';
  const bytes = new Uint8Array(buf);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function bytesEqual(a: ArrayBuffer | null | undefined, b: Uint8Array): boolean {
  if (!a || a.byteLength !== b.byteLength) return false;
  const view = new Uint8Array(a);
  for (let i = 0; i < view.length; i += 1) {
    if (view[i] !== b[i]) return false;
  }
  return true;
}

async function waitForActive(reg: ServiceWorkerRegistration): Promise<ServiceWorkerRegistration> {
  if (reg.active?.state === 'activated') return reg;
  const worker = reg.installing ?? reg.waiting ?? reg.active;
  if (!worker) return reg;
  await new Promise<void>((resolve, reject) => {
    const timer = window.setTimeout(
      () => reject(new Error('Background alert service worker took too long to start.')),
      10_000,
    );
    const done = () => {
      window.clearTimeout(timer);
      worker.removeEventListener('statechange', onChange);
    };
    const onChange = () => {
      if (worker.state === 'activated') {
        done();
        resolve();
      } else if (worker.state === 'redundant') {
        done();
        reject(new Error('Background alert service worker failed to activate.'));
      }
    };
    if (worker.state === 'activated') {
      done();
      resolve();
      return;
    }
    worker.addEventListener('statechange', onChange);
  });
  return reg;
}

async function getPushRegistration(): Promise<ServiceWorkerRegistration> {
  const existing = await navigator.serviceWorker.getRegistration(PUSH_SW_SCOPE);
  const reg =
    existing ?? (await navigator.serviceWorker.register(PUSH_SW_URL, { scope: PUSH_SW_SCOPE }));
  return waitForActive(reg);
}

/**
 * Toggle that registers a real Web Push subscription (`/erp-push-sw.js`) so
 * staff receive background alerts for new online orders even when the till
 * browser tab is closed.
 */
export function BackgroundPushToggle({
  registerId,
  className,
}: {
  readonly registerId: string;
  readonly className?: string;
}) {
  const supported = isWebPushSupported();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [subscribedOverride, setSubscribedOverride] = useState<boolean | null>(null);
  const cfg = useErpResource(supported ? 'pos:online-order-push-config' : null, async (signal) => {
    let endpoint = '';
    try {
      const reg = await navigator.serviceWorker.getRegistration(PUSH_SW_SCOPE);
      const sub = await reg?.pushManager.getSubscription();
      endpoint = sub?.endpoint ?? '';
    } catch {
      // Ignore browser SW lookup failures; still query server availability.
    }
    return callErpFunction<PushConfig>('getOnlineOrderPushConfig', { endpoint }, signal);
  });

  if (!supported || !cfg.data?.enabled || !cfg.data.public_key) return null;
  const subscribed = subscribedOverride ?? cfg.data.subscribed;

  const enable = async () => {
    setBusy(true);
    try {
      const perm = await Notification.requestPermission();
      if (perm !== 'granted') {
        toast.push('Allow browser notifications to receive background alerts.', 'warn');
        return;
      }
      const reg = await getPushRegistration();
      const serverKey = base64UrlToBytes(cfg.data!.public_key!);
      let sub = await reg.pushManager.getSubscription();
      if (sub && !bytesEqual(sub.options?.applicationServerKey, serverKey)) {
        await sub.unsubscribe();
        sub = null;
      }
      sub ??= await reg.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: serverKey,
      });
      await callErpFunction('subscribeOnlineOrderPush', {
        register_id: registerId,
        endpoint: sub.endpoint,
        p256dh: bufferToBase64Url(sub.getKey('p256dh')),
        auth: bufferToBase64Url(sub.getKey('auth')),
        user_agent: navigator.userAgent,
      });
      setSubscribedOverride(true);
      toast.push('Background order alerts enabled for this device', 'success');
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'Could not enable background alerts.',
        'error',
      );
    } finally {
      setBusy(false);
    }
  };

  const disable = async () => {
    setBusy(true);
    try {
      const reg = await navigator.serviceWorker.getRegistration(PUSH_SW_SCOPE);
      const sub = await reg?.pushManager.getSubscription();
      if (sub) {
        await callErpFunction('unsubscribeOnlineOrderPush', { endpoint: sub.endpoint });
        await sub.unsubscribe();
      }
      setSubscribedOverride(false);
      toast.push('Background order alerts turned off', 'info');
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'Could not turn off background alerts.',
        'error',
      );
    } finally {
      setBusy(false);
    }
  };

  if (subscribed) {
    return (
      <p
        role="status"
        className={cn(chromeText.xs, 'm-0 flex flex-wrap items-center gap-2 text-ink2', className)}
      >
        <span>Background alerts stay on even when this tab is closed.</span>
        <Btn
          size="xs"
          variant="ghost"
          loading={busy}
          disabled={busy}
          onClick={() => void disable()}
        >
          Turn off
        </Btn>
      </p>
    );
  }
  return (
    <Btn
      size="sm"
      variant="quiet"
      className={cn('w-fit', className)}
      loading={busy}
      disabled={busy}
      onClick={() => void enable()}
    >
      <BellRingIcon aria-hidden="true" className="size-4" />
      Alert me when the tab is closed
    </Btn>
  );
}
