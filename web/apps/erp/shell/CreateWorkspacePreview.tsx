import { useId, type RefObject } from 'react';
import {
  AlertCircleIcon,
  Building2Icon,
  CheckCircle2Icon,
  GlobeIcon,
  Loader2Icon,
  RotateCcwIcon,
} from 'lucide-react';
import {
  Chip,
  Hint,
  Label,
  SyntaxClauseChip,
  TextInput,
  cn,
  focusRing,
  type DialogTemplateItem,
} from '@linearbits/sdk/ui';
import { hueForName, initialsOf } from '@linearbits/sdk';
import { BUSINESS_COUNTRIES } from '@erp-platform/businessCountries';

export interface IndustryPreset extends DialogTemplateItem {
  readonly id: string;
  readonly shortLabel: string;
  readonly sampleName: string;
}

export const INDUSTRY_PRESETS: readonly IndustryPreset[] = [
  {
    id: 'retail',
    badge: 'RETAIL',
    badgeTone: 'accent',
    title: 'Retail & POS',
    shortLabel: 'Retail & POS',
    description: 'Barcode catalog, inventory ledger, receipts, gift cards, and till sessions.',
    sampleName: 'Noor Retail Market',
    keywords: ['shop', 'store', 'pos', 'inventory'],
  },
  {
    id: 'fnb',
    badge: 'F&B',
    badgeTone: 'warn',
    title: 'Café / Restaurant',
    shortLabel: 'Café & Dining',
    description: 'Menu modifiers, split checks, shift tips, recipe stock, and table orders.',
    sampleName: 'Roast & Crumb Café',
    keywords: ['food', 'restaurant', 'cafe', 'kitchen'],
  },
  {
    id: 'wholesale',
    badge: 'B2B',
    badgeTone: 'good',
    title: 'B2B Wholesale',
    shortLabel: 'B2B Wholesale',
    description: 'Quotes, credit terms, purchase orders, tiered pricing, and multi-warehouse.',
    sampleName: 'Northline Supply Co',
    keywords: ['distribution', 'trading', 'warehouse', 'b2b'],
  },
  {
    id: 'ecommerce',
    badge: 'WEB',
    badgeTone: 'accent',
    title: 'E-commerce / Online',
    shortLabel: 'E-commerce',
    description: 'Storefront checkout, fulfillment batches, returns, and multi-zone tax.',
    sampleName: 'Kindred Goods',
    keywords: ['online', 'shipping', 'storefront', 'returns'],
  },
  {
    id: 'services',
    badge: 'SVC',
    badgeTone: 'muted',
    title: 'Services & Bookings',
    shortLabel: 'Services',
    description: 'Appointments, retainers, time tracking, milestone invoices, and deposits.',
    sampleName: 'Meridian Studio',
    keywords: ['agency', 'consulting', 'bookings', 'invoices'],
  },
];

export const QUICK_COUNTRY_NAMES = [
  'United States',
  'United Kingdom',
  'Egypt',
  'United Arab Emirates',
  'Saudi Arabia',
  'Germany',
] as const;

export function slugifyWorkspaceHost(name: string): string {
  return name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48);
}

export function hostRefusalMessage(host: string, reason?: string | undefined): string {
  if (reason === 'taken') return `${host} is already taken. Try another subdomain.`;
  if (reason === 'reserved') return `${host} is reserved. Try another subdomain.`;
  if (reason === 'invalid') return 'Use 3 to 63 lowercase letters, digits, and hyphens.';
  return reason || `${host} is unavailable.`;
}

export function matchBusinessCountry(raw: string) {
  const normalized = raw.trim().toLowerCase();
  if (!normalized) return undefined;
  return BUSINESS_COUNTRIES.find((entry) => entry.name.toLowerCase() === normalized);
}

export function WorkspacePreviewCard({
  storeName,
  address,
  previewHost,
  industryLabel,
  currency,
  timezone,
  taxLabel,
  hostState,
}: {
  readonly storeName: string;
  readonly address: string;
  readonly previewHost: string;
  readonly industryLabel: string;
  readonly currency: string;
  readonly timezone: string;
  readonly taxLabel: string;
  readonly hostState: 'idle' | 'checking' | 'available' | 'unavailable';
}) {
  const trimmedName = storeName.trim();
  const displayName = trimmedName || 'Your company workspace';
  const dotCls =
    hostState === 'available'
      ? 'bg-good'
      : hostState === 'unavailable'
        ? 'bg-bad'
        : hostState === 'checking'
          ? 'bg-warn animate-pulse motion-reduce:animate-none'
          : address.length >= 3
            ? 'bg-accent'
            : 'bg-foreground-muted';

  return (
    <div
      data-erp-hue={hueForName(trimmedName || 'Linear ERP')}
      className="overflow-hidden rounded-[var(--erp-card-radius)] border border-border-default bg-surface-100 [background-image:var(--card-sheen,none)] shadow-[var(--card-shadow,none)]"
    >
      <div className="flex items-center gap-3.5 px-4 py-3.5">
        <span
          aria-hidden="true"
          className="grid size-11 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-[14px] font-semibold tracking-tight text-foreground"
        >
          {trimmedName ? (
            initialsOf(trimmedName)
          ) : (
            <Building2Icon className="size-4.5 text-foreground-light" strokeWidth={1.6} />
          )}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <p
              className={cn(
                'm-0 truncate text-[15px] leading-snug font-semibold tracking-tight',
                trimmedName ? 'text-foreground' : 'text-foreground-lighter',
              )}
            >
              {displayName}
            </p>
            <Chip tone="muted">Owner</Chip>
          </div>
          <p className="mt-1 mb-0 flex items-center gap-1.5 font-mono text-[12px] text-foreground-light">
            <span aria-hidden="true" className={cn('size-1.5 shrink-0 rounded-full', dotCls)} />
            <GlobeIcon aria-hidden="true" className="size-3 shrink-0 text-foreground-lighter" />
            <span className="truncate">{previewHost}</span>
          </p>
        </div>
      </div>

      <dl className="m-0 grid grid-cols-2 gap-x-4 gap-y-2 border-t border-border-muted bg-surface-75/60 px-4 py-2.5 text-[12px] sm:grid-cols-4">
        <div className="min-w-0">
          <dt className="text-foreground-lighter">Currency</dt>
          <dd className="m-0 truncate font-mono font-medium text-foreground">{currency}</dd>
        </div>
        <div className="min-w-0">
          <dt className="text-foreground-lighter">Time zone</dt>
          <dd title={timezone} className="m-0 truncate font-mono font-medium text-foreground">
            {timezone}
          </dd>
        </div>
        <div className="min-w-0">
          <dt className="text-foreground-lighter">Tax preset</dt>
          <dd className="m-0 truncate font-medium text-foreground tabular-nums">{taxLabel}</dd>
        </div>
        <div className="min-w-0">
          <dt className="text-foreground-lighter">Setup</dt>
          <dd className="m-0 truncate font-medium text-foreground">{industryLabel}</dd>
        </div>
      </dl>
    </div>
  );
}

export function WorkspaceSubdomainField({
  inputRef,
  slug,
  address,
  storeName,
  hostEdited,
  domainSuffix,
  previewHost,
  subdomainError,
  subdomainHint,
  checkingHost,
  hostVerified,
  hostUnavailable,
  onChange,
  onSync,
}: {
  readonly inputRef: RefObject<HTMLInputElement | null>;
  readonly slug: string;
  readonly address: string;
  readonly storeName: string;
  readonly hostEdited: boolean;
  readonly domainSuffix: string;
  readonly previewHost: string;
  readonly subdomainError: string | undefined;
  readonly subdomainHint: string | undefined;
  readonly checkingHost: boolean;
  readonly hostVerified: boolean;
  readonly hostUnavailable: boolean;
  readonly onChange: (next: string) => void;
  readonly onSync: () => void;
}) {
  const subdomainId = useId();
  const subdomainDescId = useId();

  return (
    <div className="flex min-w-0 flex-col gap-2">
      <div className="shared-field flex min-w-0 flex-col gap-1 wrap-anywhere">
        <div className="flex flex-wrap items-center gap-1.5">
          <label htmlFor={subdomainId} className="inline-flex min-w-0 items-center">
            <Label className="shared-field__label">Workspace subdomain</Label>
          </label>
          <SyntaxClauseChip tone={hostEdited ? 'muted' : 'accent'}>
            {hostEdited ? 'custom' : 'auto'}
          </SyntaxClauseChip>
          {hostEdited && storeName.trim() && slugifyWorkspaceHost(storeName) !== slug ? (
            <button
              tabIndex={0}
              type="button"
              onClick={onSync}
              className={cn(
                focusRing,
                'inline-flex items-center gap-0.5 rounded px-1 text-[12px] text-ink3 hover:text-ink',
              )}
              title="Sync subdomain from business name"
            >
              <RotateCcwIcon aria-hidden="true" className="size-3" />
              <span>Sync</span>
            </button>
          ) : null}
        </div>
        <div
          className={cn(
            'flex min-w-0 items-stretch overflow-hidden rounded-[calc(var(--radius)-2px)] border bg-field transition-colors focus-within:ring-2 focus-within:ring-accent/40',
            subdomainError
              ? 'border-bad focus-within:border-bad'
              : 'border-border-control hover:border-border-control-hover focus-within:border-accent',
          )}
        >
          <TextInput
            id={subdomainId}
            ref={inputRef}
            value={slug}
            onChange={(e) =>
              onChange(
                e.target.value
                  .toLowerCase()
                  .replace(/[^a-z0-9-]/g, '-')
                  .slice(0, 63),
              )
            }
            placeholder="acme-trading"
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            aria-invalid={Boolean(subdomainError) || undefined}
            aria-describedby={subdomainError || subdomainHint ? subdomainDescId : undefined}
            className="rounded-none border-0 bg-transparent font-mono shadow-none focus:ring-0 focus-visible:ring-0"
            required
          />
          <span
            aria-hidden="true"
            className="flex shrink-0 items-center border-s border-border-muted bg-surface-75 px-2.5 font-mono text-[12px] text-ink3 select-none"
          >
            {domainSuffix}
          </span>
        </div>
        {subdomainError ? (
          <span
            id={subdomainDescId}
            role="alert"
            className="shared-field__error text-[length:var(--node-fs-xs,12px)] font-medium text-bad"
          >
            {subdomainError}
          </span>
        ) : subdomainHint ? (
          <Hint id={subdomainDescId} className="shared-field__hint">
            {subdomainHint}
          </Hint>
        ) : null}
      </div>

      {checkingHost ? (
        <p className="m-0 flex items-center gap-1.5 text-[12px] text-ink3" role="status">
          <Loader2Icon
            aria-hidden="true"
            className="size-3.5 animate-spin motion-reduce:animate-none"
          />
          Checking availability for {address}…
        </p>
      ) : hostVerified ? (
        <p
          className="m-0 flex items-center gap-1.5 text-[12px] font-medium text-good"
          role="status"
        >
          <CheckCircle2Icon aria-hidden="true" className="size-3.5 shrink-0" />
          {previewHost} is available
        </p>
      ) : hostUnavailable ? (
        <p className="m-0 flex items-center gap-1.5 text-[12px] text-bad" role="status">
          <AlertCircleIcon aria-hidden="true" className="size-3.5 shrink-0" />
          Choose a different subdomain to continue.
        </p>
      ) : null}
    </div>
  );
}
