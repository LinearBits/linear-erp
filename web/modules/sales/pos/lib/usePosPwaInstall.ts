import { useCallback, useEffect, useState } from 'react';

interface BeforeInstallPromptEvent extends Event {
  prompt(): Promise<void>;
  readonly userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

const POS_MANIFEST_HREF = '/pos-manifest.webmanifest';

function isStandaloneDisplay(): boolean {
  if (typeof window === 'undefined') return false;
  const mq = window.matchMedia?.('(display-mode: standalone)');
  const iosStandalone = (window.navigator as { standalone?: boolean }).standalone === true;
  return Boolean(mq?.matches || iosStandalone);
}

/**
 * Activates the dedicated POS web manifest while the shop terminal is open and
 * exposes a one-click PWA install trigger when the browser offers one.
 */
export function usePosPwaInstall(tillOpen = false) {
  const [deferredPrompt, setDeferredPrompt] = useState<BeforeInstallPromptEvent | null>(null);
  const [installed, setInstalled] = useState<boolean>(isStandaloneDisplay);

  useEffect(() => {
    if (typeof document === 'undefined') return;
    const link = document.querySelector<HTMLLinkElement>('link[rel="manifest"]');
    const previousHref = link?.getAttribute('href') ?? null;
    let created: HTMLLinkElement | null = null;
    if (link) {
      link.setAttribute('href', POS_MANIFEST_HREF);
    } else {
      created = document.createElement('link');
      created.rel = 'manifest';
      created.href = POS_MANIFEST_HREF;
      document.head.appendChild(created);
    }
    return () => {
      if (created) {
        created.remove();
      } else if (link && previousHref) {
        link.setAttribute('href', previousHref);
      }
    };
  }, []);

  useEffect(() => {
    if (typeof window === 'undefined') return;
    const onPrompt = (event: Event) => {
      event.preventDefault();
      setDeferredPrompt(event as BeforeInstallPromptEvent);
    };
    const onInstalled = () => {
      setInstalled(true);
      setDeferredPrompt(null);
    };
    window.addEventListener('beforeinstallprompt', onPrompt);
    window.addEventListener('appinstalled', onInstalled);
    return () => {
      window.removeEventListener('beforeinstallprompt', onPrompt);
      window.removeEventListener('appinstalled', onInstalled);
    };
  }, []);

  useEffect(() => {
    if (
      typeof window === 'undefined' ||
      typeof caches === 'undefined' ||
      window.navigator.onLine === false
    ) {
      return;
    }
    const urls = new Set<string>([POS_MANIFEST_HREF]);
    const collect = (raw: string | null) => {
      if (!raw) return;
      try {
        const parsed = new URL(raw, window.location.origin);
        if (
          parsed.origin === window.location.origin &&
          !parsed.search &&
          /^\/assets\/.*\.(?:js|mjs|css|wasm|woff2)$/.test(parsed.pathname)
        ) {
          urls.add(parsed.pathname);
        }
      } catch {
        // Ignore malformed URLs.
      }
    };
    document
      .querySelectorAll('script[src],link[rel="modulepreload"][href],link[rel="stylesheet"][href]')
      .forEach((el) => {
        collect(el.getAttribute('src') ?? el.getAttribute('href'));
      });
    const timer = window.setTimeout(() => {
      // The sell screen loads in pieces after the PIN: keep every piece that arrived.
      for (const entry of performance.getEntriesByType?.('resource') ?? []) collect(entry.name);
      void (async () => {
        try {
          const assetCache = await caches.open('linear-learn-lazy-assets-v2');
          const manifestCache = await caches.open('linear-pos-manifest-v1');
          for (const url of urls) {
            const target = url === POS_MANIFEST_HREF ? manifestCache : assetCache;
            if (await target.match(url)) continue;
            const res = await fetch(url, { credentials: 'same-origin' });
            if (res.ok && res.status === 200) {
              await target.put(url, res);
            }
          }
        } catch {
          // Best-effort offline pre-warm; never interfere with the till.
        }
      })();
    }, 1_500);
    return () => window.clearTimeout(timer);
  }, [tillOpen]);

  const install = useCallback(async (): Promise<'accepted' | 'dismissed' | 'manual'> => {
    if (!deferredPrompt) return 'manual';
    await deferredPrompt.prompt();
    const { outcome } = await deferredPrompt.userChoice;
    setDeferredPrompt(null);
    if (outcome === 'accepted') setInstalled(true);
    return outcome;
  }, [deferredPrompt]);

  return {
    installed,
    canPromptInstall: deferredPrompt !== null && !installed,
    install,
  };
}
