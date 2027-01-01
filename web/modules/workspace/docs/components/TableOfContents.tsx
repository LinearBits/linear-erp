import { useState, type ReactNode } from 'react';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';
import { formatCount } from '@erp/kit/format';
import type { TocHeading } from '../lib/markdown';

/** "On this page": the doc's `##`/`###` headings, the current one marked. */
export function TableOfContents({
  id,
  headings,
  active,
  onAnchor,
  action,
}: {
  readonly id?: string | undefined;
  readonly headings: readonly TocHeading[];
  readonly active: string | undefined;
  readonly onAnchor: (id: string) => void;
  /** A control beside the "On this page" label (the reader's hide button). */
  readonly action?: ReactNode;
}) {
  const [query, setQuery] = useState('');
  if (!headings.length) return null;
  const matches = matchTerms(query);
  const visible = headings.filter((heading) => matches(heading.text));
  const currentIndex = headings.findIndex((heading) => heading.id === active);
  const next = headings[currentIndex + 1];
  return (
    <nav id={id} aria-label="On this page" className="min-w-0">
      <div className="mb-2 flex items-center justify-between gap-2">
        <p className={cn(chromeText.xs, 'font-semibold tracking-wide text-ink3 uppercase')}>
          On this page
        </p>
        {action}
      </div>
      {headings.length > 1 && (
        <div className="mb-2 flex flex-col gap-2">
          <SearchField
            id="erp-docs-toc-search"
            name="toc-search"
            label="Find a heading"
            placeholder="Find a heading"
            value={query}
            onChange={setQuery}
          />
          {currentIndex >= 0 && (
            <div className="flex flex-wrap items-center justify-between gap-1">
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {formatCount(currentIndex + 1)} of {formatCount(headings.length)}
              </span>
              {next && (
                <Btn variant="quiet" size="xs" onClick={() => onAnchor(next.id)}>
                  Next section
                </Btn>
              )}
            </div>
          )}
        </div>
      )}
      {visible.length === 0 && (
        <p className={cn(chromeText.sm, 'text-ink3')} role="status">
          No matching headings
        </p>
      )}
      <ol className="flex flex-col gap-0.5 border-s border-edge">
        {visible.map((heading) => {
          const current = heading.id === active;
          return (
            <li key={heading.id}>
              <a
                href={`#${heading.id}`}
                aria-current={current ? 'location' : undefined}
                onClick={(event) => {
                  event.preventDefault();
                  onAnchor(heading.id);
                }}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  '-ms-px block border-s-2 py-1 pe-1 leading-snug',
                  heading.level === 3 ? 'ps-5' : 'ps-3',
                  current
                    ? 'border-[var(--eh)] font-medium text-[var(--eh-ink)]'
                    : 'border-transparent text-ink3 hover:text-ink',
                )}
              >
                {heading.text}
              </a>
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
