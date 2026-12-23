import { Link } from 'react-router-dom';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ErpGrid } from '@erp/components/PageKit';
import { docEntry, sectionDocs } from '../lib/catalogIndex';
import { docsPaths } from '../lib/paths';
import { sectionById } from '../lib/sections';
import { ancestorKeys, categoryLabel, neighbours, sectionOf } from '../lib/tree';

const CRUMB_LINK = cn(focusRing, 'rounded-sm hover:text-ink hover:underline');

function PagerCard({
  id,
  direction,
}: {
  readonly id: string | undefined;
  readonly direction: 'previous' | 'next';
}) {
  const entry = id ? docEntry(id) : undefined;
  if (!entry) return <span className="hidden sm:block" />;
  const Icon = direction === 'previous' ? ChevronLeftIcon : ChevronRightIcon;
  return (
    <Link
      to={docsPaths.doc(entry.id)}
      rel={direction === 'previous' ? 'prev' : 'next'}
      className={cn(
        focusRing,
        'flex items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2.5 hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]',
        direction === 'next' && 'flex-row-reverse text-end',
      )}
    >
      <Icon aria-hidden="true" className="size-4 shrink-0 text-ink3 rtl:-scale-x-100" />
      <span className="min-w-0">
        <span className={cn(chromeText.xs, 'block text-ink3')}>
          {direction === 'previous' ? 'Previous' : 'Next'}
        </span>
        <span className={cn(chromeText.sm, 'block truncate font-medium text-[var(--eh-ink)]')}>
          {entry.title}
        </span>
      </span>
    </Link>
  );
}

/** Previous and next doc in the section's sidebar order. */
export function DocPager({ id }: { readonly id: string }) {
  const around = neighbours(sectionDocs(sectionOf(id)), id);
  return (
    <ErpGrid
      as="nav"
      label="More docs"
      min="16rem"
      fit
      className="mt-[calc(var(--erp-section-gap,1.25rem)*2)] border-t border-edge pt-[var(--erp-section-gap,1.25rem)] print:hidden"
    >
      <PagerCard id={around.previous} direction="previous" />
      <PagerCard id={around.next} direction="next" />
    </ErpGrid>
  );
}

/** Docs › section › folders above the open doc. */
export function DocBreadcrumbs({ id }: { readonly id: string }) {
  const section = sectionById(sectionOf(id));
  const first = section ? sectionDocs(section.id)[0] : undefined;
  return (
    <nav aria-label="Doc location" className="mb-3">
      <ol className={cn(chromeText.xs, 'flex flex-wrap items-center gap-1 text-ink3')}>
        <li>
          <Link to={docsPaths.home} className={CRUMB_LINK}>
            Docs
          </Link>
        </li>
        {section && (
          <li className="flex items-center gap-1">
            <ChevronRightIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
            {first ? (
              <Link to={docsPaths.doc(first)} className={CRUMB_LINK}>
                {section.label}
              </Link>
            ) : (
              section.label
            )}
          </li>
        )}
        {ancestorKeys(id).map((key) => (
          <li key={key} className="flex items-center gap-1">
            <ChevronRightIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
            {categoryLabel(key.split('/').pop() ?? key)}
          </li>
        ))}
      </ol>
    </nav>
  );
}
