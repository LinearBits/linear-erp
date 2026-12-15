import { Suspense } from 'react';
import { useSeoRoute } from '@/hooks/useDocumentTitle';
import { webPageNode } from '@/lib/seo/structuredData';
import { PublicHomePage } from './PublicSitePages';
import '@erp/styles/erp.css';

/**
 * Unauthenticated `/` root entry: renders the public LinearBits platform site
 * directly inside the app router.
 */
export default function PublicRootHome() {
  useSeoRoute(
    'home',
    ({ origin, route }) => [
      webPageNode(origin, { path: route.path, name: route.title, description: route.description }),
    ],
    [],
  );
  return (
    <Suspense fallback={<div className="p-8 text-center text-sm text-ink3">Loading…</div>}>
      <PublicHomePage embedded />
    </Suspense>
  );
}
