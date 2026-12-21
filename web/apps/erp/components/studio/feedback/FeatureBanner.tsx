import { useEffect, useState, type ReactNode } from 'react';
import { XIcon } from 'lucide-react';
import { cn, focusRing } from '@linearbits/sdk/ui';

interface BaseFeatureBannerProps {
  readonly children: ReactNode;
  readonly illustration?: ReactNode | undefined;
  readonly bgAlt?: boolean | undefined;
  readonly defaultDismissed?: boolean | undefined;
  readonly className?: string | undefined;
}

export type FeatureBannerProps = BaseFeatureBannerProps &
  (
    | { readonly dismissable?: false | undefined; readonly storageKey?: never }
    | { readonly dismissable: true; readonly storageKey: string }
  );

function readDismissed(key: string | undefined, fallback: boolean): boolean {
  if (!key || typeof window === 'undefined') return fallback;
  try {
    const raw = window.localStorage.getItem(key);
    return raw === null ? fallback : raw === 'true';
  } catch {
    return fallback;
  }
}

/**
 * FeatureBanner — framed announcement / add-on pack promotion banner whose
 * discriminated union requires a `storageKey` when `dismissable` is true.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/FeatureBanner.tsx`
 * (Apache-2.0).
 */
export function FeatureBanner({
  children,
  illustration,
  bgAlt = false,
  defaultDismissed = false,
  dismissable = false,
  storageKey,
  className,
}: FeatureBannerProps) {
  const [dismissed, setDismissed] = useState(() =>
    dismissable ? readDismissed(storageKey, defaultDismissed) : false,
  );

  useEffect(() => {
    if (dismissable && storageKey) {
      setDismissed(readDismissed(storageKey, defaultDismissed));
    }
  }, [dismissable, storageKey, defaultDismissed]);

  if (dismissable && dismissed) return null;

  const handleDismiss = () => {
    setDismissed(true);
    if (storageKey && typeof window !== 'undefined') {
      try {
        window.localStorage.setItem(storageKey, 'true');
      } catch {
        // Ignore storage quota/privacy failures.
      }
    }
  };

  return (
    <div
      className={cn(
        'relative w-full overflow-hidden rounded-[var(--radius)] border border-border-default px-6 py-6 md:px-8 md:py-7',
        bgAlt ? 'bg-surface-75' : 'bg-surface-100',
        className,
      )}
    >
      {children}
      {illustration}
      {dismissable && storageKey && (
        <button
          tabIndex={0}
          type="button"
          aria-label="Dismiss announcement"
          onClick={handleDismiss}
          className={cn(
            focusRing,
            'absolute end-3 top-3 inline-flex size-7 items-center justify-center rounded text-ink3 transition-colors hover:bg-surface-200 hover:text-ink',
          )}
        >
          <XIcon aria-hidden="true" className="size-4" />
        </button>
      )}
    </div>
  );
}
