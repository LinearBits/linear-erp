import { useEffect, useRef, useState, type FormEvent, type RefObject } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from 'react-router-dom';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { ErpApiError } from '@erp-platform/api/http';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
import { Btn, chromeText, cn, Field, Skeleton, TextArea, TextInput } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Segments } from '@erp/components/Segments';
import { bookingError } from './bookingParts';
import { CompanyPanel } from './CompanyPage';
import {
  quoteOrder,
  sendOrder,
  type OnlineOrderType,
  type OrderPage,
  type PricedOrder,
  type QuoteLine,
} from './orderApi';
import { groupsOf, keepBasket, setQuantity, unitPrice, type Basket } from './orderBasket';
import { QuantityStepper } from './OrderItemSheet';
import { leaveToPay } from './OrderPay';
import { LineDetail, OrderTotals, orderTime } from './orderParts';
import { TurnstileBox } from './TurnstileBox';

const QUOTE_AFTER_MS = 350;

/** Why the server refused, when the page has to act on it. */
function refusal(err: unknown): string {
  const details = err instanceof ErpApiError ? err.details : null;
  const reason = (details as { readonly reason?: unknown } | null)?.reason;
  return typeof reason === 'string' ? reason : '';
}

const asked = (basket: Basket): readonly QuoteLine[] =>
  basket.lines.map(({ key: _key, ...line }) => line);

/** Waits until the basket has rested, unless it changes or the page closes first. */
function rested(signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const timer = window.setTimeout(resolve, QUOTE_AFTER_MS);
    signal.addEventListener('abort', () => {
      window.clearTimeout(timer);
      reject(signal.reason);
    });
  });
}

/** The server's price of the basket, read again a moment after it changes. */
function useQuote(link: string, basket: Basket, attempt: number, onMenuChanged: () => void) {
  const { queryClient } = useAppRuntime();
  const body = JSON.stringify({ order_type: basket.orderType, lines: asked(basket) });
  const query = useQuery<PricedOrder>(
    {
      queryKey: ['erp', 'guest', 'order-quote', link, attempt, body],
      queryFn: async ({ signal }) => {
        await rested(signal);
        return quoteOrder(
          link,
          JSON.parse(body) as { order_type: OnlineOrderType; lines: QuoteLine[] },
          signal,
        );
      },
      // The last total stays on screen while the next one is worked out.
      placeholderData: (previous) => previous,
      ...LIVE_QUERY,
    },
    queryClient,
  );
  const failure = query.error;
  const changed = useRef(onMenuChanged);
  changed.current = onMenuChanged;
  useEffect(() => {
    if (refusal(failure) === 'menu_changed') changed.current();
  }, [failure]);
  return {
    priced: query.data ?? null,
    error: failure ? bookingError(failure, 'Could not work out the total.') : null,
    /** The total on screen is that of the basket on screen. */
    current: query.isSuccess && !query.isPlaceholderData,
  };
}

/** The basket, who it is for and when, and the button that sends it. */
export function OrderCheckout({
  link,
  page,
  basket,
  headingRef,
  onBasket,
  onReload,
}: {
  readonly link: string;
  readonly page: OrderPage;
  readonly basket: Basket;
  readonly headingRef: RefObject<HTMLHeadingElement | null>;
  readonly onBasket: (next: Basket) => void;
  /** Reads the menu and the times again. */
  readonly onReload: () => void;
}) {
  const navigate = useNavigate();
  const [when, setWhen] = useState('');
  const [name, setName] = useState('');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [address, setAddress] = useState('');
  const [note, setNote] = useState('');
  const [website, setWebsite] = useState('');
  const [byCard, setByCard] = useState(false);
  const [turnstileToken, setTurnstileToken] = useState('');
  const [captchaReset, setCaptchaReset] = useState(0);
  const [captchaError, setCaptchaError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const quote = useQuote(link, basket, attempt, onReload);
  const { priced } = quote;
  const zone = page.company.time_zone;
  const delivery = basket.orderType === 'delivery';
  const needsCaptcha = Boolean(page.turnstile_site_key);
  const money = (n: number) => formatMoney(n, page.currency);
  // A time that passed while the page stood open is no longer among them.
  const time = page.times.includes(when) ? when : '';
  const payOnline = page.payment === 'online' || (page.payment === 'choice' && byCard);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !quote.current || !priced || priced.missing > 0) return;
    if (needsCaptcha && !turnstileToken) {
      setCaptchaError('Complete the verification check before sending your order.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const visit = await sendOrder(link, {
        order_type: basket.orderType,
        lines: asked(basket),
        total: priced.total,
        wanted_at: time,
        name,
        phone,
        ...(page.emails && email.trim() ? { email: email.trim() } : {}),
        address: delivery ? address : '',
        note,
        website,
        request_id: basket.requestId,
        ...(payOnline ? { pay_online: true } : {}),
        ...(turnstileToken ? { turnstile_token: turnstileToken } : {}),
      });
      keepBasket(link, null);
      const token = visit.token ?? '';
      // The order's own page comes first, so Back from the payment page lands on it.
      void navigate(`/erp/order/status#${token}`);
      if (token && visit.pay?.state === 'awaiting' && visit.pay.can_pay)
        // When this fails, the order's page offers the payment again.
        await leaveToPay(token).catch(() => undefined);
    } catch (err) {
      setError(bookingError(err, 'Could not send your order. Please try again.'));
      setBusy(false);
      if (needsCaptcha) setCaptchaReset((n) => n + 1);
      if (refusal(err) === 'price_changed') setAttempt((n) => n + 1);
      else if (err instanceof ErpApiError && (err.status === 422 || err.status === 409)) onReload();
    }
  };

  const items = new Map(page.items.map((item) => [item.id, item]));
  return (
    <CompanyPanel label="Your basket">
      <h2
        ref={headingRef}
        tabIndex={-1}
        className="m-0 text-base font-semibold text-ink outline-none"
      >
        Your basket
      </h2>
      <ul className="m-0 flex list-none flex-col divide-y divide-edge/60 p-0">
        {basket.lines.map((line) => {
          const item = items.get(line.product_id);
          if (!item) return null;
          const variant = item.variants?.find((v) => v.id === line.variant_id);
          const label = variant ? `${item.name} · ${variant.name}` : item.name;
          return (
            <li key={line.key} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2">
              <span className="min-w-0 flex-1 basis-40">
                <span dir="auto" className="block text-sm font-medium break-words text-ink">
                  {label}
                </span>
                <LineDetail
                  choices={groupsOf(page, item)
                    .flatMap((g) => g.options)
                    .filter((o) => line.option_ids.includes(o.id))
                    .map((o) => o.name)}
                  note={line.note}
                />
              </span>
              <QuantityStepper
                name={label}
                value={line.quantity}
                min={0}
                onChange={(next) =>
                  onBasket({ ...basket, lines: setQuantity(basket.lines, line.key, next) })
                }
              />
              <span className="min-w-20 text-end text-sm tabular-nums text-ink">
                {money(unitPrice(page, item, line) * line.quantity)}
              </span>
            </li>
          );
        })}
        {priced?.lines
          .filter((line) => line.delivery_fee && delivery)
          .map((line) => (
            <li key="delivery-fee" className="flex items-center gap-3 py-2 text-sm text-ink">
              <span dir="auto" className="flex-1">
                {line.name}
              </span>
              <span className="tabular-nums">{money(line.gross)}</span>
            </li>
          ))}
      </ul>
      {quote.error ? (
        <div className="flex flex-col items-start gap-2">
          <ErpFormError quiet>{quote.error}</ErpFormError>
          <Btn size="sm" variant="ghost" onClick={() => setAttempt((n) => n + 1)}>
            Try again
          </Btn>
        </div>
      ) : priced ? (
        <OrderTotals order={priced} updating={!quote.current} />
      ) : (
        <Skeleton className="h-6 w-full" ariaLabel="Working out the total" />
      )}
      {priced && priced.missing > 0 && quote.current && (
        <p role="status" className="m-0 text-sm text-warn">
          {`The smallest order is ${money(page.min_order)}. Add ${money(priced.missing)} more.`}
        </p>
      )}
      <form onSubmit={(e) => void submit(e)} className="flex min-w-0 flex-col gap-3">
        {page.takeaway && page.delivery && (
          <Segments<OnlineOrderType>
            label="Collection or delivery"
            value={basket.orderType}
            onChange={(orderType) => onBasket({ ...basket, orderType })}
            options={[
              { value: 'takeaway', label: 'I collect it' },
              { value: 'delivery', label: 'Deliver it' },
            ]}
          />
        )}
        <Field label={delivery ? 'Deliver at' : 'Ready at'} required={!page.open_now}>
          <select
            required={!page.open_now}
            value={time}
            onChange={(e) => setWhen(e.target.value)}
            className="min-h-9 w-full rounded-md border border-edge bg-canvas px-2 text-sm text-ink pointer-coarse:min-h-11"
          >
            {page.open_now ? (
              <option value="">As soon as possible</option>
            ) : (
              <option value="" disabled>
                Choose a time
              </option>
            )}
            {page.times.map((iso) => (
              <option key={iso} value={iso}>
                {orderTime(iso, zone)}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Name" required>
          <TextInput
            required
            maxLength={100}
            autoComplete="name"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </Field>
        <Field
          label="Phone"
          required
          hint={
            page.texts
              ? 'We text you when your order is accepted and when it is ready, and call you if there is a question.'
              : 'We call you if there is a question about your order.'
          }
        >
          <TextInput
            required
            type="tel"
            maxLength={40}
            autoComplete="tel"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
          />
        </Field>
        {page.emails && (
          <Field
            label="Email"
            hint="Optional. We email you when your order is accepted and when it is ready."
          >
            <TextInput
              type="email"
              inputMode="email"
              maxLength={254}
              autoComplete="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
        )}
        {delivery && (
          <Field label="Address" required>
            <TextArea
              required
              rows={2}
              maxLength={300}
              autoComplete="street-address"
              value={address}
              onChange={(e) => setAddress(e.target.value)}
            />
          </Field>
        )}
        <Field label="Anything we should know?">
          <TextArea
            rows={2}
            maxLength={300}
            value={note}
            placeholder={delivery ? 'e.g. Third floor, the bell is broken.' : undefined}
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>
        {page.payment === 'choice' && (
          <Segments<'shop' | 'card'>
            label="How you pay"
            value={byCard ? 'card' : 'shop'}
            onChange={(next) => setByCard(next === 'card')}
            options={[
              { value: 'shop', label: delivery ? 'On delivery' : 'When I collect' },
              { value: 'card', label: 'Now, by card' },
            ]}
          />
        )}
        <div aria-hidden="true" className="absolute -left-[200vw] size-px overflow-hidden">
          <input
            tabIndex={-1}
            name="website"
            autoComplete="off"
            value={website}
            onChange={(e) => setWebsite(e.target.value)}
          />
        </div>
        {page.turnstile_site_key && (
          <div className="flex flex-col gap-1.5">
            <TurnstileBox
              siteKey={page.turnstile_site_key}
              action="online_order"
              resetKey={captchaReset}
              onToken={(token) => {
                setTurnstileToken(token);
                if (token) setCaptchaError(null);
              }}
              onError={setCaptchaError}
            />
            {captchaError && (
              <div className="flex flex-wrap items-center gap-2" role="alert">
                <span className={cn(chromeText.sm, 'text-bad')}>{captchaError}</span>
                <Btn
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    setCaptchaError(null);
                    setCaptchaReset((n) => n + 1);
                  }}
                >
                  Retry verification
                </Btn>
              </div>
            )}
          </div>
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
        <Btn
          type="submit"
          variant="primary"
          loading={busy}
          disabled={
            !quote.current || !priced || priced.missing > 0 || (needsCaptcha && !turnstileToken)
          }
          className="min-h-10 w-full pointer-coarse:min-h-11 sm:w-fit"
        >
          {`${payOnline ? 'Send and pay' : 'Send the order'}${quote.current && priced ? ` · ${money(priced.total)}` : ''}`}
        </Btn>
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          {payOnline
            ? 'You pay by card on the next page. We start on your order once it is paid.'
            : delivery
              ? 'You pay on delivery.'
              : 'You pay when you collect.'}
        </p>
      </form>
    </CompanyPanel>
  );
}
