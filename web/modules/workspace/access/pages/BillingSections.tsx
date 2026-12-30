import type { ReactNode } from 'react';
import { ExternalLinkIcon, FileTextIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { planCovers } from '@erp/kit/planLimits';
import type { DataTableColumn } from '@erp/components/DataTable';
import { ErpGrid } from '@erp/components/PageKit';
import type { BillingCustomer, Invoice, PaymentMethod, Plan } from '../lib/workspace';
import { formatCents, invoiceTone } from '../lib/workspaceAdmin';
import { formatDay as day } from '../lib/format';
import { DetailList } from '../components/DetailList';
import { When } from '../components/When';

function DocLink({
  href,
  label,
  children,
}: {
  readonly href: string;
  readonly label: string;
  readonly children: ReactNode;
}) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer noopener"
      aria-label={label}
      className={cn(
        chromeText.xs,
        focusRing,
        'inline-flex items-center gap-1 font-medium text-[var(--eh-ink)] hover:underline',
      )}
    >
      {children}
    </a>
  );
}

function periodOf(inv: Invoice): string {
  return inv.periodStart ? `${day(inv.periodStart)} – ${day(inv.periodEnd)}` : day(inv.periodEnd);
}

/** The invoice table: period, status, totals, payment day and document links. */
export const INVOICE_COLUMNS: readonly DataTableColumn<Invoice>[] = [
  {
    key: 'period',
    header: 'Period',
    render: periodOf,
  },
  {
    key: 'status',
    header: 'Status',
    render: (inv) => (
      <Chip tone={invoiceTone(inv.status)} icon={null}>
        {inv.status ? inv.status.charAt(0).toUpperCase() + inv.status.slice(1) : '—'}
      </Chip>
    ),
  },
  {
    key: 'total',
    header: 'Total',
    align: 'right',
    render: (inv) => formatCents(inv.total, inv.currency),
  },
  {
    key: 'due',
    header: 'Still due',
    align: 'right',
    render: (inv) =>
      inv.status !== 'open' || inv.amountRemaining === null || !inv.currency ? (
        <span className="text-ink3">—</span>
      ) : (
        <span className="font-medium text-warn">
          {formatCents(inv.amountRemaining, inv.currency)}
          {inv.dueDate && (
            <span className={cn(chromeText.xs, 'block text-ink3')}>{day(inv.dueDate)}</span>
          )}
        </span>
      ),
  },
  { key: 'paid', header: 'Paid on', render: (inv) => <When value={inv.paidAt} /> },
  {
    key: 'links',
    header: 'Documents',
    headerHidden: true,
    align: 'right',
    render: (inv) => (
      <span className="inline-flex justify-end gap-2" data-print="hide">
        {inv.hostedUrl && (
          <DocLink href={inv.hostedUrl} label={`View the invoice for ${periodOf(inv)}`}>
            View
            <ExternalLinkIcon aria-hidden="true" className="size-3" />
          </DocLink>
        )}
        {inv.pdfUrl && (
          <DocLink href={inv.pdfUrl} label={`PDF of the invoice for ${periodOf(inv)}`}>
            PDF
            <FileTextIcon aria-hidden="true" className="size-3" />
          </DocLink>
        )}
      </span>
    ),
  },
];

/** Every plan on offer, the workspace's own marked. */
export function PlanCards({
  plans,
  currentCode,
}: {
  readonly plans: readonly Plan[];
  readonly currentCode: string | undefined;
}) {
  return (
    <ErpGrid as="ul" min="14rem" label="Plans">
      {plans.map((p) => {
        const current = p.code === currentCode;
        return (
          <li
            key={p.code}
            className={cn(
              RADIUS_SHELL,
              'flex flex-col gap-1 border p-[var(--erp-panel-pad,0.75rem)]',
              current ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]' : 'border-edge bg-panel',
            )}
          >
            <span className="flex items-center gap-2">
              <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-semibold text-ink')}>
                {p.name}
              </span>
              {current && (
                <Chip tone="accent" icon={null}>
                  Your plan
                </Chip>
              )}
            </span>
            <span className={cn(chromeText.title, 'tabular-nums text-[var(--eh-ink)]')}>
              {p.monthlyCents > 0 ? `${formatCents(p.monthlyCents, p.currency)} / month` : 'Free'}
            </span>
            {p.yearlyCents > 0 && (
              <span
                className={cn(chromeText.xs, 'text-ink3')}
              >{`or ${formatCents(p.yearlyCents, p.currency)} a year`}</span>
            )}
            {p.description && (
              <span className={cn(chromeText.xs, 'text-ink2')}>{p.description}</span>
            )}
            <span
              className={cn(chromeText.xs, 'text-ink3')}
            >{`${countOf(p.modules.length, 'app')} included`}</span>
            {planCovers(p.limits) && (
              <span
                className={cn(chromeText.xs, 'text-ink3')}
              >{`Up to ${planCovers(p.limits)}`}</span>
            )}
          </li>
        );
      })}
    </ErpGrid>
  );
}

/** The billing account's name, email, currency, balance and cards. */
export function BillingContactDetails({
  customer,
  methods,
}: {
  readonly customer: BillingCustomer;
  readonly methods: readonly PaymentMethod[];
}) {
  return (
    <DetailList
      items={[
        { label: 'Name', value: customer.name },
        { label: 'Email', value: customer.email },
        { label: 'Currency', value: customer.currency.toUpperCase() },
        {
          label: 'Balance',
          value: (
            <span className={cn('tabular-nums', customer.balance < 0 ? 'text-good' : 'text-ink')}>
              {customer.balance < 0
                ? `${formatCents(-customer.balance, customer.currency)} credit`
                : formatCents(customer.balance, customer.currency)}
            </span>
          ),
        },
        {
          label: 'Cards',
          value:
            methods.length === 0
              ? 'None on file'
              : methods
                  .map(
                    (m) =>
                      `${m.brand ? m.brand.toUpperCase() : m.type} •••• ${m.last4}${m.isDefault ? ' (default)' : ''}`,
                  )
                  .join(', '),
        },
      ]}
    />
  );
}
