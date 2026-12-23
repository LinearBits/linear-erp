import { useEffect, useId, useRef, useState } from 'react';
import type { JSX } from 'react';
import { ImageIcon as ImageIcon, ImagePlusIcon, MinusIcon, PlusIcon } from 'lucide-react';
import type { CurrencyCode, Product } from '../../types';
import { useProjectStore } from '../../store/projectStore';
import {
  chargedPrice,
  formatMoney,
  MIN_DEAL_QTY,
  multiBuySavings,
  multiBuyUnitPrice,
} from '../../lib/pricing';
import { clampPrintCopies, MAX_PRINT_COPIES } from '../../lib/sheetMath';
import { importImageFile } from '../../lib/imageImport';
import { tooltipProps } from '../app/useTooltip';
import { PHOTO_ACCEPT, photoFileProblem } from '../design/designPanelModel';
import { resolveCopiesDraft, resolveDealQty, stepCopies } from './productList';
import { FieldMessage, PriceInput } from './PriceInput';

export function MultiBuyFields({
  product,
  currency,
}: {
  product: Product;
  currency: CurrencyCode;
}): JSX.Element {
  const locale = useProjectStore((state) => state.settings.locale);
  const charmEnding = useProjectStore((state) => state.settings.charmEnding);
  const updateProduct = useProjectStore((state) => state.updateProduct);
  const deal = product.multiBuy;
  const [pendingQty, setPendingQty] = useState(deal?.qty ?? MIN_DEAL_QTY);
  const qty = deal?.qty ?? pendingQty;
  const [qtyDraft, setQtyDraft] = useState(() => String(qty));
  const [qtyFocused, setQtyFocused] = useState(false);
  const moneyOpts = { locale };

  useEffect(() => {
    if (!qtyFocused) setQtyDraft(String(qty));
  }, [qty, qtyFocused]);

  const commitQty = () => {
    const clean = resolveDealQty(qtyDraft, qty);
    setPendingQty(clean);
    setQtyDraft(String(clean));
    if (deal && clean !== deal.qty)
      updateProduct(product.id, { multiBuy: { ...deal, qty: clean } });
  };

  const savings = multiBuySavings({
    ...product,
    price: chargedPrice(product, { charmEnding, currency }),
  });

  return (
    <div className={`deal-block${deal ? ' is-active' : ''}`}>
      <div className="field-row">
        <label className="field">
          <span>Multi-buy qty</span>
          <input
            type="number"
            min={MIN_DEAL_QTY}
            step={1}
            value={qtyDraft}
            onChange={(event) => setQtyDraft(event.target.value)}
            onFocus={() => setQtyFocused(true)}
            onBlur={() => {
              setQtyFocused(false);
              commitQty();
            }}
            onKeyDown={(event) => {
              if (event.key === 'Enter') commitQty();
            }}
          />
        </label>
        <PriceInput
          label="Deal price"
          minor={deal?.price}
          currency={currency}
          onCommit={(minor) =>
            updateProduct(product.id, {
              multiBuy: minor === undefined ? undefined : { qty, price: minor, label: deal?.label },
            })
          }
        />
      </div>
      {deal && (
        <>
          <label className="field">
            <span>Deal headline (optional)</span>
            <input
              type="text"
              placeholder="Buy 1 Get 1 Free"
              value={deal.label ?? ''}
              onChange={(event) =>
                updateProduct(product.id, {
                  multiBuy: {
                    ...deal,
                    label: event.target.value || undefined,
                  },
                })
              }
            />
          </label>
          <div className="deal-readout">
            <span>
              = <strong>{formatMoney(multiBuyUnitPrice(deal), currency, moneyOpts)}</strong> each
              {savings !== null && savings > 0 && (
                <em> · save {formatMoney(savings, currency, moneyOpts)} vs the single price</em>
              )}
            </span>
            <button
              tabIndex={0}
              type="button"
              className="button button--small"
              onClick={() => updateProduct(product.id, { multiBuy: undefined })}
            >
              Clear deal
            </button>
          </div>
        </>
      )}
    </div>
  );
}

export function PrintCopiesField({ product }: { product: Product }): JSX.Element {
  const copiesPerProduct = useProjectStore((state) => state.sheet.copiesPerProduct);
  const updateProduct = useProjectStore((state) => state.updateProduct);
  const baseId = useId();
  const own = product.copies;
  const [draft, setDraft] = useState(() => (own === undefined ? '' : String(own)));
  const [focused, setFocused] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const fallback = clampPrintCopies(copiesPerProduct);
  const current = own ?? fallback;

  useEffect(() => {
    if (!focused) setDraft(own === undefined ? '' : String(own));
  }, [own, focused]);

  const apply = (next: number | undefined) => {
    setDraft(next === undefined ? '' : String(next));
    if (next !== own) updateProduct(product.id, { copies: next });
  };

  const step = (direction: 1 | -1) => {
    const next = stepCopies(own, copiesPerProduct, direction);
    if (next !== current) apply(next);
  };

  return (
    <div className="field copies-field">
      <label htmlFor={`${baseId}-input`}>Print copies</label>
      <div className="copies-field__row">
        <div className="copies-field__stepper" role="group" aria-label="Print copies">
          <button
            type="button"
            className="copies-field__step"
            aria-label="One fewer copy"
            tabIndex={0}
            {...tooltipProps('One fewer copy')}
            aria-disabled={current <= 1}
            onClick={() => step(-1)}
          >
            <MinusIcon size={13} aria-hidden="true" />
          </button>
          <input
            ref={inputRef}
            id={`${baseId}-input`}
            type="number"
            inputMode="numeric"
            min={1}
            max={MAX_PRINT_COPIES}
            step={1}
            placeholder={String(fallback)}
            value={draft}
            aria-describedby={`${baseId}-hint`}
            onChange={(event) => {
              const text = event.target.value;
              setDraft(text);
              const next = Number(text);
              if (
                text.trim() !== '' &&
                Number.isInteger(next) &&
                next === clampPrintCopies(next) &&
                next !== own
              )
                updateProduct(product.id, { copies: next });
            }}
            onFocus={() => setFocused(true)}
            onBlur={() => {
              setFocused(false);
              apply(resolveCopiesDraft(draft, own));
            }}
            onKeyDown={(event) => {
              if (event.key === 'Enter') apply(resolveCopiesDraft(draft, own));
            }}
          />
          <button
            type="button"
            className="copies-field__step"
            aria-label="One more copy"
            tabIndex={0}
            {...tooltipProps('One more copy')}
            aria-disabled={current >= MAX_PRINT_COPIES}
            onClick={() => step(1)}
          >
            <PlusIcon size={13} aria-hidden="true" />
          </button>
        </div>
        {own !== undefined ? (
          <button
            tabIndex={0}
            type="button"
            className="products-panel__text-button"
            onClick={() => {
              apply(undefined);
              inputRef.current?.focus();
            }}
          >
            Use default
          </button>
        ) : null}
      </div>
      <small id={`${baseId}-hint`} className="copies-field__hint">
        {own === undefined
          ? `Prints the sheet default of ${fallback}.`
          : `Replaces the sheet default of ${fallback}.`}
      </small>
    </div>
  );
}

export function ProductPhotoField({ product }: { product: Product }): JSX.Element {
  const updateProduct = useProjectStore((state) => state.updateProduct);
  const baseId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const chooseRef = useRef<HTMLButtonElement>(null);
  const [working, setWorking] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const photo = product.imageSrc;

  const choose = async (file: File | undefined) => {
    if (!file) return;
    const problem = photoFileProblem(file);
    if (problem) {
      setError(problem);
      return;
    }
    setError(null);
    setWorking(true);
    try {
      const imported = await importImageFile(file);
      updateProduct(product.id, { imageSrc: imported.src });
    } catch (importError) {
      setError(importError instanceof Error ? importError.message : 'Could not import that image.');
    } finally {
      setWorking(false);
    }
  };

  return (
    <div className="field photo-field" role="group" aria-labelledby={`${baseId}-label`}>
      <span id={`${baseId}-label`}>Photo</span>
      <div className="photo-field__row">
        <span className="photo-field__thumb" aria-hidden="true">
          {photo ? <img src={photo} alt="" /> : <ImageIcon size={14} />}
        </span>
        <button
          tabIndex={working ? -1 : 0}
          ref={chooseRef}
          type="button"
          className="button button--small"
          disabled={working}
          aria-busy={working}
          aria-label={
            working ? 'Preparing photo' : photo ? 'Replace product photo' : 'Add product photo'
          }
          aria-describedby={error ? `${baseId}-error` : undefined}
          onClick={() => inputRef.current?.click()}
        >
          <ImagePlusIcon size={13} aria-hidden="true" />
          {working ? 'Preparing photo…' : photo ? 'Replace…' : 'Add photo…'}
        </button>
        {photo && !working ? (
          <button
            tabIndex={0}
            type="button"
            className="products-panel__text-button"
            aria-label="Remove product photo"
            onClick={() => {
              updateProduct(product.id, { imageSrc: undefined });
              setError(null);
              chooseRef.current?.focus();
            }}
          >
            Remove
          </button>
        ) : null}
        <input
          ref={inputRef}
          type="file"
          accept={PHOTO_ACCEPT}
          hidden
          onChange={(event) => {
            void choose(event.target.files?.[0]);
            event.target.value = '';
          }}
        />
      </div>
      {error ? (
        <FieldMessage id={`${baseId}-error`} tone="error">
          {error}
        </FieldMessage>
      ) : null}
    </div>
  );
}
