import { useEffect, useRef, useState } from 'react';
import { GiftIcon, HeartIcon, SparklesIcon, StarIcon, type LucideIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { itemCount, type DisplayOffer, type DisplayState } from '../lib/customerDisplay';
import { lineQuantityLabel } from '../lib/measured';

interface Slide {
  readonly icon: LucideIcon;
  readonly title: string;
  readonly line: string;
  /** What the shop must have on for this to be true; null is always said. */
  readonly offer: DisplayOffer | null;
}

const SLIDES: readonly [Slide, ...Slide[]] = [
  { icon: HeartIcon, title: 'Welcome', line: 'Thank you for shopping with us.', offer: null },
  {
    icon: StarIcon,
    title: 'Earn as you shop',
    line: 'Ask about our loyalty programme.',
    offer: 'loyalty',
  },
  {
    icon: GiftIcon,
    title: 'Gift cards',
    line: 'The easy present, in any amount.',
    offer: 'gift-cards',
  },
];

function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState(
    () =>
      typeof window !== 'undefined' &&
      window.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true,
  );
  useEffect(() => {
    const query = window.matchMedia?.('(prefers-reduced-motion: reduce)');
    if (!query) return undefined;
    const onChange = () => setReduced(query.matches);
    query.addEventListener('change', onChange);
    return () => query.removeEventListener('change', onChange);
  }, []);
  return reduced;
}

export function ShopperWelcome({
  shop,
  offers,
}: {
  readonly shop: string;
  readonly offers: readonly DisplayOffer[];
}) {
  const reduced = usePrefersReducedMotion();
  const slides = SLIDES.filter((s) => s.offer === null || offers.includes(s.offer));
  const [slide, setSlide] = useState(0);
  useEffect(() => {
    if (reduced || slides.length < 2) return undefined;
    const timer = window.setInterval(() => setSlide((s) => (s + 1) % slides.length), 6000);
    return () => window.clearInterval(timer);
  }, [reduced, slides.length]);
  const current = slides[slide] ?? SLIDES[0];
  const Icon = current.icon;
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-4 p-8 text-center">
      {shop && <p className="text-2xl font-semibold text-ink2">{shop}</p>}
      <span aria-hidden="true" className="erp-chip erp-chip--solid size-20 rounded-full">
        <Icon className="size-9" />
      </span>
      <p className="erp-hero__title text-4xl font-bold sm:text-5xl">{current.title}</p>
      <p className="max-w-md text-lg text-ink2">{current.line}</p>
      {slides.length > 1 && (
        <div className="flex gap-1.5" aria-hidden="true">
          {slides.map((s) => (
            <span
              key={s.title}
              className={cn(
                'h-1.5 rounded-full transition-[width,background-color] motion-reduce:transition-none',
                s === current ? 'w-6 bg-[var(--eh)]' : 'w-1.5 bg-edge2',
              )}
            />
          ))}
        </div>
      )}
    </div>
  );
}

export function ShopperCart({ state }: { readonly state: DisplayState }) {
  const money = (value: number | null) =>
    value === null ? '—' : formatMoney(value, state.currency || undefined);
  const list = useRef<HTMLOListElement>(null);
  const count = itemCount(state.lines);
  useEffect(() => {
    list.current?.lastElementChild?.scrollIntoView({ block: 'nearest' });
  }, [state.lines.length]);

  if (state.phase === 'paid') {
    return (
      <div
        className="flex flex-1 flex-col items-center justify-center gap-3 p-8 text-center"
        role="status"
      >
        <span aria-hidden="true" className="erp-chip erp-chip--solid size-20 rounded-full">
          <SparklesIcon className="size-9" />
        </span>
        <p className="erp-hero__title text-5xl font-bold">Thank you!</p>
        <p className="text-2xl font-semibold tabular-nums text-ink">{money(state.total)}</p>
        {state.change !== null && state.change > 0 && (
          <p className="text-xl text-ink2">
            Your change:{' '}
            <span className="font-semibold tabular-nums text-ink">{money(state.change)}</span>
          </p>
        )}
      </div>
    );
  }

  return (
    <div className="grid min-h-0 flex-1 gap-4 p-4 sm:p-6 lg:grid-cols-[minmax(0,1fr)_minmax(18rem,26rem)]">
      <section aria-label="Your items" className="flex min-h-0 flex-col gap-2">
        <h2 className="text-lg font-semibold text-ink">
          Your items <span className="font-normal text-ink3">· {formatQuantity(count)}</span>
        </h2>
        <ol
          ref={list}
          aria-label="Your items"
          className="flex min-h-0 flex-col gap-1.5 overflow-y-auto pe-1"
        >
          {state.lines.map((line, i) => (
            <li
              key={`${line.name}-${i}`}
              className="erp-card flex items-center gap-3 rounded-[var(--radius)] border px-3 py-2.5"
            >
              <span
                aria-hidden="true"
                className="erp-chip h-9 min-w-9 shrink-0 px-1.5 text-sm font-semibold whitespace-nowrap tabular-nums"
              >
                {lineQuantityLabel(line)}
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-base font-medium text-ink">{line.name}</span>
                {line.unitPrice !== null && (
                  <span className={cn(chromeText.sm, 'block text-ink3 tabular-nums')}>
                    {`${lineQuantityLabel(line)} × ${money(line.unitPrice)}${line.unit ? `/${line.unit}` : ''}`}
                  </span>
                )}
              </span>
              <span className="erp-num text-lg font-semibold text-ink">{money(line.amount)}</span>
            </li>
          ))}
        </ol>
      </section>
      <section
        aria-label="Total"
        className="erp-hero flex flex-col justify-end gap-2 rounded-[var(--radius)] border p-5"
      >
        {state.customerName && (
          <p className={cn(chromeText.sm, 'text-ink2')}>
            Hello, <span className="font-semibold text-ink">{state.customerName}</span>
          </p>
        )}
        <dl className="m-0 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 text-base">
          <dt className="text-ink3">Subtotal</dt>
          <dd className="erp-num m-0 text-ink2">{money(state.subtotal)}</dd>
          <dt className="text-ink3">{state.taxIncluded ? 'Tax included' : 'Tax'}</dt>
          <dd className="erp-num m-0 text-ink2">{money(state.tax)}</dd>
        </dl>
        <p className="mt-2 text-sm font-medium text-ink3">Total</p>
        <p
          className="erp-hero__title text-5xl leading-none font-bold tabular-nums sm:text-6xl"
          aria-live="polite"
        >
          {money(state.total)}
        </p>
        {state.phase === 'paying' && (
          <p
            className="mt-2 inline-flex items-center gap-2 text-base font-medium text-[var(--eh-ink)]"
            role="status"
          >
            <span
              className="erp-dot size-2.5 animate-pulse rounded-full motion-reduce:animate-none"
              data-tone="accent"
            />
            Ready for payment
          </p>
        )}
      </section>
    </div>
  );
}
