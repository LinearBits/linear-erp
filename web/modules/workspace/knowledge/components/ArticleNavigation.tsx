import { useState, type RefObject } from 'react';
import { ChevronDownIcon, ChevronUpIcon } from 'lucide-react';
import { Btn, Select, chromeText, cn } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { fold } from '@erp/kit/termSearch';
import type { ArticleBlock } from '../lib/articleText';

export function ArticleNavigation({
  blocks,
  article,
}: {
  readonly blocks: readonly ArticleBlock[];
  readonly article: RefObject<HTMLElement | null>;
}) {
  const [query, setQuery] = useState('');
  const [current, setCurrent] = useState(-1);
  const needle = fold(query.trim());
  const headings = blocks.flatMap((block, index) =>
    block.kind === 'heading' ? [{ value: String(index), label: block.text }] : [],
  );
  const matches = needle
    ? blocks.flatMap((block, index) =>
        'text' in block && fold(block.text).includes(needle) ? [index] : [],
      )
    : [];
  const jump = (index: number) => {
    const target = article.current?.querySelector<HTMLElement>(`[data-article-block="${index}"]`);
    if (!target) return;
    target.tabIndex = -1;
    target.focus({ preventScroll: true });
    target.scrollIntoView?.({ block: 'center' });
    setCurrent(index);
  };
  const position = matches.indexOf(current);
  const move = (step: 1 | -1) => {
    const start = position < 0 && step < 0 ? 0 : position;
    const index = matches[(start + step + matches.length) % matches.length];
    if (index !== undefined) jump(index);
  };
  const search = (value: string) => {
    setQuery(value);
    setCurrent(-1);
  };
  return (
    <div className="mb-3 flex flex-wrap items-center gap-2" data-print="hide">
      {headings.length > 1 && (
        <Select
          id="kb-article-section-jump"
          name="section-jump"
          aria-label="Jump to article section"
          className="w-auto max-w-full"
          value=""
          options={[{ value: '', label: 'Jump to section' }, ...headings]}
          onChange={(event) => {
            if (event.target.value) jump(Number(event.target.value));
          }}
        />
      )}
      <SearchField
        label="Find in article"
        placeholder="Find in article"
        value={query}
        onChange={search}
        onClear={() => search('')}
        className="min-w-0 flex-1 basis-40"
        onKeyDown={(event) => {
          if (event.key === 'Enter' && matches.length && !event.nativeEvent.isComposing) {
            event.preventDefault();
            move(event.shiftKey ? -1 : 1);
          }
        }}
      />
      {needle && (
        <div className="flex items-center gap-1">
          <span role="status" className={cn(chromeText.xs, 'text-ink2')}>
            {position >= 0
              ? `${position + 1} of ${matches.length}`
              : matches.length
                ? `${matches.length} matching ${matches.length === 1 ? 'block' : 'blocks'}`
                : 'No matches'}
          </span>
          <Btn
            variant="quiet"
            size="xs"
            disabled={!matches.length}
            aria-label="Previous match"
            icon={<ChevronUpIcon className="size-4" />}
            onClick={() => move(-1)}
          />
          <Btn
            variant="quiet"
            size="xs"
            disabled={!matches.length}
            aria-label="Next match"
            icon={<ChevronDownIcon className="size-4" />}
            onClick={() => move(1)}
          />
        </div>
      )}
    </div>
  );
}
