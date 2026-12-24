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
  if (existing) {
    if (existing.dataset.turnstileFailed === '1') {
      existing.remove();
    } else {
      return existing;
    }
  }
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
  onError,
}: {
  readonly siteKey: string;
  readonly action: string;
  readonly resetKey: number;
  readonly onToken: (token: string) => void;
  readonly onError?: ((message: string | null) => void) | undefined;
}) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const widgetRef = useRef<string | null>(null);
  const onTokenRef = useRef(onToken);
  const onErrorRef = useRef(onError);
  onTokenRef.current = onToken;
  onErrorRef.current = onError;

  useEffect(() => {
    const clearWidget = () => {
      if (widgetRef.current && window.turnstile) {
        try {
          window.turnstile.remove(widgetRef.current);
        } catch {
          // Ignore teardown errors if the external widget already unmounted.
        }
        widgetRef.current = null;
      }
    };

    const fail = (message: string) => {
      onTokenRef.current('');
      onErrorRef.current?.(message);
    };

    const mountWidget = () => {
      const api = window.turnstile;
      if (!api || !containerRef.current || widgetRef.current) return;
      try {
        onErrorRef.current?.(null);
        widgetRef.current = api.render(containerRef.current, {
          sitekey: siteKey,
          action,
          callback: (token) => {
            onErrorRef.current?.(null);
            onTokenRef.current(token);
          },
          'expired-callback': () => {
            onTokenRef.current('');
          },
          'error-callback': () => {
            fail('Verification check failed. Please retry.');
          },
        });
      } catch {
        fail('Verification check could not start. Please retry.');
      }
    };

    onTokenRef.current('');
    if (window.turnstile) {
      mountWidget();
      return () => {
        clearWidget();
        onTokenRef.current('');
      };
    }

    const script = ensureTurnstileScript();
    const handleLoad = () => {
      if (window.turnstile) mountWidget();
      else fail('Verification check could not load. Please retry.');
    };
    const handleError = () => {
      if (script) {
        script.dataset.turnstileFailed = '1';
        script.remove();
      }
      fail('Verification check could not load. Check your connection or ad blocker and retry.');
    };
    script?.addEventListener('load', handleLoad, { once: true });
    script?.addEventListener('error', handleError, { once: true });
    // Handle a cached script that finished loading just before listener attach.
    if (window.turnstile) mountWidget();

    return () => {
      script?.removeEventListener('load', handleLoad);
      script?.removeEventListener('error', handleError);
      clearWidget();
      onTokenRef.current('');
    };
  }, [siteKey, action, resetKey]);

  return <div ref={containerRef} data-testid="online-order-turnstile" />;
}
