import { Suspense, type ReactNode } from 'react';
import { Loader2Icon, RotateCwIcon, TriangleAlertIcon } from 'lucide-react';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import './regionBoundary.css';
import type { JSX } from 'react';

/**
 * The studio's fallbacks for the kit's `PanelBoundary`. A component that
 * throws takes down everything React is rendering above it, so the canvas,
 * each panel, each dialog and each card sits behind its own boundary: a
 * broken design leaves the rest of the canvas usable, and a broken card
 * leaves the page standing. The boundary reports the crash; these draw it in
 * the studio's own look.
 *
 * The fallback is deliberately quiet — it is a placeholder in a working page,
 * not an error screen — and always offers a way forward.
 */

interface RegionFallbackProps {
  error: Error;
  /** Drops the caught error and renders the children again. */
  retry(): void;
}

/**
 * `PanelBoundary`'s `fallback` for one studio region, named in the person's
 * words, lower case, as it reads in "This <name> can't be shown".
 */
export function regionFallback(name: string): (retry: () => void, error: Error) => ReactNode {
  return function StudioRegionFallback(retry, error) {
    return <RegionFallback name={name} error={error} retry={retry} />;
  };
}

/**
 * A dialog that throws while it renders leaves nothing on screen to click,
 * and the studio underneath is still there and still working — so the
 * fallback is a small sheet of its own whose only job is to let the person
 * close it and carry on. Close also clears the failure, so a dialog that
 * stays mounted while closed does not keep the sheet on screen.
 */
export function dialogFallback(
  name: string,
  onClose: () => void,
): (retry: () => void, error: Error) => ReactNode {
  return function StudioDialogFallback(retry, error) {
    return (
      <div className="region-dialog" role="presentation">
        <div
          className="region-dialog__card"
          role="alertdialog"
          aria-label={`${name} couldn’t be opened`}
        >
          <RegionFallback name={`${name} dialog`} error={error} retry={retry}>
            <button
              tabIndex={0}
              type="button"
              className="button button--small button--primary"
              autoFocus
              onClick={() => {
                retry();
                onClose();
              }}
            >
              Close
            </button>
          </RegionFallback>
        </div>
      </div>
    );
  };
}

/** Stands in for a dialog whose code is still loading. */
export function DialogLoading({ name }: { name: string }): JSX.Element {
  return (
    <div className="region-dialog region-dialog--loading" role="presentation">
      <p className="region-dialog__status" role="status">
        <Loader2Icon size={16} aria-hidden="true" />
        Opening {name}…
      </p>
    </div>
  );
}

export function DialogBoundary({
  name,
  onClose,
  children,
}: {
  name: string;
  onClose(): void;
  children: ReactNode;
}): JSX.Element {
  return (
    <PanelBoundary what={`the ${name} dialog`} fallback={dialogFallback(name, onClose)}>
      <Suspense fallback={<DialogLoading name={name} />}>{children}</Suspense>
    </PanelBoundary>
  );
}

/**
 * One card in a row or grid — a project, a template, a thumbnail. One bad
 * entry should cost its own tile and nothing else, so the fallback keeps to
 * the tile's shape and stays out of the way. A new `resetKey` (the entry
 * changed) draws the card again.
 */
export function CardBoundary({
  name,
  resetKey,
  children,
}: {
  name: string;
  resetKey?: unknown;
  children: ReactNode;
}): JSX.Element {
  return (
    <PanelBoundary
      what={`the ${name}`}
      resetKeys={[resetKey]}
      fallback={(retry, error) => (
        <RegionFallback name={name} error={error} retry={retry} compact />
      )}
    >
      {children}
    </PanelBoundary>
  );
}

/** The default placeholder: says what is missing and offers to draw it again. */
export function RegionFallback({
  name,
  error,
  retry,
  compact = false,
  children,
}: RegionFallbackProps & {
  name: string;
  compact?: boolean | undefined;
  children?: ReactNode | undefined;
}): JSX.Element {
  return (
    <div className={`region-fallback${compact ? ' region-fallback--compact' : ''}`} role="alert">
      <TriangleAlertIcon
        size={compact ? 14 : 18}
        strokeWidth={2}
        className="region-fallback__icon"
        aria-hidden="true"
      />
      <p className="region-fallback__title">This {name} can’t be shown.</p>
      {compact ? null : (
        <p className="region-fallback__body">
          Nothing else has been lost — the rest of the studio still works, and your project is still
          saved.
        </p>
      )}
      <div className="region-fallback__actions">
        <button
          tabIndex={0}
          type="button"
          className="button button--small"
          onClick={retry}
          title="Draw this part of the studio again"
        >
          <RotateCwIcon size={14} aria-hidden="true" />
          Try again
        </button>
        {children}
      </div>
      {error.message ? (
        <details className="region-fallback__details">
          <summary>Technical details</summary>
          <code>{error.message}</code>
        </details>
      ) : null}
    </div>
  );
}
