import { useEffect, useId, useMemo, useState } from 'react';
import type { JSX } from 'react';
import { CopyIcon, Maximize2Icon, TagIcon, Trash2Icon } from 'lucide-react';
import { countLabel } from '@/lib/utils/plural';
import type { Product } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import {
  CURRENCIES,
  chargedPrice,
  discountPercent,
  formatMoney,
  savingsAmount,
} from '../../lib/pricing';
import {
  isoDay,
  productCopy,
  productIssues,
  resolvePackQty,
  UNIT_OPTIONS,
  unitFromSelect,
} from './productList';
import { FieldMessage, PriceInput } from './PriceInput';
import { OfferDateField } from './OfferDateField';
import { MultiBuyFields, PrintCopiesField, ProductPhotoField } from './ProductFields';

export function ProductEditForm({
  id,
  product,
  autoFocusName,
  onDuplicated,
  onDeleted,
  onOpenDialog,
}: {
  id: string;
  product: Product;
  autoFocusName: boolean;
  onDuplicated(id: string): void;
  onDeleted(product: Product): void;
  onOpenDialog?: (() => void) | undefined;
}): JSX.Element {
  const currency = useProjectStore((state) => state.settings.currency);
  const locale = useProjectStore((state) => state.settings.locale);
  const charmEnding = useProjectStore((state) => state.settings.charmEnding);
  const nodes = useProjectStore((state) => state.nodes);
  const products = useProjectStore((state) => state.products);
  const editingLabelId = useProjectStore((state) => state.editingLabelId);
  const updateProduct = useProjectStore((state) => state.updateProduct);
  const addProduct = useProjectStore((state) => state.addProduct);
  const removeProducts = useProjectStore((state) => state.removeProducts);
  const bindProduct = useProjectStore((state) => state.bindProduct);
  const baseId = useId();
  const [tagged, setTagged] = useState<number | null>(null);

  const sizesText = (product.sizes ?? []).join(', ');
  const [sizesDraft, setSizesDraft] = useState(sizesText);
  const [sizesFocused, setSizesFocused] = useState(false);
  const packText = product.packQty === undefined ? '' : String(product.packQty);
  const [packDraft, setPackDraft] = useState(packText);
  const [packFocused, setPackFocused] = useState(false);

  // An undo or an import can change the product under an open form; a stale
  // draft would write the old value back the next time the field is left.
  useEffect(() => {
    if (!sizesFocused) setSizesDraft(sizesText);
  }, [sizesText, sizesFocused]);

  useEffect(() => {
    if (!packFocused) setPackDraft(packText);
  }, [packText, packFocused]);

  useEffect(() => {
    if (tagged === null) return;
    const timer = window.setTimeout(() => setTagged(null), 2000);
    return () => window.clearTimeout(timer);
  }, [tagged]);

  const categories = useMemo(() => {
    const set = new Set<string>();
    for (const candidate of Object.values(products)) {
      if (candidate.category) set.add(candidate.category);
    }
    return [...set].sort();
  }, [products]);

  const pricing = { charmEnding, currency };
  const issues = productIssues(product, isoDay(new Date()), pricing);
  const charged = chargedPrice(product, pricing);
  const discount =
    product.oldPrice !== undefined ? discountPercent(product.oldPrice, charged) : null;
  const saving = savingsAmount(product.oldPrice, charged);

  const commitSizes = () => {
    const sizes = sizesDraft
      .split(/[,/;|]+/)
      .map((s) => s.trim())
      .filter((s) => s !== '');
    updateProduct(product.id, { sizes: sizes.length > 0 ? sizes : undefined });
    setSizesDraft(sizes.join(', '));
  };

  const commitPackQty = () => {
    const packQty = resolvePackQty(packDraft);
    setPackDraft(packQty === undefined ? '' : String(packQty));
    if (packQty !== product.packQty) updateProduct(product.id, { packQty });
  };

  const selectedNodeIds = nodes.filter((node) => node.selected).map((node) => node.id);
  const tagTargets =
    selectedNodeIds.length > 0 ? selectedNodeIds : editingLabelId ? [editingLabelId] : [];

  const duplicate = () => {
    onDuplicated(addProduct(productCopy(product, products)));
  };

  return (
    <div id={id} className="product-form">
      <fieldset className="product-form__group">
        <legend>Basics</legend>
        <label className="field">
          <span>Name</span>
          <input
            type="text"
            autoFocus={autoFocusName}
            onFocus={(event) => {
              if (autoFocusName) event.currentTarget.select();
            }}
            value={product.name}
            aria-invalid={Boolean(issues.name)}
            aria-describedby={issues.name ? `${baseId}-name` : undefined}
            onChange={(event) => updateProduct(product.id, { name: event.target.value })}
          />
          {issues.name ? (
            <FieldMessage id={`${baseId}-name`} tone="error">
              {issues.name}
            </FieldMessage>
          ) : null}
        </label>
        <label className="field">
          <span>Arabic name</span>
          <input
            type="text"
            dir="rtl"
            lang="ar"
            value={product.nameAr ?? ''}
            onChange={(event) =>
              updateProduct(product.id, {
                nameAr: event.target.value || undefined,
              })
            }
          />
        </label>
        <ProductPhotoField product={product} />
      </fieldset>

      <fieldset className="product-form__group">
        <legend>
          Pricing
          {discount !== null && saving !== null ? (
            <span className="lp-chip lp-chip--red">
              -{discount}% · saves {formatMoney(saving, currency, { locale })}
            </span>
          ) : null}
        </legend>
        <div className="field-row">
          <PriceInput
            label={`Price (${CURRENCIES[currency].code})`}
            minor={product.price}
            currency={currency}
            required
            warning={issues.price}
            onCommit={(minor) => {
              if (minor !== undefined) updateProduct(product.id, { price: minor });
            }}
          />
          <PriceInput
            label="Was price"
            minor={product.oldPrice}
            currency={currency}
            warning={issues.oldPrice}
            onCommit={(minor) => updateProduct(product.id, { oldPrice: minor })}
          />
        </div>
        <MultiBuyFields product={product} currency={currency} />
      </fieldset>

      <fieldset className="product-form__group">
        <legend>Pack &amp; codes</legend>
        <div className="field-row">
          <label className="field">
            <span>Pack qty</span>
            <input
              type="number"
              min={0}
              step="any"
              value={packDraft}
              onChange={(event) => setPackDraft(event.target.value)}
              onFocus={() => setPackFocused(true)}
              onBlur={() => {
                setPackFocused(false);
                commitPackQty();
              }}
              onKeyDown={(event) => {
                if (event.key === 'Enter') commitPackQty();
              }}
            />
          </label>
          <label className="field">
            <span>Unit</span>
            <select
              value={product.unit ?? ''}
              onChange={(event) =>
                updateProduct(product.id, {
                  unit: unitFromSelect(event.target.value),
                })
              }
            >
              <option value="">None</option>
              {UNIT_OPTIONS.map((unit) => (
                <option key={unit} value={unit}>
                  {unit}
                </option>
              ))}
            </select>
          </label>
        </div>
        <div className="field-row">
          <label className="field">
            <span>SKU</span>
            <input
              type="text"
              autoComplete="off"
              spellCheck={false}
              value={product.sku ?? ''}
              onChange={(event) =>
                updateProduct(product.id, {
                  sku: event.target.value || undefined,
                })
              }
            />
          </label>
          <label className="field">
            <span>Barcode</span>
            <input
              type="text"
              className="mono"
              autoComplete="off"
              spellCheck={false}
              value={product.barcode ?? ''}
              aria-invalid={Boolean(issues.barcode)}
              aria-describedby={issues.barcode ? `${baseId}-barcode` : undefined}
              onChange={(event) =>
                updateProduct(product.id, {
                  barcode: event.target.value || undefined,
                })
              }
            />
          </label>
        </div>
        {issues.barcode ? (
          <FieldMessage id={`${baseId}-barcode`} tone="warning">
            {issues.barcode}
          </FieldMessage>
        ) : null}
      </fieldset>

      <fieldset className="product-form__group">
        <legend>Merchandising</legend>
        <div className="field-row">
          <label className="field">
            <span>Category</span>
            <input
              type="text"
              list={`${baseId}-categories`}
              value={product.category ?? ''}
              onChange={(event) =>
                updateProduct(product.id, {
                  category: event.target.value || undefined,
                })
              }
            />
            <datalist id={`${baseId}-categories`}>
              {categories.map((category) => (
                <option key={category} value={category} />
              ))}
            </datalist>
          </label>
          <label className="field">
            <span>Brand</span>
            <input
              type="text"
              value={product.brand ?? ''}
              onChange={(event) =>
                updateProduct(product.id, {
                  brand: event.target.value || undefined,
                })
              }
            />
          </label>
        </div>
        <div className="field-row">
          <label className="field">
            <span>Origin</span>
            <input
              type="text"
              dir="auto"
              placeholder="Country of origin"
              value={product.origin ?? ''}
              onChange={(event) =>
                updateProduct(product.id, {
                  origin: event.target.value || undefined,
                })
              }
            />
          </label>
          <label className="field">
            <span>Sizes</span>
            <input
              type="text"
              placeholder="S, M, L"
              value={sizesDraft}
              onChange={(event) => setSizesDraft(event.target.value)}
              onFocus={() => setSizesFocused(true)}
              onBlur={() => {
                setSizesFocused(false);
                commitSizes();
              }}
              onKeyDown={(event) => {
                if (event.key === 'Enter') commitSizes();
              }}
            />
          </label>
        </div>
        <label className="field">
          <span>Note</span>
          <input
            type="text"
            dir="auto"
            placeholder="Limit 4 per customer"
            value={product.note ?? ''}
            onChange={(event) =>
              updateProduct(product.id, {
                note: event.target.value || undefined,
              })
            }
          />
        </label>
      </fieldset>

      <fieldset className="product-form__group">
        <legend>Offer dates</legend>
        <div className="field-row offer-dates">
          <OfferDateField
            key={`${product.id}-from`}
            label="Valid from"
            value={product.validFrom}
            locale={locale}
            onChange={(validFrom) => updateProduct(product.id, { validFrom })}
          />
          <OfferDateField
            key={`${product.id}-until`}
            label="Valid until"
            value={product.validUntil}
            locale={locale}
            describedBy={issues.validUntil ? `${baseId}-valid` : undefined}
            onChange={(validUntil) => updateProduct(product.id, { validUntil })}
          />
        </div>
        {issues.validUntil ? (
          <FieldMessage id={`${baseId}-valid`} tone="warning">
            {issues.validUntil}
          </FieldMessage>
        ) : null}
      </fieldset>

      <fieldset className="product-form__group">
        <legend>Printing</legend>
        <PrintCopiesField product={product} />
      </fieldset>

      <div className="product-form__actions">
        <button
          tabIndex={0}
          type="button"
          className="button button--small"
          disabled={tagTargets.length === 0}
          title={
            tagTargets.length === 0
              ? 'Select a label on the canvas, or open one for editing'
              : 'Bind this product to the selected label'
          }
          onClick={() => {
            for (const nodeId of tagTargets) bindProduct(nodeId, product.id);
            setTagged(tagTargets.length);
          }}
        >
          <TagIcon size={13} aria-hidden="true" />
          {tagged !== null ? `Tagged ${countLabel(tagged, 'label')}` : 'Tag selected label'}
        </button>
        {onOpenDialog ? (
          <button
            tabIndex={0}
            type="button"
            className="button button--small"
            title="Open all product fields in the full multi-column editor dialog"
            onClick={onOpenDialog}
          >
            <Maximize2Icon size={13} aria-hidden="true" />
            Full dialog
          </button>
        ) : null}
        <button tabIndex={0} type="button" className="button button--small" onClick={duplicate}>
          <CopyIcon size={13} aria-hidden="true" />
          Duplicate
        </button>
        <button
          tabIndex={0}
          type="button"
          className="button button--small button--danger"
          onClick={() => {
            removeProducts([product.id]);
            onDeleted(product);
          }}
        >
          <Trash2Icon size={13} aria-hidden="true" />
          Delete
        </button>
      </div>
    </div>
  );
}
