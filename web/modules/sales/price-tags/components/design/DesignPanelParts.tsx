import { memo, useEffect, useId, useMemo, useState, type ReactNode } from 'react';
import { AlertCircleIcon, CheckIcon, ChevronDownIcon, PlusIcon } from 'lucide-react';
import type { CurrencyCode, Minor, Product, ProjectSettings } from '../../lib/types';
import { adBlockPreviewData, type AdBlockKind } from '../../lib/adBlocks';
import type { BadgeLanguage } from '../../lib/badges';
import { CURRENCIES, chargedPrice, discountPercent, parsePriceInput } from '../../lib/pricing';
import { useProjectStore } from '../../store/projectStore';
import { OfferDateField } from '../products/OfferDateField';
import { PreviewArt } from './BadgesSection';
import { priceDraft } from '../products/productList';
import {
  readCreateSectionOpen,
  writeCreateSectionOpen,
  type ChecklistStep,
} from './designPanelModel';
import type { JSX } from 'react';

export const NO_TARGET_HINT = 'Select a design on the canvas first — nothing is active to add to.';

const BLOCK_ART_WIDTH_PX = 44;
const BLOCK_ART_HEIGHT_PX = 32;

/** The block as it inserts, in the panel's wording and brand colours. */
export const BlockArt = memo(function BlockArt({
  kind,
  language,
  settings,
}: {
  kind: AdBlockKind;
  language: BadgeLanguage;
  settings: ProjectSettings;
}): JSX.Element {
  const data = useMemo(
    () => adBlockPreviewData(kind, language, settings.brandColors),
    [kind, language, settings.brandColors],
  );
  return (
    <PreviewArt
      data={data}
      settings={settings}
      widthPx={BLOCK_ART_WIDTH_PX}
      heightPx={BLOCK_ART_HEIGHT_PX}
    />
  );
});

/**
 * A Create section that folds away like the brand kit and remembers whether
 * it was left open.
 */
export function CreateSection({
  id,
  title,
  subtitle,
  children,
}: {
  id: string;
  title: string;
  subtitle: string;
  children: ReactNode;
}): JSX.Element {
  const [open, setOpen] = useState(() => readCreateSectionOpen(id));
  return (
    <details
      className="design-panel__section design-panel__disclosure"
      open={open}
      onToggle={(event) => {
        const next = event.currentTarget.open;
        setOpen(next);
        writeCreateSectionOpen(id, next);
      }}
    >
      <summary className="design-panel__section-heading design-panel__disclosure-summary">
        <span className="design-panel__disclosure-title">
          <strong>{title}</strong>
          <span>{subtitle}</span>
        </span>
        <ChevronDownIcon
          className="design-panel__disclosure-chevron"
          size={15}
          aria-hidden="true"
        />
      </summary>
      <div className="design-panel__disclosure-body">{children}</div>
    </details>
  );
}

function QuickPriceField({
  label,
  value,
  currency,
  locale,
  required,
  onCommit,
}: {
  label: string;
  value: Minor | undefined;
  currency: CurrencyCode;
  locale: string;
  required?: boolean | undefined;
  onCommit(value: Minor | undefined): void;
}) {
  const [draft, setDraft] = useState(() => priceDraft(value, currency, locale));
  const [error, setError] = useState<string | null>(null);
  const errorId = useId();

  useEffect(() => {
    setDraft(priceDraft(value, currency, locale));
    setError(null);
  }, [value, currency, locale]);

  const commit = () => {
    const trimmed = draft.trim();
    if (trimmed !== '' && trimmed === priceDraft(value, currency, locale)) {
      return;
    }
    if (trimmed === '' && !required) {
      if (value !== undefined) onCommit(undefined);
      return;
    }
    const parsed = parsePriceInput(trimmed, currency, locale);
    if (parsed === null) {
      setError(
        trimmed === ''
          ? 'A price is required.'
          : `Enter a valid ${CURRENCIES[currency].code} amount.`,
      );
      return;
    }
    onCommit(parsed);
    setDraft(priceDraft(parsed, currency, locale));
    setError(null);
  };

  return (
    <label className="design-panel__field">
      <span>{label}</span>
      <input
        value={draft}
        inputMode="decimal"
        required={required}
        aria-invalid={error !== null}
        aria-describedby={error ? errorId : undefined}
        onChange={(event) => {
          setDraft(event.target.value);
          setError(null);
        }}
        onBlur={commit}
        onKeyDown={(event) => {
          if (event.key === 'Enter') event.currentTarget.blur();
          if (event.key === 'Escape') {
            setDraft(priceDraft(value, currency, locale));
            setError(null);
          }
        }}
      />
      {error ? (
        <small id={errorId} className="design-panel__field-error" role="alert">
          <AlertCircleIcon size={11} aria-hidden="true" />
          {error}
        </small>
      ) : null}
    </label>
  );
}

export function OfferDetails({
  product,
  currency,
  locale,
  onUpdate,
}: {
  product: Product;
  currency: CurrencyCode;
  locale: string;
  onUpdate(patch: Partial<Product>): void;
}) {
  const charmEnding = useProjectStore((state) => state.settings.charmEnding);
  const discount =
    product.oldPrice === undefined
      ? null
      : discountPercent(product.oldPrice, chargedPrice(product, { charmEnding, currency }));

  return (
    <section className="design-panel__section design-panel__offer">
      <div className="design-panel__section-heading">
        <div>
          <strong>Offer details</strong>
          <span>Updates every price block in this design</span>
        </div>
        {discount !== null ? (
          <span className="lp-chip lp-chip--red design-panel__discount">
            -{discount}%<span className="lp-sr-only"> off</span>
          </span>
        ) : null}
      </div>
      <label className="design-panel__field">
        <span>Product name</span>
        <input value={product.name} onChange={(event) => onUpdate({ name: event.target.value })} />
      </label>
      <div className="design-panel__field-row">
        <QuickPriceField
          label={`Price (${CURRENCIES[currency].code})`}
          value={product.price}
          currency={currency}
          locale={locale}
          required
          onCommit={(price) => {
            if (price !== undefined) onUpdate({ price });
          }}
        />
        <QuickPriceField
          label="Was price"
          value={product.oldPrice}
          currency={currency}
          locale={locale}
          onCommit={(oldPrice) => onUpdate({ oldPrice })}
        />
      </div>
      <div className="design-panel__field-row offer-dates">
        <OfferDateField
          className="design-panel__field"
          label="Offer starts"
          value={product.validFrom}
          locale={locale}
          onChange={(validFrom) => onUpdate({ validFrom })}
        />
        <OfferDateField
          className="design-panel__field"
          label="Offer ends"
          value={product.validUntil}
          locale={locale}
          onChange={(validUntil) => onUpdate({ validUntil })}
        />
      </div>
      <label className="design-panel__field">
        <span>Brand</span>
        <input
          value={product.brand ?? ''}
          onChange={(event) => onUpdate({ brand: event.target.value || undefined })}
        />
      </label>
    </section>
  );
}

export function Checklist({
  steps,
  onAction,
}: {
  steps: ChecklistStep[];
  onAction(id: ChecklistStep['id']): void;
}): JSX.Element {
  const actionLabels: Record<ChecklistStep['id'], string> = {
    photo: 'Upload a product photo',
    product: 'Bind a product',
    price: 'Add a price lockup',
  };
  return (
    <ul className="design-panel__checklist" aria-label="Ad checklist">
      {steps.map((step) => (
        <li key={step.id}>
          {step.done ? (
            <span className="design-panel__step is-done">
              <span className="design-panel__step-icon">
                <CheckIcon size={10} strokeWidth={3} aria-hidden="true" />
              </span>
              {step.label}
              <span className="lp-sr-only"> — done</span>
            </span>
          ) : (
            <button
              tabIndex={0}
              type="button"
              className="design-panel__step"
              title={actionLabels[step.id]}
              aria-label={`${step.label} — to do. ${actionLabels[step.id]}`}
              onClick={() => onAction(step.id)}
            >
              <span className="design-panel__step-icon">
                <PlusIcon size={10} strokeWidth={3} aria-hidden="true" />
              </span>
              {step.label}
            </button>
          )}
        </li>
      ))}
    </ul>
  );
}
