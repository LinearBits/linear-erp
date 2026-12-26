import { PercentIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpGrid, ErpSection } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import {
  nextTier,
  sortedTiers,
  type PromotionType,
  type RulesDraft,
  type TierDraft,
} from '../lib/promotionRules';
import { PROMOTION_TYPES } from '../lib/statuses';

const TYPE_OPTIONS = PROMOTION_TYPES.map((t) => ({
  value: t.value as PromotionType,
  label: t.label,
}));

/** A money or percentage box that keeps what was typed; a failed save marks it. */
function AmountField({
  label,
  hint,
  error,
  value,
  disabled,
  numeric = false,
  dense = false,
  onChange,
}: {
  readonly label: string;
  readonly hint?: string | undefined;
  readonly error?: string | undefined;
  readonly value: string;
  readonly disabled: boolean;
  /** Whole numbers only (quantities). */
  readonly numeric?: boolean;
  readonly dense?: boolean;
  readonly onChange: (value: string) => void;
}) {
  return (
    <Field label={label} dense={dense} {...(hint ? { hint } : {})} error={error}>
      <TextInput
        inputMode={numeric ? 'numeric' : 'decimal'}
        autoComplete="off"
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}

const CAP_HINT = 'Blank or 0 means no cap.';

function TierEditor({
  draft,
  mayEdit,
  set,
}: {
  readonly draft: RulesDraft;
  readonly mayEdit: boolean;
  readonly set: (patch: Partial<RulesDraft>) => void;
}) {
  const setTier = (key: string, patch: Partial<Omit<TierDraft, 'key'>>) =>
    set({ tiers: draft.tiers.map((t) => (t.key === key ? { ...t, ...patch } : t)) });
  return (
    <>
      <p className={cn(chromeText.xs, 'text-ink3')}>
        The more a basket comes to, the bigger the discount. A basket gets the highest tier it
        reaches.
      </p>
      {draft.tiers.length > 0 && (
        <ol aria-label="Spend tiers" className="flex flex-col gap-1.5">
          {draft.tiers.map((tier, index) => (
            <li
              key={tier.key}
              className="grid grid-cols-[1.5rem_minmax(0,1fr)_minmax(0,1fr)_auto] items-end gap-2"
            >
              <span className={cn(chromeText.xs, 'pb-2 text-ink3 tabular-nums')}>{index + 1}</span>
              <AmountField
                label="Spend from"
                dense
                value={tier.minAmount}
                disabled={!mayEdit}
                onChange={(minAmount) => setTier(tier.key, { minAmount })}
              />
              <AmountField
                label="Percent off"
                dense
                value={tier.percentage}
                disabled={!mayEdit}
                onChange={(percentage) => setTier(tier.key, { percentage })}
              />
              {mayEdit && (
                <Btn
                  variant="quiet"
                  aria-label={`Remove tier ${index + 1}`}
                  icon={<Trash2Icon className="size-3.5" />}
                  onClick={() => set({ tiers: draft.tiers.filter((t) => t.key !== tier.key) })}
                />
              )}
            </li>
          ))}
        </ol>
      )}
      {mayEdit && (
        <div data-print="hide" className="flex flex-wrap gap-1.5">
          <Btn
            size="xs"
            variant="ghost"
            icon={<PlusIcon className="size-3" />}
            onClick={() => set({ tiers: [...draft.tiers, nextTier(draft.tiers)] })}
          >
            Add tier
          </Btn>
          {draft.tiers.length > 1 && (
            <Btn
              size="xs"
              variant="quiet"
              onClick={() => set({ tiers: [...sortedTiers(draft.tiers)] })}
            >
              Sort by spend
            </Btn>
          )}
        </div>
      )}
    </>
  );
}

/**
 * The promotion's discount: its type, then the value, buy X get Y quantities,
 * or spend tiers that type needs, the cap, and the minimum order.
 */
export function DiscountSection({
  draft,
  mayEdit,
  set,
  errorOf,
}: {
  readonly draft: RulesDraft;
  readonly mayEdit: boolean;
  readonly set: (patch: Partial<RulesDraft>) => void;
  /** The failed save's message for a field, if it is that field's. */
  readonly errorOf: (field: string) => string | undefined;
}) {
  const tiersError = errorOf('tiers');
  const capError = errorOf('max_discount_amount');
  const capField = (
    <AmountField
      label="Most off one order"
      hint={CAP_HINT}
      error={capError}
      value={draft.maxDiscount}
      disabled={!mayEdit}
      onChange={(maxDiscount) => set({ maxDiscount })}
    />
  );
  return (
    <ErpSection
      id="discount"
      title="Discount"
      icon={PercentIcon}
      resetKeys={[draft]}
      padded
      bodyClassName="flex flex-col gap-3"
    >
      <Segments<PromotionType>
        label="Promotion type"
        value={draft.type}
        onChange={(type) => set({ type })}
        disabled={!mayEdit}
        options={TYPE_OPTIONS}
      />
      {(draft.type === 'percentage' || draft.type === 'fixed_amount') && (
        <>
          <ErpGrid min="12rem" className="gap-3">
            <AmountField
              label={draft.type === 'percentage' ? 'Percent off' : 'Amount off'}
              error={errorOf('discount_value')}
              value={draft.discountValue}
              disabled={!mayEdit}
              onChange={(discountValue) => set({ discountValue })}
            />
            {capField}
          </ErpGrid>
        </>
      )}
      {draft.type === 'buy_x_get_y' && (
        <>
          <ErpGrid min="12rem" className="gap-3">
            <AmountField
              label="Buy"
              numeric
              error={errorOf('buy_quantity')}
              value={draft.buyQuantity}
              disabled={!mayEdit}
              onChange={(buyQuantity) => set({ buyQuantity })}
            />
            <AmountField
              label="Get free"
              numeric
              error={errorOf('get_quantity')}
              value={draft.getQuantity}
              disabled={!mayEdit}
              onChange={(getQuantity) => set({ getQuantity })}
            />
          </ErpGrid>
          {capError && <ErpFormError>{capError}</ErpFormError>}
        </>
      )}
      {draft.type === 'tiered_discount' && (
        <div className="flex flex-col gap-2">
          <TierEditor draft={draft} mayEdit={mayEdit} set={set} />
          {tiersError && <ErpFormError>{tiersError}</ErpFormError>}
          {capField}
        </div>
      )}
      <AmountField
        label="Minimum order"
        hint="Blank means any basket qualifies."
        error={errorOf('min_order_amount')}
        value={draft.minOrder}
        disabled={!mayEdit}
        onChange={(minOrder) => set({ minOrder })}
      />
    </ErpSection>
  );
}
