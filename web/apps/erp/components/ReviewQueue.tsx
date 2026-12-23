import { useEffect, useId, useRef, type ReactNode } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpTone } from '@erp/kit/entity';
import { useFocusRescue } from './focusRescue';
import { ToneDot } from './ToneDot';
import './reviewQueue.css';

interface ReviewQueueProps<T> {
  readonly label: string;
  readonly items: readonly T[];
  readonly itemKey: (item: T, index: number) => string;
  readonly activeIndex: number;
  readonly onSelect: (index: number) => void;
  readonly summary: (item: T) => {
    title: string;
    subtitle: string;
    meta?: string;
    tone?: ErpTone | null | undefined;
  };
  readonly children: (item: T, index: number) => ReactNode;
  readonly leading?: (item: T, index: number) => ReactNode;
  readonly onMenu?: ((item: T, x: number, y: number) => void) | undefined;
}

function revealRow(queue: HTMLUListElement, item: HTMLElement, moveFocus: boolean) {
  if (moveFocus) {
    item.querySelector<HTMLButtonElement>('.erp-review__row')?.focus({ preventScroll: true });
  }
  if (item.offsetTop < queue.scrollTop) queue.scrollTop = item.offsetTop;
  else if (item.offsetTop + item.offsetHeight > queue.scrollTop + queue.clientHeight)
    queue.scrollTop = item.offsetTop + item.offsetHeight - queue.clientHeight;
}

function nextRow(key: string, index: number, count: number) {
  if (key === 'ArrowDown') return index + 1;
  if (key === 'ArrowUp') return index - 1;
  if (key === 'Home') return 0;
  if (key === 'End') return count - 1;
  return undefined;
}

export function ReviewQueue<T>({
  label,
  items,
  itemKey,
  activeIndex,
  onSelect,
  summary,
  children,
  leading,
  onMenu,
}: ReviewQueueProps<T>) {
  const detailId = useId();
  const frame = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLUListElement>(null);
  useFocusRescue(frame, {
    rows: '.erp-review__queue > li',
    fallback: () => list.current?.querySelector<HTMLElement>('li[aria-current="true"]'),
  });
  const active = items[activeIndex];
  const key = active == null ? null : itemKey(active, activeIndex);
  useEffect(() => {
    const queue = list.current;
    const item = queue?.querySelector<HTMLElement>('li[aria-current="true"]');
    if (!queue || !item) return;
    revealRow(queue, item, Boolean(queue.querySelector('.erp-review__row:focus')));
  }, [key, activeIndex]);

  if (active == null) return null;
  return (
    <div ref={frame} className="erp-review-frame">
      <div className="erp-review">
        <ul ref={list} aria-label={label} className="erp-review__queue">
          {items.map((item, index) => {
            const { title, subtitle, meta, tone } = summary(item);
            const current = index === activeIndex;
            return (
              <li
                key={itemKey(item, index)}
                data-row-key={itemKey(item, index)}
                aria-current={current || undefined}
                tabIndex={-1}
                onContextMenu={
                  onMenu
                    ? (event) => {
                        event.preventDefault();
                        onMenu(item, event.clientX, event.clientY);
                      }
                    : undefined
                }
              >
                {leading?.(item, index)}
                <button
                  tabIndex={0}
                  type="button"
                  className={cn('erp-review__row', chromeText.sm, focusRing)}
                  aria-pressed={current}
                  aria-controls={detailId}
                  onClick={() => onSelect(index)}
                  onKeyDown={(event) => {
                    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
                    const next = nextRow(event.key, index, items.length);
                    if (next === undefined) return;
                    event.preventDefault();
                    event.stopPropagation();
                    if (next < 0 || next >= items.length) return;
                    if (next === activeIndex) {
                      const queue = list.current;
                      const row = queue?.children[next];
                      if (queue && row instanceof HTMLElement) revealRow(queue, row, true);
                    } else onSelect(next);
                  }}
                >
                  <span className="erp-review__summary font-medium">
                    <span className="flex min-w-0 items-center gap-1.5">
                      {tone && <ToneDot tone={tone} />}
                      <span className="truncate" title={title}>
                        {title}
                      </span>
                    </span>
                    {meta && <bdi className="erp-review__meta tabular-nums">{meta}</bdi>}
                  </span>
                  {subtitle && (
                    <span
                      className={cn('block truncate text-ink3', chromeText.xs)}
                      title={subtitle}
                    >
                      {subtitle}
                    </span>
                  )}
                </button>
              </li>
            );
          })}
        </ul>
        <section id={detailId} aria-label={summary(active).title} className="erp-review__detail">
          <div key={key}>{children(active, activeIndex)}</div>
        </section>
      </div>
    </div>
  );
}
