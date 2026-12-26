import type { JSX } from 'react';
import { MinusIcon, PlusIcon } from 'lucide-react';
import type { CurrencyCode, Product } from '../../lib/types';
import { CURRENCIES, formatMoney, MIN_DEAL_QTY } from '../../lib/pricing';
import { clampPrintCopies, MAX_PRINT_COPIES } from '../../lib/sheetMath';
import { resolveDealQty, stepCopies, UNIT_OPTIONS, unitFromSelect } from './productList';
import { FieldMessage, PriceInput } from './PriceInput';
import { OfferDateField } from './OfferDateField';

export interface ProductEditPricingColumnProps {
  baseId: string;
  product: Product;
  currency: CurrencyCode;
  locale: string;
  issues: ReturnType<typeof import('./productList').productIssues>;
  discount: number | null;
  saving: number | null;
  dealSavings: number | null;
  currentCopies: number;
  defaultCopies: number;
  packDraft: string;
  dealQtyDraft: string;
  copiesDraft: string;
  onPackDraftChange(value: string): void;
  onPackFocusChange(focused: boolean): void;
  onCommitPackQty(): void;
  onDealQtyDraftChange(value: string): void;
  onDealQtyFocusChange(focused: boolean): void;
  onCommitDealQty(): void;
  onCopiesDraftChange(value: string): void;
  onCopiesFocusChange(focused: boolean): void;
  onCommitCopies(...given: [copies?: number | undefined]): void;
  onUpdate(patch: Partial<Product>): void;
}

export function ProductEditPricingColumn({
  baseId,
  product,
  currency,
  locale,
  issues,
  discount,
  saving,
  dealSavings,
  currentCopies,
  defaultCopies,
  packDraft,
  dealQtyDraft,
  copiesDraft,
  onPackDraftChange,
  onPackFocusChange,
  onCommitPackQty,
  onDealQtyDraftChange,
  onDealQtyFocusChange,
  onCommitDealQty,
  onCopiesDraftChange,
  onCopiesFocusChange,
  onCommitCopies,
  onUpdate,
}: ProductEditPricingColumnProps): JSX.Element {
  const deal = product.multiBuy;

  return (
    <div className="product-edit-dialog__col">
      <fieldset className="product-form__group">
        <legend>
          Pricing &amp; Multi-Buy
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
              if (minor !== undefined) onUpdate({ price: minor });
            }}
          />
          <PriceInput
            label="Was price"
            minor={product.oldPrice}
            currency={currency}
            warning={issues.oldPrice}
            onCommit={(minor) => onUpdate({ oldPrice: minor })}
          />
        </div>

        <div className="field-row">
          <label className="field">
            <span>Pack Qty</span>
            <input
              type="number"
              min={0}
              step="any"
              placeholder="e.g. 500"
              value={packDraft}
              onChange={(e) => onPackDraftChange(e.target.value)}
              onFocus={() => onPackFocusChange(true)}
              onBlur={() => {
                onPackFocusChange(false);
                onCommitPackQty();
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter') onCommitPackQty();
              }}
            />
          </label>
          <label className="field">
            <span>Unit of Measure</span>
            <select
              value={product.unit ?? ''}
              onChange={(e) =>
                onUpdate({
                  unit: unitFromSelect(e.target.value),
                })
              }
            >
              <option value="">None</option>
              {UNIT_OPTIONS.map((u) => (
                <option key={u} value={u}>
                  {u}
                </option>
              ))}
            </select>
          </label>
        </div>

        <div className={`deal-block${deal ? ' is-active' : ''}`}>
          <div className="field-row">
            <label className="field">
              <span>Multi-buy bundle qty</span>
              <input
                type="number"
                min={MIN_DEAL_QTY}
                step={1}
                value={dealQtyDraft}
                onChange={(e) => onDealQtyDraftChange(e.target.value)}
                onFocus={() => onDealQtyFocusChange(true)}
                onBlur={() => {
                  onDealQtyFocusChange(false);
                  onCommitDealQty();
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') onCommitDealQty();
                }}
              />
            </label>
            <PriceInput
              label="Bundle price"
              minor={deal?.price}
              currency={currency}
              onCommit={(minor) => {
                if (minor !== undefined && minor > 0) {
                  const currentQty = deal?.qty ?? resolveDealQty(dealQtyDraft, MIN_DEAL_QTY);
                  onUpdate({
                    multiBuy: { ...deal, qty: currentQty, price: minor },
                  });
                } else if (deal) {
                  onUpdate({ multiBuy: undefined });
                }
              }}
            />
          </div>
          {deal && dealSavings !== null ? (
            <div className="deal-readout">
              <span>
                Saves <em>{formatMoney(dealSavings, currency, { locale })}</em>
              </span>
              <button
                tabIndex={0}
                type="button"
                className="button button--small button--subtle"
                onClick={() => onUpdate({ multiBuy: undefined })}
              >
                Remove deal
              </button>
            </div>
          ) : null}
        </div>
      </fieldset>

      <fieldset className="product-form__group">
        <legend>Inventory &amp; Print</legend>
        <div className="field-row">
          <label className="field">
            <span>SKU</span>
            <input
              type="text"
              className="mono"
              autoComplete="off"
              spellCheck={false}
              placeholder="e.g. TSH-001"
              value={product.sku ?? ''}
              onChange={(e) =>
                onUpdate({
                  sku: e.target.value || undefined,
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
              placeholder="e.g. 6221234567890"
              value={product.barcode ?? ''}
              aria-invalid={Boolean(issues.barcode)}
              aria-describedby={issues.barcode ? `${baseId}-barcode-err` : undefined}
              onChange={(e) =>
                onUpdate({
                  barcode: e.target.value || undefined,
                })
              }
            />
            {issues.barcode ? (
              <FieldMessage id={`${baseId}-barcode-err`} tone="error">
                {issues.barcode}
              </FieldMessage>
            ) : null}
          </label>
        </div>

        <div className="field-row">
          <div className="field copies-field">
            <label htmlFor={`${baseId}-copies-input`}>Print Copies (on sheet)</label>
            <div className="copies-field__row">
              <div className="copies-field__stepper" role="group" aria-label="Print copies">
                <button
                  tabIndex={0}
                  type="button"
                  className="copies-field__step"
                  aria-label="One fewer copy"
                  disabled={currentCopies <= 1}
                  onClick={() => {
                    const next = stepCopies(product.copies, defaultCopies, -1);
                    onCommitCopies(next);
                  }}
                >
                  <MinusIcon size={13} aria-hidden="true" />
                </button>
                <input
                  id={`${baseId}-copies-input`}
                  type="number"
                  min={1}
                  max={MAX_PRINT_COPIES}
                  step={1}
                  placeholder={String(defaultCopies)}
                  value={copiesDraft}
                  onChange={(e) => {
                    onCopiesDraftChange(e.target.value);
                    const next = Number(e.target.value);
                    if (
                      e.target.value.trim() !== '' &&
                      Number.isInteger(next) &&
                      next === clampPrintCopies(next)
                    ) {
                      onUpdate({ copies: next });
                    }
                  }}
                  onFocus={() => onCopiesFocusChange(true)}
                  onBlur={() => {
                    onCopiesFocusChange(false);
                    onCommitCopies();
                  }}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') onCommitCopies();
                  }}
                />
                <button
                  tabIndex={0}
                  type="button"
                  className="copies-field__step"
                  aria-label="One more copy"
                  disabled={currentCopies >= MAX_PRINT_COPIES}
                  onClick={() => {
                    const next = stepCopies(product.copies, defaultCopies, 1);
                    onCommitCopies(next);
                  }}
                >
                  <PlusIcon size={13} aria-hidden="true" />
                </button>
              </div>
              {product.copies !== undefined ? (
                <button
                  tabIndex={0}
                  type="button"
                  className="products-panel__text-button"
                  onClick={() => onCommitCopies(undefined)}
                >
                  Use default ({defaultCopies})
                </button>
              ) : null}
            </div>
          </div>
        </div>

        <div className="field-row offer-dates">
          <OfferDateField
            key={`${product.id}-from`}
            label="Valid from"
            value={product.validFrom}
            locale={locale}
            onChange={(validFrom) => onUpdate({ validFrom })}
          />
          <OfferDateField
            key={`${product.id}-until`}
            label="Valid until"
            value={product.validUntil}
            locale={locale}
            describedBy={issues.validUntil ? `${baseId}-valid-err` : undefined}
            onChange={(validUntil) => onUpdate({ validUntil })}
          />
        </div>
        {issues.validUntil ? (
          <FieldMessage id={`${baseId}-valid-err`} tone="error">
            {issues.validUntil}
          </FieldMessage>
        ) : null}
      </fieldset>
    </div>
  );
}
