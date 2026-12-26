import { useEffect, useId, useState, type ReactNode } from 'react';
import { AlertCircleIcon, AlertTriangleIcon } from 'lucide-react';
import type { CurrencyCode, Minor } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import { parsePriceInput } from '../../lib/pricing';
import { priceDraft, priceDraftError, resolvePriceCommit } from './productList';
import type { JSX } from 'react';

export function FieldMessage({
  id,
  tone,
  children,
}: {
  id: string;
  tone: 'error' | 'warning';
  children: ReactNode;
}): JSX.Element {
  const Icon = tone === 'error' ? AlertCircleIcon : AlertTriangleIcon;
  return (
    <small id={id} className={`lp-field-msg lp-field-msg--${tone}`}>
      <Icon size={11} aria-hidden="true" />
      {children}
    </small>
  );
}

export function PriceInput({
  label,
  minor,
  currency,
  required,
  warning,
  onCommit,
}: {
  label: string;
  minor: Minor | undefined;
  currency: CurrencyCode;
  required?: boolean | undefined;
  warning?: string | undefined;
  onCommit(minor: Minor | undefined): void;
}): JSX.Element {
  const locale = useProjectStore((state) => state.settings.locale);
  const [draft, setDraft] = useState(() => priceDraft(minor, currency, locale));
  const [focused, setFocused] = useState(false);
  const messageId = useId();

  useEffect(() => {
    if (!focused) setDraft(priceDraft(minor, currency, locale));
  }, [minor, currency, locale, focused]);

  const empty = draft.trim() === '';
  const error = priceDraftError(draft, { currency, locale, required });
  const invalid = error !== null;
  const message = error ?? (focused ? undefined : warning);

  const commit = () => {
    const next = resolvePriceCommit(draft, minor, {
      currency,
      locale,
      required,
    });
    if (next) onCommit(next.minor);
    const parsed = empty ? null : parsePriceInput(draft, currency, locale);
    if (parsed !== null) setDraft(priceDraft(parsed, currency, locale));
  };

  return (
    <label className="field">
      <span>{label}</span>
      <input
        type="text"
        inputMode="decimal"
        aria-invalid={invalid}
        aria-describedby={message ? messageId : undefined}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
        onFocus={() => setFocused(true)}
        onBlur={() => {
          setFocused(false);
          commit();
        }}
        onKeyDown={(event) => {
          if (event.key === 'Enter') commit();
        }}
      />
      {message ? (
        <FieldMessage id={messageId} tone={error ? 'error' : 'warning'}>
          {message}
        </FieldMessage>
      ) : null}
    </label>
  );
}
