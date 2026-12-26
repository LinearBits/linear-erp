import { ShapesIcon, TargetIcon, UsersIcon } from 'lucide-react';
import { ErpSection } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import type { AppliesTo, RulesDraft } from '../lib/promotionRules';
import { EntityMultiSelect } from './EntityMultiSelect';

const SCOPES: readonly { value: AppliesTo; label: string }[] = [
  { value: 'all', label: 'All products' },
  { value: 'products', label: 'Chosen products' },
  { value: 'categories', label: 'Chosen categories' },
];

/**
 * Who and what the promotion is for: the products or categories it covers,
 * and the customer groups and segments it is limited to.
 */
export function TargetingSections({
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
  return (
    <>
      <ErpSection
        id="applies-to"
        title="Applies to"
        icon={TargetIcon}
        resetKeys={[draft]}
        padded
        bodyClassName="flex flex-col gap-3"
      >
        <Segments<AppliesTo>
          label="Applies to"
          value={draft.appliesTo}
          onChange={(appliesTo) => set({ appliesTo })}
          disabled={!mayEdit}
          options={SCOPES.map((s) => ({
            ...s,
            count:
              s.value === 'products'
                ? draft.productIds.length || undefined
                : s.value === 'categories'
                  ? draft.categoryIds.length || undefined
                  : undefined,
          }))}
        />
        {draft.appliesTo === 'products' && (
          <EntityMultiSelect
            entity="Product"
            label="Products"
            value={draft.productIds}
            disabled={!mayEdit}
            onChange={(productIds) => set({ productIds })}
            placeholder="Search products by name or SKU"
            error={errorOf('product_ids')}
          />
        )}
        {draft.appliesTo === 'categories' && (
          <EntityMultiSelect
            entity="Category"
            label="Categories"
            value={draft.categoryIds}
            disabled={!mayEdit}
            onChange={(categoryIds) => set({ categoryIds })}
            placeholder="Search categories"
            error={errorOf('category_ids')}
          />
        )}
      </ErpSection>

      <ErpSection
        title="Customer groups"
        icon={UsersIcon}
        count={draft.customerGroupIds.length || undefined}
        description="Leave empty for every customer. With groups chosen, only their members get it."
        resetKeys={[draft]}
        padded
      >
        <EntityMultiSelect
          entity="CustomerGroup"
          label="Customer groups"
          value={draft.customerGroupIds}
          disabled={!mayEdit}
          onChange={(customerGroupIds) => set({ customerGroupIds })}
          placeholder="Search customer groups"
        />
      </ErpSection>

      <ErpSection
        title="Customer segments"
        icon={ShapesIcon}
        count={draft.customerSegmentIds.length || undefined}
        description="Leave empty for every customer. With segments chosen, only customers in one of them get it, so the sale needs a customer."
        resetKeys={[draft]}
        padded
      >
        <EntityMultiSelect
          entity="CustomerSegment"
          label="Customer segments"
          value={draft.customerSegmentIds}
          disabled={!mayEdit}
          onChange={(customerSegmentIds) => set({ customerSegmentIds })}
          placeholder="Search segments"
        />
      </ErpSection>
    </>
  );
}
