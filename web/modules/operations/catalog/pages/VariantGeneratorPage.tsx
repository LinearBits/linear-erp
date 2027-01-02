import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowLeftIcon, PackageXIcon, Wand2Icon } from 'lucide-react';
import { announce, Btn, Field, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { createEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpColumns, ErpEmpty, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  attributeValuesOf,
  combinationCount,
  combinations,
  existingCombinationKeys,
  MAX_COMBINATIONS,
  previewVariantName,
  repeatedOptionName,
  type Combination,
  type OptionSet,
} from '../lib/variantMatrix';
import { isPlainClick } from '../components/links';
import type { VariantOption } from '../components/VariantMatrix';
import {
  amountError,
  OptionsSection,
  PricingSection,
  ProductBand,
  type Pricing,
} from './VariantGeneratorParts';
import { AddOptionSection, CombinationsSection, type Failure } from './VariantGeneratorSections';
import { useVariantGeneratorData } from './useVariantGeneratorData';

/**
 * `/erp/catalog/generate-variants?product=<id>`: every combination of the
 * picked attribute values as new variants (linear-erp
 * `VariantGeneratorDialog`). Saved attributes that build variants offer
 * their values; an option can also be typed or taken from a template for this
 * run. Combinations the product already has are skipped. The server names
 * each variant and gives it a unique SKU. Another product starts afresh, so
 * one product's picks and failures never show under the next.
 */
export default function VariantGeneratorPage() {
  const [productId] = useQueryParam('product', '');
  return <VariantGenerator key={productId} />;
}

function VariantGenerator() {
  const toast = useToast();
  const navigate = useNavigate();
  const can = useErpCan();
  const currency = useErpCurrency();
  const [productId, setProductId] = useQueryParam('product', '');

  const { product, variants, attributes } = useVariantGeneratorData(productId);

  const [picked, setPicked] = useState<Readonly<Record<string, readonly string[]>>>({});
  const [extra, setExtra] = useState<Readonly<Record<string, readonly string[]>>>({});
  const [runOptions, setRunOptions] = useState<readonly VariantOption[]>([]);
  const [excluded, setExcluded] = useState<ReadonlySet<string>>(new Set());
  const [createdKeys, setCreatedKeys] = useState<ReadonlySet<string>>(new Set());
  const [pricing, setPricing] = useState<Pricing>('same');
  const [amount, setAmount] = useState('');
  const [busy, setBusy] = useState(false);
  const generating = useRef(false);
  const [progress, setProgress] = useState({ processed: 0, total: 0 });
  const [failures, setFailures] = useState<readonly Failure[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [typing, setTyping] = useState<ReadonlySet<string>>(new Set());
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const options = useMemo<readonly VariantOption[]>(
    () => [
      ...(attributes.data?.items ?? [])
        .filter((a) => a['use_in_variants'] !== false)
        .map((a) => ({
          key: String(a.id),
          name: str(a['attribute_name']) || 'Attribute',
          values: [...attributeValuesOf(a), ...(extra[String(a.id)] ?? [])],
          saved: true,
        })),
      ...runOptions,
    ],
    [attributes.data, extra, runOptions],
  );
  const { active, total, combos, repeated } = useMemo(() => {
    const sets: OptionSet[] = options.map((o) => ({
      name: o.name,
      values: o.values.filter((v) => (picked[o.key] ?? []).includes(v)),
    }));
    const clash = repeatedOptionName(sets);
    const count = clash ? 0 : combinationCount(sets);
    const list = count === 0 || count > MAX_COMBINATIONS ? [] : combinations(sets);
    return {
      active: sets.filter((set) => set.values.length > 0),
      total: count > MAX_COMBINATIONS ? count : list.length,
      combos: list,
      repeated: clash,
    };
  }, [options, picked]);
  const existing = useMemo(
    () => new Set([...existingCombinationKeys(variants.data?.items ?? []), ...createdKeys]),
    [variants.data, createdKeys],
  );
  const fresh = useMemo(() => combos.filter((c) => !existing.has(c.key)), [combos, existing]);
  const toCreate = useMemo(() => fresh.filter((c) => !excluded.has(c.key)), [fresh, excluded]);
  const p = product.data;
  const priceAmount = Number(amount);
  const pricingValid = amountError(pricing, amount) === undefined;
  const canCreate = Boolean(
    p &&
    !product.loading &&
    !product.error &&
    !product.lastError &&
    variants.data &&
    !variants.data.truncated &&
    !variants.loading &&
    !variants.error &&
    !variants.lastError &&
    pricingValid &&
    can('productvariant:create'),
  );
  const retry = toCreate.filter((combo) => failures.some((failure) => failure.key === combo.key));
  const dirty =
    Object.values(picked).some((values) => values.length > 0) ||
    runOptions.length > 0 ||
    Object.keys(extra).length > 0 ||
    excluded.size > 0 ||
    pricing !== 'same' ||
    amount !== '' ||
    typing.size > 0;
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The values you picked and the options you added are not kept.',
  });
  const productPath = `${erpModulePath('catalog', `products/${productId}`)}?tab=variants`;

  const onTyping = useCallback(
    (key: string, typed: boolean) =>
      setTyping((current) => {
        if (current.has(key) === typed) return current;
        const next = new Set(current);
        if (typed) next.add(key);
        else next.delete(key);
        return next;
      }),
    [],
  );

  const setPickedFor = (key: string, values: readonly string[]) =>
    setPicked((current) => ({ ...current, [key]: values }));

  const toggleValue = (key: string, value: string) =>
    setPicked((current) => {
      const list = current[key] ?? [];
      return {
        ...current,
        [key]: list.includes(value) ? list.filter((v) => v !== value) : [...list, value],
      };
    });

  const toggleCombo = (key: string) =>
    setExcluded((current) => {
      const next = new Set(current);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });

  const selectMatches = (keys: readonly string[], selected: boolean) =>
    setExcluded((current) => {
      const next = new Set(current);
      for (const key of keys) {
        if (selected) next.delete(key);
        else next.add(key);
      }
      return next;
    });

  const addRunOption = (name: string, values: readonly string[]) => {
    const clean = name.trim();
    if (!clean || values.length === 0) return false;
    if (options.some((o) => o.name.toLowerCase() === clean.toLowerCase())) {
      setError(`There is already an option called ${clean}.`);
      return false;
    }
    const key = `run:${Date.now()}`;
    setRunOptions((current) => [...current, { key, name: clean, values, saved: false }]);
    setPickedFor(key, [...values]);
    setError(null);
    announce(`Added ${clean} with ${countOf(values.length, 'value')}, all picked.`);
    return true;
  };

  const removeRunOption = (option: VariantOption) => {
    setRunOptions((current) => current.filter((o) => o.key !== option.key));
    setPicked((current) => {
      if (!(option.key in current)) return current;
      const { [option.key]: _removed, ...rest } = current;
      return rest;
    });
    onTyping(option.key, false);
    announce(`Removed ${option.name}.`);
  };

  const addValuesTo = (option: VariantOption, values: readonly string[]) => {
    if (option.saved) {
      setExtra((current) => ({
        ...current,
        [option.key]: [...(current[option.key] ?? []), ...values],
      }));
    } else {
      setRunOptions((current) =>
        current.map((o) => (o.key === option.key ? { ...o, values: [...o.values, ...values] } : o)),
      );
    }
    setPicked((current) => ({
      ...current,
      [option.key]: [...(current[option.key] ?? []), ...values],
    }));
  };

  const generate = async (batch: readonly Combination[]) => {
    if (!p || !canCreate || batch.length === 0 || generating.current) return;
    generating.current = true;
    setBusy(true);
    setError(null);
    setFailures([]);
    setProgress({ processed: 0, total: batch.length });
    const saved: string[] = [];
    const failed: Failure[] = [];
    for (const [index, combo] of batch.entries()) {
      try {
        await createEntity('ProductVariant', {
          product_id: productId,
          attributes: combo.attributes,
          pricing_mode: pricing,
          ...(pricing === 'extra' ? { price_extra: priceAmount } : {}),
          ...(pricing === 'fixed' ? { price: priceAmount } : {}),
          is_active: true,
        });
        saved.push(combo.key);
      } catch (err) {
        failed.push({
          key: combo.key,
          name: previewVariantName(str(p['name']), combo.attributes),
          message: err instanceof Error && err.message ? err.message : 'Not created',
        });
      }
      setProgress({ processed: index + 1, total: batch.length });
    }
    const type = str(p['product_type']);
    const created = saved.length;
    if (created > 0 && (type === '' || type === 'standard')) {
      try {
        await updateEntity(
          'Product',
          productId,
          { product_type: 'variant' },
          str(p['updated_at']) || undefined,
        );
      } catch (err) {
        const reason = err instanceof Error && err.message ? ` ${err.message}` : '';
        toast.push(
          `The variants were made, but the product could not be marked “Has variants”.${reason} Set its type on the product form so its labels and till show the variants.`,
          'warn',
        );
      }
    }
    invalidateErpResources('entity:ProductVariant:');
    invalidateErpResources('entity:Product:');
    generating.current = false;
    setBusy(false);
    setFailures(failed);
    setCreatedKeys((previous) => new Set([...previous, ...saved]));
    if (created > 0) {
      toast.push(
        `Created ${countOf(created, 'variant')}${failed.length ? `; ${formatCount(failed.length)} failed` : ''}`,
        failed.length ? 'info' : 'success',
      );
    }
    if (!mounted.current) return;
    if (failed.length === 0 && created > 0 && batch.length === toCreate.length) {
      void navigate(productPath);
    } else {
      variants.reload();
      product.reload();
      if (created === 0) setError('No variant was created. The reasons are listed below.');
    }
  };

  if (!productId) {
    return (
      <ErpPage
        size="default"
        icon={Wand2Icon}
        eyebrow="Catalog"
        title="Generate variants"
        description="Pick sizes, colors and other options; every combination becomes a variant with its own SKU."
      >
        <ErpSection title="Which product?" className="max-w-xl" padded collapsible={false}>
          <Field label="Product">
            <RefPicker
              entity="Product"
              name="product"
              label="Product"
              value=""
              onChange={(id) => id && setProductId(id)}
            />
          </Field>
        </ErpSection>
      </ErpPage>
    );
  }

  const productName = p ? str(p['name']) || 'Unnamed product' : 'Product';

  return (
    <ErpPage
      size="default"
      icon={Wand2Icon}
      eyebrow="Catalog"
      title="Generate variants"
      description="Pick the values to combine. Every new combination becomes a variant; ones the product has are skipped."
      actions={
        <ButtonLink
          to={productPath}
          icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
          onClick={(event) => {
            if (!dirty || !isPlainClick(event)) return;
            event.preventDefault();
            guard(() => void navigate(productPath));
          }}
        >
          Back to the product
        </ButtonLink>
      }
    >
      {prompt}
      <ErpStack>
        {(product.error || product.lastError) && (
          <LoadFailed
            title="Could not load the product."
            error={product.error || product.lastError || ''}
            onRetry={product.reload}
          />
        )}
        {product.data === null && (
          <ErpEmpty
            className="py-3"
            icon={<PackageXIcon />}
            title="This product was not found"
            hint="It may have been deleted. Pick another product."
            action={
              <Btn variant="ghost" onClick={() => guard(() => setProductId(null))}>
                Pick a product
              </Btn>
            }
          />
        )}
        {p ? (
          <ProductBand
            product={p}
            variantTotal={variants.error && !variants.data ? null : variants.data?.total}
            currency={currency}
          />
        ) : (
          product.data === undefined &&
          !product.error && <Skeleton className="h-16" ariaLabel="Loading the product" />
        )}
        {(variants.error || variants.lastError || variants.data?.truncated) && (
          <LoadFailed
            title="Could not check the product's variants."
            error={
              variants.error ||
              variants.lastError ||
              'The variant list was incomplete. Check it again before creating variants.'
            }
            onRetry={variants.reload}
          />
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
        {repeated && (
          <ErpFormError>{`Two attributes are called ${repeated}. Pick values from only one of them.`}</ErpFormError>
        )}

        <fieldset disabled={busy} className="m-0 min-w-0 border-0 p-0">
          <ErpColumns template="minmax(0, 26rem) minmax(0, 1fr)">
            <ErpStack className="min-w-0">
              <OptionsSection
                options={options}
                picked={picked}
                loaded={Boolean(attributes.data)}
                error={attributes.error}
                onRetry={attributes.reload}
                canViewAttributes={can('productattribute:view')}
                onToggleValue={(option, value) => toggleValue(option.key, value)}
                onSetPicked={(option, values) => setPickedFor(option.key, values)}
                onAddValues={addValuesTo}
                onRemove={removeRunOption}
                onTyping={onTyping}
              />

              <AddOptionSection onAdd={addRunOption} onTyping={onTyping} />

              <PricingSection
                pricing={pricing}
                amount={amount}
                onPricing={setPricing}
                onAmount={setAmount}
              />
            </ErpStack>

            <CombinationsSection
              total={total}
              combos={combos}
              freshCount={fresh.length}
              toCreateCount={toCreate.length}
              active={active}
              existing={existing}
              excluded={excluded}
              onToggle={toggleCombo}
              onSelectMatches={selectMatches}
              productName={productName}
              skuBase={p ? { sku: str(p['sku']), name: str(p['name']) } : null}
              busy={busy}
              progress={progress}
              canCreate={canCreate}
              onCreate={() => void generate(toCreate)}
              retryCount={retry.length}
              onRetry={() => void generate(retry)}
              failures={failures}
            />
          </ErpColumns>
        </fieldset>
      </ErpStack>
    </ErpPage>
  );
}
