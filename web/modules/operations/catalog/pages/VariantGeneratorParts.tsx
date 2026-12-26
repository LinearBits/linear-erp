import { useRef } from 'react';
import { ShapesIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, Field, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { ButtonLink } from '@erp/components/ButtonLink';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { productTypeLabel } from '../lib/product';
import { TextLink } from '../components/links';
import { OptionFieldset, type VariantOption } from '../components/VariantMatrix';

const PRICING = [
  { value: 'same', label: "Product's price" },
  { value: 'extra', label: 'Price + extra' },
  { value: 'fixed', label: 'Own price' },
] as const;
export type Pricing = (typeof PRICING)[number]['value'];

/** The product the variants are for: name, SKU, type, price, and how many variants it has. */
export function ProductBand({
  product,
  variantTotal,
  currency,
}: {
  readonly product: ErpRecord;
  /** Undefined while the variants are counted; null when they could not be. */
  readonly variantTotal: number | null | undefined;
  readonly currency: string | undefined;
}) {
  const sku = str(product['sku']);
  return (
    <section
      aria-label="Product"
      className="erp-band flex flex-wrap items-center gap-[var(--erp-gap,0.75rem)] rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]"
    >
      <div className="min-w-0 flex-1">
        <p className={cn(chromeText.sm, 'truncate font-semibold text-ink')}>
          {str(product['name']) || 'Unnamed product'}
        </p>
        <p className={cn(chromeText.xs, 'flex flex-wrap gap-2 text-ink3')}>
          {sku && <span className="font-mono">{sku}</span>}
          <span>{productTypeLabel(product['product_type'])}</span>
          <span className="tabular-nums">{formatMoney(num(product['price']), currency)}</span>
        </p>
      </div>
      {variantTotal !== null && (
        <Chip tone="accent" icon={null}>
          {variantTotal === undefined
            ? 'Counting variants…'
            : `${countOf(variantTotal, 'variant')} now`}
        </Chip>
      )}
      {str(product['product_type']) === 'standard' && (
        <p className={cn(chromeText.xs, 'basis-full text-ink2')}>
          It is sold as a single item today. With variants, its stock is kept, sold and counted per
          variant, and it is marked as having variants.
        </p>
      )}
    </section>
  );
}

/** Every option (saved attributes that build variants, and ones typed for this run) with its values. */
export function OptionsSection({
  options,
  picked,
  loaded,
  error,
  onRetry,
  canViewAttributes,
  onToggleValue,
  onSetPicked,
  onAddValues,
  onRemove,
  onTyping,
}: {
  readonly options: readonly VariantOption[];
  readonly picked: Readonly<Record<string, readonly string[]>>;
  /** The saved attributes are in. */
  readonly loaded: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly canViewAttributes: boolean;
  readonly onToggleValue: (option: VariantOption, value: string) => void;
  readonly onSetPicked: (option: VariantOption, values: readonly string[]) => void;
  readonly onAddValues: (option: VariantOption, values: readonly string[]) => void;
  readonly onRemove: (option: VariantOption) => void;
  /** An option's value box holds text not yet added (keyed by the option). */
  readonly onTyping: (key: string, typed: boolean) => void;
}) {
  const boxRef = useRef<HTMLDivElement>(null);
  useFocusRescue(boxRef, { rows: 'fieldset' });
  return (
    <ErpSection
      title="Options"
      count={loaded ? options.length : undefined}
      landmark
      actions={
        canViewAttributes ? (
          <TextLink to={erpModulePath('catalog', 'attributes')}>Attributes</TextLink>
        ) : undefined
      }
    >
      {error && (
        <LoadFailed bare title="Could not load attributes." error={error} onRetry={onRetry} />
      )}
      <div ref={boxRef}>
        {!loaded && !error ? (
          <div className="p-3">
            <Skeleton className="h-28" ariaLabel="Loading attributes" />
          </div>
        ) : options.length === 0 ? (
          error ? null : (
            <EmptyState
              icon={<ShapesIcon />}
              title="No attribute builds variants yet"
              hint="Add an option below, or start an attribute from a template."
              action={
                <ButtonLink
                  to={erpModulePath('catalog', 'attribute-templates')}
                  icon={<ShapesIcon aria-hidden="true" className="size-3.5" />}
                >
                  Attribute templates
                </ButtonLink>
              }
            />
          )
        ) : (
          <div
            role="group"
            aria-label="Options and their values"
            className="flex flex-col divide-y divide-edge"
          >
            {options.map((option) => (
              <OptionFieldset
                key={option.key}
                option={option}
                picked={picked[option.key] ?? []}
                onToggleValue={(value) => onToggleValue(option, value)}
                onSetPicked={(values) => onSetPicked(option, values)}
                onAddValues={(values) => onAddValues(option, values)}
                onRemove={() => onRemove(option)}
                onTyping={(typed) => onTyping(option.key, typed)}
              />
            ))}
          </div>
        )}
      </div>
    </ErpSection>
  );
}

/**
 * Why a typed amount cannot be used, or undefined when it can. An own price
 * must be above 0: the till charges the product's price for one of 0.
 */
export function amountError(pricing: Pricing, amount: string): string | undefined {
  if (pricing === 'same') return undefined;
  if (amount.trim() === '') return 'Enter an amount.';
  const value = Number(amount);
  if (!Number.isFinite(value)) return 'Enter a number.';
  if (pricing === 'fixed') return value > 0 ? undefined : 'Enter a price above 0.';
  return value >= 0 ? undefined : 'Enter an amount of 0 or more.';
}

/** How the new variants are priced: the product's price, plus an extra, or their own. */
export function PricingSection({
  pricing,
  amount,
  onPricing,
  onAmount,
}: {
  readonly pricing: Pricing;
  readonly amount: string;
  readonly onPricing: (pricing: Pricing) => void;
  readonly onAmount: (amount: string) => void;
}) {
  return (
    <ErpSection
      title="Price of the new variants"
      padded
      bodyClassName="flex flex-col gap-[var(--erp-gap,0.5rem)]"
    >
      <Segments label="Pricing" options={PRICING} value={pricing} onChange={onPricing} />
      {pricing !== 'same' && (
        <Field
          label={pricing === 'extra' ? 'Extra over the product price' : 'Price of each'}
          hint={
            pricing === 'extra'
              ? 'Added to the product price on every new variant.'
              : 'Every new variant sells at this price.'
          }
          error={amount.trim() === '' ? undefined : amountError(pricing, amount)}
          required
          dense
        >
          <TextInput
            type="number"
            min={0}
            step="any"
            inputMode="decimal"
            autoComplete="off"
            value={amount}
            onChange={(e) => onAmount(e.target.value)}
          />
        </Field>
      )}
    </ErpSection>
  );
}
