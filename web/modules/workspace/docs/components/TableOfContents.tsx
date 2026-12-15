import type { ReactNode } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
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
  if (!headings.length) return null;
  return (
    <nav id={id} aria-label="On this page" className="min-w-0">
      <div className="mb-2 flex items-center justify-between gap-2">
        <p className={cn(chromeText.xs, 'font-semibold tracking-wide text-ink3 uppercase')}>
          On this page
        </p>
        {action}
      </div>
      <ol className="flex flex-col gap-0.5 border-s border-edge">
        {headings.map((heading) => {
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
