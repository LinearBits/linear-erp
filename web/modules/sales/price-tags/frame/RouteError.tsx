import { useState } from 'react';
import type { JSX, ReactNode } from 'react';
import { DownloadIcon, HouseIcon, RotateCwIcon } from 'lucide-react';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { BrandMark } from '../components/app/AppHeader';
import { PAGE_NAMES, navigateTo, routeHref, type AppPage } from '../components/app/appNavigation';
import { isChunkLoadError } from '../lib/chunkLoad';
import {
  BACKUP_OUTCOME_TEXT,
  downloadProjectBackup,
  type BackupOutcome,
} from '../lib/projectBackup';

export function RouteFallback({ page }: { page: AppPage }): JSX.Element {
  return (
    <div className="app-boot" role="status" aria-live="polite">
      <BrandMark size={36} className="app-boot__mark" />
      <span>Loading {PAGE_NAMES[page].toLowerCase()}…</span>
    </div>
  );
}

/**
 * The way out of a crash that does not depend on the studio working: the
 * project as it stands, written straight to the person's downloads.
 */
function BackupButton(): JSX.Element {
  const [outcome, setOutcome] = useState<BackupOutcome | null>(null);
  return (
    <>
      <button
        tabIndex={0}
        type="button"
        className="button"
        onClick={() => setOutcome(downloadProjectBackup())}
      >
        <DownloadIcon size={16} aria-hidden="true" />
        Download a backup of this project
      </button>
      {outcome && (
        <p className="app-state__note" role="status">
          {BACKUP_OUTCOME_TEXT[outcome]}
        </p>
      )}
    </>
  );
}

export function RouteError({ error, page }: { error: Error; page: AppPage }): JSX.Element {
  const stale = isChunkLoadError(error);
  // A replaced build can't lazy-load the dashboard in place either.
  const goHome = () => (stale ? window.location.assign(routeHref('home')) : navigateTo('home'));
  return (
    <main className="app-state">
      <div className="app-state__card" role="alert">
        <BrandMark size={40} />
        <h1>{stale ? 'PriceTag Studio has been updated' : "This page couldn't be displayed"}</h1>
        <p>
          {stale
            ? 'A newer version is available. Reload to pick it up.'
            : 'Something unexpected stopped this page from rendering.'}{' '}
          Your projects are safe — they&rsquo;re saved in this browser, and nothing here deletes
          them.
        </p>
        <div className="app-state__actions">
          <button
            tabIndex={0}
            type="button"
            className="button button--primary"
            onClick={() => window.location.reload()}
          >
            <RotateCwIcon size={16} aria-hidden="true" />
            Reload
          </button>
          <BackupButton />
          {page !== 'home' && (
            <button tabIndex={0} type="button" className="button" onClick={goHome}>
              <HouseIcon size={16} aria-hidden="true" />
              Go to dashboard
            </button>
          )}
        </div>
        {!stale && error.message && (
          <details className="app-state__details">
            <summary>Technical details</summary>
            <code>{error.message}</code>
          </details>
        )}
      </div>
    </main>
  );
}

/**
 * The page-sized fallback for one studio screen. The kit boundary reports the
 * crash, reloads once for a replaced build, and clears when the screen changes.
 */
export function RouteErrorBoundary({
  page,
  children,
}: {
  page: AppPage;
  children: ReactNode;
}): JSX.Element {
  return (
    <PanelBoundary
      what={`the ${PAGE_NAMES[page].toLowerCase()} page`}
      fallback={(_retry, error) => <RouteError error={error} page={page} />}
    >
      {children}
    </PanelBoundary>
  );
}
