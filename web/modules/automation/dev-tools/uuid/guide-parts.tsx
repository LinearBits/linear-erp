import { useCallback, useId, useState, type ReactNode } from 'react';
import { ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';
import {
  ErpSection,
  ErpStack,
  focusSectionHeading,
  useExpandSection,
} from '@erp/components/PageKit';
import { FAQ, RFC_URL } from './guide-content';

const SECTIONS = [
  { id: 'how-to', title: 'How to generate a UUID' },
  { id: 'versions', title: 'UUID versions at a glance' },
  { id: 'anatomy', title: 'What the anatomy decoder shows' },
  { id: 'formats', title: 'Every output format' },
  { id: 'collisions', title: 'Collision odds' },
  { id: 'privacy', title: 'Local generation and account sync' },
  { id: 'limits', title: 'Limits, and what this tool will not do' },
  { id: 'faq', title: 'Frequently asked questions' },
  { id: 'capabilities', title: 'What uuidForge does' },
] as const;

type SectionId = (typeof SECTIONS)[number]['id'];

const sectionTitle = (id: SectionId) => SECTIONS.find((section) => section.id === id)?.title ?? id;

const anchorId = (id: SectionId) => `uuid-guide-${id}`;

export const P = cn(chromeText.sm, 'max-w-[75ch] leading-relaxed text-ink2');
export const CELL =
  'border-b border-edge px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)] align-top';
export const TH = cn(CELL, chromeText.xs, 'text-start font-medium text-ink3');
export const TD = cn(CELL, 'text-ink2');
export const TABLE = cn(chromeText.xs, 'w-full border-collapse');
export const CODE = 'rounded bg-panel2 px-1 font-mono text-[0.92em] text-ink';
const LINK = cn(
  focusRing,
  'rounded-sm font-semibold text-[var(--eh-ink)] underline-offset-2 hover:underline',
);
export const BULLETS = cn(
  chromeText.sm,
  'm-0 grid max-w-[75ch] list-none gap-2 p-0 leading-relaxed text-ink2',
);

export function Rfc9562Link({ className }: { readonly className?: string }) {
  return (
    <a className={className ?? LINK} href={RFC_URL} target="_blank" rel="noopener noreferrer">
      RFC 9562
    </a>
  );
}

export function GuideSection({
  id,
  count,
  actions,
  children,
}: {
  readonly id: SectionId;
  readonly count?: number;
  readonly actions?: ReactNode;
  readonly children: ReactNode;
}) {
  return (
    <ErpSection
      id={id}
      domId={anchorId(id)}
      title={sectionTitle(id)}
      count={count}
      actions={actions}
      padded
      className="scroll-mt-3"
    >
      <ErpStack tight>{children}</ErpStack>
    </ErpSection>
  );
}

export function Bullets({
  items,
  dot,
}: {
  readonly items: readonly string[];
  readonly dot: string;
}) {
  return (
    <ul className={BULLETS}>
      {items.map((item) => (
        <li className="grid grid-cols-[0.75rem_minmax(0,1fr)] gap-2.5" key={item}>
          <span className={cn('mt-[0.55em] size-1.5 rounded-full', dot)} aria-hidden="true" />
          <span>{item}</span>
        </li>
      ))}
    </ul>
  );
}

function useJumpTo(): (id: SectionId) => void {
  const expand = useExpandSection();
  return useCallback(
    (id: SectionId) => {
      expand(id, anchorId(id));
      focusSectionHeading(anchorId(id), { preventScroll: true });
    },
    [expand],
  );
}

export function GuideContents() {
  const jumpTo = useJumpTo();
  return (
    <nav aria-label="Guide sections" className="p-[var(--erp-panel-pad,0.75rem)]">
      <ol className="m-0 flex list-none flex-col gap-0.5 p-0">
        {SECTIONS.map(({ id, title }, index) => (
          <li key={id}>
            <button
              tabIndex={0}
              type="button"
              onClick={() => jumpTo(id)}
              className={cn(
                focusRing,
                chromeText.xs,
                'flex w-full items-baseline gap-2 rounded-sm px-1.5 py-1 text-start text-ink2 hover:bg-panel2 hover:text-ink',
              )}
            >
              <span className="erp-num w-4 shrink-0 text-ink3">{index + 1}</span>
              <span className="min-w-0">{title}</span>
            </button>
          </li>
        ))}
      </ol>
    </nav>
  );
}

export function FaqList({ open }: { readonly open: boolean }) {
  const baseId = useId();
  const [query, setQuery] = useState('');
  const matches = matchTerms(query);
  const visible = FAQ.flatMap((entry, index) =>
    matches(entry.question, entry.answer) ? [{ entry, index }] : [],
  );
  const [expanded, setExpanded] = useState<ReadonlySet<number>>(
    () => new Set(open ? FAQ.map((_, index) => index) : []),
  );
  const toggle = (index: number) =>
    setExpanded((previous) => {
      const next = new Set(previous);
      if (!next.delete(index)) next.add(index);
      return next;
    });
  return (
    <div className="divide-y divide-edge">
      <SearchField
        id="uuid-guide-search"
        name="guide-search"
        value={query}
        onChange={setQuery}
        label="Search questions"
        placeholder="Search questions and answers"
      />
      {visible.length === 0 && (
        <p role="status" className={P}>
          No matching questions
        </p>
      )}
      {visible.map(({ entry, index }) => {
        const isOpen = expanded.has(index);
        const answerId = `${baseId}-answer-${index}`;
        return (
          <div key={entry.question} className="py-[var(--erp-cell-y,0.4rem)] first:pt-0 last:pb-0">
            <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
              <button
                tabIndex={0}
                type="button"
                aria-expanded={isOpen}
                aria-controls={answerId}
                onClick={() => toggle(index)}
                className={cn(
                  focusRing,
                  'flex w-full items-start gap-1.5 rounded-sm py-1 text-start hover:text-[var(--eh-ink)]',
                )}
              >
                <ChevronRightIcon
                  aria-hidden="true"
                  className={cn(
                    'mt-0.5 size-3.5 shrink-0 text-ink3 transition-transform motion-reduce:transition-none',
                    isOpen ? 'rotate-90' : 'rtl:-scale-x-100',
                  )}
                />
                <span className="min-w-0">{entry.question}</span>
              </button>
            </h3>
            <p id={answerId} hidden={!isOpen} className={cn(P, 'pb-1 ps-5')}>
              {entry.answer}
            </p>
          </div>
        );
      })}
    </div>
  );
}
