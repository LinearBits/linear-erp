import { useCallback, useId, useMemo, useState } from 'react';
import { BadgePercentIcon } from 'lucide-react';
import { countOf } from '@erp/kit/format';
import type { Product } from '../../lib/types';
import { usePopoverDismiss } from '../../hooks/usePopoverDismiss';
import { useProjectStore } from '../../store/projectStore';
import { CURRENCIES } from '../../lib/pricing';
import { planBulkPricing, type BulkPricingPlan } from '../../lib/bulkPricing';
import { Segmented } from '../inspector/controls';
import { FieldMessage } from './PriceInput';
import { isoDay } from './productList';
import {
  ADJUST_ACTION_GROUPS,
  actionUsesCharm,
  actionUsesDate,
  adjustNotice,
  charmLabel,
  draftField,
  isAdjustAction,
  isOnSale,
  pastDateWarning,
  priceSamples,
  resolveAdjustDraft,
  SALE_MODES,
  summarizePlan,
  type AdjustDraft,
} from './adjustPricesModel';
import '../inspector/inspector.css';
import type { JSX } from 'react';

export function AdjustPricesPopover({
  selectedIds,
  onDone,
}: {
  selectedIds: readonly string[];
  onDone(notice: string | null): void;
}): JSX.Element {
  const baseId = useId();
  const dismiss = useCallback(() => onDone(null), [onDone]);
  const popoverRef = usePopoverDismiss<HTMLDivElement>(dismiss);
  const products = useProjectStore((state) => state.products);
  const settings = useProjectStore((state) => state.settings);
  const adjustProductPrices = useProjectStore((state) => state.adjustProductPrices);
  const targets = useMemo(
    () =>
      selectedIds
        .map((id) => products[id])
        .filter((product): product is Product => product !== undefined),
    [products, selectedIds],
  );
  const anyOnSale = targets.some((product) => isOnSale(product, settings));
  const charmAvailable = settings.charmEnding !== 'none';

  const [draft, setDraft] = useState<AdjustDraft>(() => ({
    action: 'lower-percent',
    percent: '',
    amount: '',
    price: '',
    saleMode: 'percent',
    validUntil: '',
    keepWasPrice: anyOnSale,
  }));
  const [charm, setCharm] = useState(charmAvailable);
  const patch = (next: Partial<AdjustDraft>) => setDraft((current) => ({ ...current, ...next }));

  const field = draftField(draft);
  const usesCharm = actionUsesCharm(draft.action);
  const usesDate = actionUsesDate(draft.action);
  const resolved = resolveAdjustDraft(draft, settings);
  const charmOn = usesCharm && charm && charmAvailable;
  const plan: BulkPricingPlan | null = resolved.adjustment
    ? planBulkPricing(targets, resolved.adjustment, {
        settings,
        charm: charmOn,
      })
    : null;
  const summary = plan ? summarizePlan(plan, draft.action, targets) : null;
  const samples = plan ? priceSamples(plan, settings) : [];
  const changed = plan?.updates.length ?? 0;
  const dateWarning = usesDate ? pastDateWarning(draft.validUntil, isoDay(new Date())) : null;
  const code = CURRENCIES[settings.currency].code;
  const fieldId = `${baseId}-value`;
  const problemId = `${baseId}-problem`;
  const fieldInvalid = resolved.problem !== null && !resolved.empty;

  const apply = () => {
    if (!resolved.adjustment || changed === 0) return;
    const result = adjustProductPrices(selectedIds, resolved.adjustment, {
      charm: charmOn,
    });
    onDone(result.updates.length > 0 ? adjustNotice(draft.action, result) : null);
  };

  return (
    <div
      ref={popoverRef}
      className="generate-popover price-adjust"
      role="group"
      aria-labelledby={`${baseId}-title`}
    >
      <p id={`${baseId}-title`} className="generate-popover__title">
        <BadgePercentIcon size={13} aria-hidden="true" />
        Adjust prices
        <span className="price-adjust__count">{targets.length} selected</span>
      </p>
      <div className="price-adjust__body">
        <label className="field">
          <span>Action</span>
          <select
            autoFocus
            value={draft.action}
            onChange={(event) => {
              if (isAdjustAction(event.target.value)) patch({ action: event.target.value });
            }}
          >
            {ADJUST_ACTION_GROUPS.map((group) => (
              <optgroup key={group.label} label={group.label}>
                {group.actions.map((action) => (
                  <option key={action.value} value={action.value}>
                    {action.label}
                  </option>
                ))}
              </optgroup>
            ))}
          </select>
        </label>

        {draft.action === 'start-sale' ? (
          <div className="field">
            <span>Discount</span>
            <Segmented
              ariaLabel="Discount"
              options={SALE_MODES}
              value={draft.saleMode}
              onChange={(saleMode) => patch({ saleMode })}
            />
          </div>
        ) : null}

        {field !== null ? (
          <div className="field">
            <label htmlFor={fieldId}>
              {field === 'percent'
                ? draft.action === 'start-sale'
                  ? 'Percent off'
                  : 'Percent'
                : field === 'amount'
                  ? `Amount (${code})`
                  : draft.action === 'set'
                    ? `New price (${code})`
                    : `Sale price (${code})`}
            </label>
            <div className={field === 'percent' ? 'price-adjust__affix' : undefined}>
              <input
                key={field}
                id={fieldId}
                type="text"
                inputMode="decimal"
                autoComplete="off"
                aria-invalid={fieldInvalid}
                aria-describedby={resolved.problem ? problemId : undefined}
                placeholder={field === 'percent' ? '15' : undefined}
                value={draft[field]}
                onChange={(event) => patch({ [field]: event.target.value })}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') {
                    event.preventDefault();
                    apply();
                  }
                }}
              />
              {field === 'percent' ? (
                <span className="price-adjust__suffix" aria-hidden="true">
                  %
                </span>
              ) : null}
            </div>
          </div>
        ) : null}

        {usesDate ? (
          <label className="field">
            <span>{draft.action === 'start-sale' ? 'Offer ends (optional)' : 'Offer ends'}</span>
            <input
              type="date"
              value={draft.validUntil}
              aria-describedby={dateWarning ? `${baseId}-date` : undefined}
              onChange={(event) => patch({ validUntil: event.target.value })}
            />
            {dateWarning ? (
              <FieldMessage id={`${baseId}-date`} tone="warning">
                {dateWarning}
              </FieldMessage>
            ) : null}
          </label>
        ) : null}

        <div className="price-adjust__preview">
          <p className="generate-popover__summary" role="status">
            {resolved.problem !== null ? (
              <span id={problemId}>{resolved.problem}</span>
            ) : (
              summary?.headline
            )}
          </p>
          {samples.length > 0 ? (
            <ul className="price-adjust__samples" aria-label="Examples">
              {samples.map((sample) => (
                <li key={sample.id}>
                  <span className="price-adjust__sample-name" title={sample.name}>
                    {sample.name}
                  </span>
                  <span className="price-adjust__sample-change">
                    <span>{sample.before}</span>
                    <span className="price-adjust__arrow" aria-hidden="true">
                      →
                    </span>
                    <span className="lp-sr-only"> becomes </span>
                    <strong>{sample.after}</strong>
                  </span>
                </li>
              ))}
            </ul>
          ) : null}
          {summary
            ? [...summary.skipped, ...summary.warnings].map((line, index) => (
                <FieldMessage key={line} id={`${baseId}-warning-${index}`} tone="warning">
                  {line}
                </FieldMessage>
              ))
            : null}
          {summary && summary.notes.length > 0 ? (
            <p className="price-adjust__notes">{summary.notes.join(' ')}</p>
          ) : null}
        </div>

        {draft.action === 'start-sale' && anyOnSale ? (
          <label
            className="generate-popover__check"
            title="Products already on sale are discounted from their was price, not from their sale price; any that would land above today's price are skipped"
          >
            <input
              type="checkbox"
              checked={draft.keepWasPrice}
              onChange={(event) => patch({ keepWasPrice: event.target.checked })}
            />
            Discount from existing was prices
          </label>
        ) : null}

        {usesCharm ? (
          <label
            className={`generate-popover__check${charmAvailable ? '' : ' is-disabled'}`}
            title={
              charmAvailable
                ? 'Rounds down when lowering and up when raising, so a discount is never smaller than asked'
                : 'Choose a charm ending in the project settings first'
            }
          >
            <input
              type="checkbox"
              checked={charm && charmAvailable}
              disabled={!charmAvailable}
              onChange={(event) => setCharm(event.target.checked)}
            />
            {charmLabel(settings.charmEnding)}
          </label>
        ) : null}
      </div>

      <div className="generate-popover__buttons">
        <button
          tabIndex={0}
          type="button"
          className="button button--small"
          onClick={() => onDone(null)}
        >
          Cancel
        </button>
        <button
          tabIndex={0}
          type="button"
          className="button button--small button--primary"
          disabled={changed === 0}
          onClick={apply}
        >
          {changed > 0 ? `Apply to ${countOf(changed, 'product')}` : 'Apply'}
        </button>
      </div>
    </div>
  );
}
