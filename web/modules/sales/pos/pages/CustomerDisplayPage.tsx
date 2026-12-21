import { useEffect, useRef, useState } from 'react';
import {
  Gift,
  Heart,
  Maximize2,
  Minimize2,
  MonitorSmartphone,
  ShoppingBag,
  Sparkles,
  Star,
} from 'lucide-react';
import { Btn, chromeText, cn, Notice } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { PickList } from '../components/PickList';
import { itemCount, type DisplayState } from '../lib/customerDisplay';
import { displayChannelsSupported, useDisplaySubscriber } from '../lib/useDisplayChannel';
import { lineQuantityLabel } from '../lib/measured';
import { useRegisters } from '../lib/usePos';

const SLIDES = [
  { icon: Heart, title: 'Welcome', line: 'Thank you for shopping with us.' },
  { icon: Star, title: 'Earn as you shop', line: 'Ask about our loyalty programme.' },
  { icon: Gift, title: 'Gift cards', line: 'The easy present, in any amount.' },
] as const;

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

function Welcome({ company }: { readonly company: string }) {
  const reduced = usePrefersReducedMotion();
  const [slide, setSlide] = useState(0);
  useEffect(() => {
    if (reduced) return undefined;
    const timer = window.setInterval(() => setSlide((s) => (s + 1) % SLIDES.length), 6000);
    return () => window.clearInterval(timer);
  }, [reduced]);
  const current = SLIDES[slide] ?? SLIDES[0];
  const Icon = current.icon;
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-4 p-8 text-center">
      {company && (
        <p className={cn(chromeText.sm, 'font-semibold tracking-wide text-ink3 uppercase')}>
          {company}
        </p>
      )}
      <span aria-hidden="true" className="erp-chip erp-chip--solid size-20 rounded-full">
        <Icon className="size-9" />
      </span>
      <p className="erp-hero__title text-4xl font-bold sm:text-5xl">{current.title}</p>
      <p className="max-w-md text-lg text-ink2">{current.line}</p>
      <div className="flex gap-1.5" aria-hidden="true">
        {SLIDES.map((s, i) => (
          <span
            key={s.title}
            className={cn(
              'h-1.5 rounded-full transition-[width,background-color] motion-reduce:transition-none',
              i === slide ? 'w-6 bg-[var(--eh)]' : 'w-1.5 bg-edge2',
            )}
          />
        ))}
      </div>
    </div>
  );
}

function Cart({ state }: { readonly state: DisplayState }) {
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
          <Sparkles className="size-9" />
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

/** No `?register=`: pick the register this screen faces. */
function PickRegister({ onPick }: { readonly onPick: (id: string) => void }) {
  const can = useErpCan();
  const registers = useRegisters();
  const rows = registers.data?.items ?? [];
  return (
    <PickList
      id="pick-register"
      title="Which register does this screen face?"
      what="the registers"
      options={rows.map((register) => ({
        id: String(register.id ?? ''),
        label: String(register['name'] ?? register['register_number'] ?? 'Register'),
      }))}
      loading={registers.loading}
      error={registers.error}
      onRetry={registers.reload}
      onPick={onPick}
      empty={{
        icon: <MonitorSmartphone />,
        title: 'No active registers',
        hint: 'A display follows the till ringing up on one register.',
        action: can('registers:create') ? (
          <ButtonLink to={erpModulePath('pos', 'registers')} size="xs" variant="primary">
            Add a register
          </ButtonLink>
        ) : undefined,
      }}
    />
  );
}

/**
 * `/erp/pos/customer-display?register=…`: the shopper-facing second screen
 * (linear-erp `CustomerDisplay`). It follows the Sell screen ringing up on
 * that register in this browser, over a `BroadcastChannel`; it reads and
 * writes nothing on the server.
 */
export default function CustomerDisplayPage() {
  const [registerId, setRegister] = useQueryParam('register', '');
  const company = useErpCompany()?.name ?? '';
  const states = useDisplaySubscriber(registerId ? [registerId] : []);
  const state = registerId ? states[registerId] : undefined;
  const stage = useRef<HTMLDivElement>(null);
  const [full, setFull] = useState(false);

  useEffect(() => {
    const onChange = () =>
      setFull(document.fullscreenElement === stage.current && stage.current !== null);
    document.addEventListener('fullscreenchange', onChange);
    return () => document.removeEventListener('fullscreenchange', onChange);
  }, []);

  const toggleFull = () => {
    if (document.fullscreenElement) void document.exitFullscreen?.();
    else void stage.current?.requestFullscreen?.().catch(() => undefined);
  };

  const live = state && state.phase !== 'idle' && state.lines.length > 0;

  return (
    <ErpPage
      icon={MonitorSmartphone}
      eyebrow="Point of sale"
      title="Customer display"
      description="Put this on the screen facing the shopper. It shows the cart the till on this register is ringing up in this browser."
      fill={Boolean(registerId)}
      actions={
        registerId && (
          <>
            <Btn variant="quiet" onClick={() => setRegister(null, { push: true })}>
              Change register
            </Btn>
            <Btn
              variant="ghost"
              icon={full ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />}
              onClick={toggleFull}
            >
              {full ? 'Leave full screen' : 'Full screen'}
            </Btn>
          </>
        )
      }
    >
      {!displayChannelsSupported() && (
        <Notice
          className="m-3"
          badge="Unsupported"
          badgeTone="warning"
          title="This browser cannot follow the till"
          description="Open the display in a current Chrome, Edge, Firefox, or Safari."
        />
      )}
      {!registerId ? (
        <PickRegister onPick={(id) => setRegister(id, { push: true })} />
      ) : (
        <div
          ref={stage}
          role="region"
          className="erp-band flex min-h-0 flex-1 flex-col overflow-hidden bg-panel"
          aria-label="Customer display"
        >
          <header className="flex items-center gap-2 border-b border-edge px-4 py-2">
            <ShoppingBag aria-hidden="true" className="size-4 text-[var(--eh-ink)]" />
            <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-semibold text-ink')}>
              {state?.registerName || company || 'Checkout'}
            </span>
            {state?.cashierName && (
              <span className={cn(chromeText.xs, 'text-ink3')}>Served by {state.cashierName}</span>
            )}
            <span
              className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 text-ink3')}
              title={state ? 'Following the till' : 'Waiting for the till'}
            >
              <span
                aria-hidden="true"
                data-tone={state ? 'good' : 'neutral'}
                className="erp-dot size-2 rounded-full"
              />
              {state ? 'Connected' : 'Waiting for the till'}
            </span>
          </header>
          <PanelBoundary what="the cart" resetKeys={[registerId, state?.phase]} bare>
            {state && (live || state.phase === 'paid') ? (
              <Cart state={state} />
            ) : (
              <Welcome company={company} />
            )}
          </PanelBoundary>
        </div>
      )}
    </ErpPage>
  );
}
