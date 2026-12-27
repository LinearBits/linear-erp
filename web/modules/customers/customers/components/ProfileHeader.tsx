import {
  AwardIcon,
  CoinsIcon,
  FileTextIcon,
  LifeBuoyIcon,
  MailIcon,
  PhoneIcon,
  ShoppingBagIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip, Monogram, StatusChip } from '@erp/components/CommerceBlocks';
import { num, statusOption, text, type LoyaltyBalance } from '../lib/customer360';
import { formatMoneyMix } from '../lib/money';
import type { LifetimeValue } from '../lib/timeline';
import { DateText } from './ListParts';

const CONTACT_LINK = cn(
  chromeText.xs,
  focusRing,
  'inline-flex min-h-8 items-center gap-1 rounded border border-edge bg-panel px-2 py-1 text-ink2 hover:text-ink',
);

/** Who the customer is: monogram, name, status, since when, their last purchase, and how to reach them. */
export function CustomerBand({
  name,
  record,
  lastBought,
}: {
  readonly name: string;
  readonly record: ErpRecord;
  readonly lastBought: string | undefined;
}) {
  const email = text(record['email']);
  const phone = text(record['phone']);
  return (
    <section
      aria-label="Customer"
      className="erp-band flex flex-wrap items-center gap-[var(--erp-gap,0.75rem)] rounded-[var(--radius)] border px-[var(--erp-panel-pad,0.75rem)] py-2.5"
    >
      <Monogram name={name} size="lg" />
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-center gap-2">
          <span className={cn(chromeText.title, 'max-w-full min-w-0 truncate text-ink')}>
            {name}
          </span>
          <StatusChip option={statusOption(record['status'])} />
          {text(record['customer_type']) && (
            <span className={cn(chromeText.xs, 'text-ink3 capitalize')}>
              {text(record['customer_type'])}
            </span>
          )}
        </p>
        <p className={cn(chromeText.xs, 'mt-0.5 text-ink3')}>
          Customer since <DateText value={record['created_at']} />
          {lastBought && (
            <>
              {' · last bought '}
              <DateText value={lastBought} />
            </>
          )}
        </p>
      </div>
      {(email || phone) && (
        <div className="flex flex-wrap gap-1.5">
          {email && (
            <a href={`mailto:${email}`} className={CONTACT_LINK}>
              <MailIcon aria-hidden="true" className="size-3.5" />
              Email
            </a>
          )}
          {phone && (
            <a href={`tel:${phone}`} className={CONTACT_LINK}>
              <PhoneIcon aria-hidden="true" className="size-3.5" />
              {phone}
            </a>
          )}
        </div>
      )}
    </section>
  );
}

/** A count tile's figure: the count, "…" while it loads, "—" when it could not be read. */
function countFigure(resource: ErpResource<number>): string {
  if (resource.error) return '—';
  return resource.data === undefined ? '…' : formatCount(resource.data);
}

const failedHint = (resource: ErpResource<unknown>) =>
  resource.error ? 'Could not load' : undefined;

/**
 * The account at a glance: what the customer owes and is worth, their credit,
 * points, and open orders, invoices, and tickets. A tile the viewer may not
 * read is left out (its resource is null).
 */
export function AccountStanding({
  record,
  lifetime,
  loyalty,
  orders,
  unpaid,
  openTickets,
  busy,
}: {
  readonly record: ErpRecord;
  readonly lifetime: ErpResource<LifetimeValue> | null;
  readonly loyalty: ErpResource<LoyaltyBalance | null> | null;
  readonly orders: ErpResource<number> | null;
  readonly unpaid: ErpResource<number> | null;
  readonly openTickets: ErpResource<number> | null;
  readonly busy: boolean;
}) {
  const currency = useErpCurrency();
  const money = (value: unknown) => formatMoney(num(value), currency);
  const value = lifetime?.data;
  return (
    <KpiStrip label="Account standing" busy={busy}>
      <StatTile
        label="Owes"
        value={money(record['account_balance'])}
        hint={record['allow_credit'] === true ? 'Buys on account' : 'Pays at purchase'}
        tone={num(record['account_balance']) > 0 ? 'warn' : 'neutral'}
      />
      {lifetime && (
        <StatTile
          label="Lifetime value"
          value={
            value
              ? formatMoneyMix({ base: value.net, other: value.unconverted }, currency)
              : lifetime.error
                ? '—'
                : '…'
          }
          hint={
            value
              ? value.purchases > 0
                ? `${countOf(value.purchases, 'purchase')} · avg ${money(value.average)}${value.refunds > 0 ? ` · ${money(value.refunds)} refunded` : ''}`
                : 'No purchases yet'
              : failedHint(lifetime)
          }
          icon={CoinsIcon}
          tone={value && value.net > 0 ? 'good' : 'neutral'}
        />
      )}
      <StatTile
        label="Credit limit"
        value={money(record['credit_limit'])}
        hint={
          record['requested_credit_limit'] !== null &&
          record['requested_credit_limit'] !== undefined
            ? `Waiting for approval: ${money(record['requested_credit_limit'])}`
            : undefined
        }
      />
      <StatTile
        label="Store credit"
        value={money(record['store_credit_balance'])}
        tone={num(record['store_credit_balance']) > 0 ? 'good' : 'neutral'}
      />
      {loyalty && (
        <StatTile
          label="Loyalty points"
          value={loyalty.data ? formatCount(loyalty.data.points) : loyalty.loading ? '…' : '—'}
          hint={
            loyalty.error
              ? 'Could not load'
              : loyalty.data
                ? loyalty.data.tier || 'Enrolled'
                : loyalty.loading
                  ? undefined
                  : 'Not enrolled'
          }
          icon={AwardIcon}
        />
      )}
      {orders && (
        <StatTile
          label="Orders"
          value={countFigure(orders)}
          hint={failedHint(orders)}
          icon={ShoppingBagIcon}
        />
      )}
      {unpaid && (
        <StatTile
          label="Unpaid invoices"
          value={countFigure(unpaid)}
          hint={failedHint(unpaid)}
          tone={(unpaid.data ?? 0) > 0 ? 'warn' : 'neutral'}
          icon={FileTextIcon}
        />
      )}
      {openTickets && (
        <StatTile
          label="Open tickets"
          value={countFigure(openTickets)}
          hint={failedHint(openTickets)}
          tone={(openTickets.data ?? 0) > 0 ? 'warn' : 'neutral'}
          icon={LifeBuoyIcon}
        />
      )}
    </KpiStrip>
  );
}
