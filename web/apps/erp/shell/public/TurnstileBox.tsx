import { useEffect, useRef } from 'react';

interface TurnstileApi {
  render: (
    container: HTMLElement,
    options: {
      sitekey: string;
      action?: string;
      callback?: (token: string) => void;
      'expired-callback'?: () => void;
      'error-callback'?: () => void;
    },
  ) => string;
  reset: (widgetId?: string) => void;
  remove: (widgetId?: string) => void;
}

declare global {
  interface Window {
    turnstile?: TurnstileApi;
  }
}

const SCRIPT_SRC = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';

function ensureTurnstileScript(): HTMLScriptElement | null {
  if (typeof window === 'undefined') return null;
  const existing = document.querySelector<HTMLScriptElement>(`script[src="${SCRIPT_SRC}"]`);
  if (existing) return existing;
  const script = document.createElement('script');
  script.src = SCRIPT_SRC;
  script.async = true;
  script.defer = true;
  document.head.appendChild(script);
  return script;
}

/** Explicit Cloudflare Turnstile widget rendered only when the server provides a site key. */
export function TurnstileBox({
  siteKey,
  action,
  resetKey,
  onToken,
}: {
  readonly siteKey: string;
  readonly action: string;
  readonly resetKey: number;
  readonly onToken: (token: string) => void;
}) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const widgetRef = useRef<string | null>(null);
  const onTokenRef = useRef(onToken);
  onTokenRef.current = onToken;

  useEffect(() => {
    const mountWidget = () => {
      const api = window.turnstile;
      if (!api || !containerRef.current || widgetRef.current) return;
      widgetRef.current = api.render(containerRef.current, {
        sitekey: siteKey,
        action,
        callback: (token) => onTokenRef.current(token),
        'expired-callback': () => onTokenRef.current(''),
        'error-callback': () => onTokenRef.current(''),
      });
    };
    if (window.turnstile) {
      mountWidget();
      return () => {
        if (widgetRef.current && window.turnstile) {
          window.turnstile.remove(widgetRef.current);
          widgetRef.current = null;
        }
      };
    }
    const script = ensureTurnstileScript();
    script?.addEventListener('load', mountWidget, { once: true });
    return () => {
      script?.removeEventListener('load', mountWidget);
      if (widgetRef.current && window.turnstile) {
        window.turnstile.remove(widgetRef.current);
        widgetRef.current = null;
      }
    };
  }, [siteKey, action]);

  useEffect(() => {
    if (resetKey > 0 && widgetRef.current && window.turnstile) {
      onTokenRef.current('');
      window.turnstile.reset(widgetRef.current);
    }
  }, [resetKey]);

  return <div ref={containerRef} data-testid="online-order-turnstile" />;
}
