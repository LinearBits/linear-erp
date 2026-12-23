import { useEffect, useId, useRef, useState } from 'react';
import { CalendarDaysIcon, TypeIcon } from 'lucide-react';
import { formatOfferDate, isIsoDay, parseDateText } from '../../lib/dates';
import { tooltipProps } from '../app/useTooltip';
import type { JSX } from 'react';

export type OfferDateMode = 'date' | 'text' | 'converting';

/**
 * Which input an offer date shows. Free text is never blanked by a date
 * input: it stays in a text box until the user picks a date to replace it.
 */
export function offerDateMode(
  value: string | undefined,
  typing: boolean,
  converting: boolean,
): OfferDateMode {
  const text = value?.trim() ?? '';
  const freeText = text !== '' && !isIsoDay(text);
  if (freeText) return converting ? 'converting' : 'text';
  return typing ? 'text' : 'date';
}

/** The ISO day a "use a date" click commits, or null when the user must pick one. */
export function convertedOfferDate(value: string | undefined, locale?: string): string | null {
  const parsed = parseDateText(value, locale);
  return parsed !== null && parsed !== value ? parsed : null;
}

/**
 * How a picked day prints on tags, as the {validFrom}/{validUntil} tokens
 * write it: Latin text, plus the Arabic form in an Arabic project.
 */
export function offerDatePreview(
  value: string | undefined,
  locale: string,
  today?: Date,
): { latin: string; arabic: string | null } | null {
  if (!isIsoDay(value)) return null;
  let arabicProject = false;
  try {
    arabicProject = new Intl.Locale(locale).language === 'ar';
  } catch {
    arabicProject = false;
  }
  return {
    latin: formatOfferDate(value, locale, { today }),
    arabic: arabicProject ? formatOfferDate(value, locale, { arabic: true, today }) : null,
  };
}

export function OfferDateField({
  label,
  value,
  locale,
  className = 'field',
  describedBy,
  onChange,
}: {
  label: string;
  value: string | undefined;
  /** The project locale, which decides whether 09/10/2026 is 9 Oct or 10 Sep. */
  locale: string;
  className?: string | undefined;
  describedBy?: string | undefined;
  onChange(value: string | undefined): void;
}): JSX.Element {
  const [typing, setTyping] = useState(false);
  const [converting, setConverting] = useState(false);
  const [focusInput, setFocusInput] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const captionId = useId();
  const hintId = useId();
  const mode = offerDateMode(value, typing, converting);
  const freeText = mode !== 'date' && !isIsoDay(value) && Boolean(value?.trim());
  const preview = mode === 'date' ? offerDatePreview(value, locale) : null;

  useEffect(() => {
    if (!focusInput) return;
    input.current?.focus();
    setFocusInput(false);
  }, [focusInput, mode]);

  const pickDate = () => {
    const converted = convertedOfferDate(value, locale);
    setTyping(false);
    if (converted !== null) {
      setConverting(false);
      onChange(converted);
    } else {
      setConverting(freeText);
    }
    setFocusInput(true);
  };

  const typeText = () => {
    setTyping(true);
    setConverting(false);
    setFocusInput(true);
  };

  const described =
    [describedBy, freeText || preview ? hintId : undefined].filter(Boolean).join(' ') || undefined;

  return (
    <div className={className}>
      <span id={captionId}>{label}</span>
      <div className="offer-date">
        {mode === 'text' ? (
          <input
            key="text"
            ref={input}
            type="text"
            dir="auto"
            value={value ?? ''}
            placeholder="e.g. End of the week"
            aria-labelledby={captionId}
            aria-describedby={described}
            onChange={(event) => {
              setTyping(true);
              onChange(event.target.value || undefined);
            }}
          />
        ) : (
          <input
            key="date"
            ref={input}
            type="date"
            value={mode === 'date' ? (value?.trim() ?? '') : ''}
            aria-labelledby={captionId}
            aria-describedby={described}
            onChange={(event) => {
              const next = event.target.value;
              if (mode === 'converting') {
                if (next === '') return;
                setConverting(false);
              }
              onChange(next || undefined);
            }}
          />
        )}
        {mode === 'date' ? (
          <button
            type="button"
            className="offer-date__toggle"
            aria-label={`Type ${label.toLowerCase()} as text`}
            tabIndex={0}
            {...tooltipProps('Type text instead')}
            onClick={typeText}
          >
            <TypeIcon size={14} aria-hidden="true" />
          </button>
        ) : mode === 'text' ? (
          <button
            type="button"
            className="offer-date__toggle"
            aria-label={`Pick ${label.toLowerCase()} from a calendar`}
            tabIndex={0}
            {...tooltipProps('Use a date')}
            onClick={pickDate}
          >
            <CalendarDaysIcon size={14} aria-hidden="true" />
          </button>
        ) : (
          <button
            type="button"
            className="offer-date__toggle"
            aria-label={`Keep ${label.toLowerCase()} as text`}
            tabIndex={0}
            {...tooltipProps('Keep the text')}
            onClick={typeText}
          >
            <TypeIcon size={14} aria-hidden="true" />
          </button>
        )}
      </div>
      {freeText ? (
        <small id={hintId} className="offer-date__hint">
          {mode === 'converting' ? (
            <>
              Pick a date to replace “<bdi>{value?.trim()}</bdi>”.
            </>
          ) : (
            'Prints as typed. Use a date to format it for the project locale.'
          )}
        </small>
      ) : preview ? (
        <small id={hintId} className="offer-date__hint">
          Prints as {preview.latin}
          {preview.arabic ? (
            <>
              {' · '}
              <bdi lang="ar" dir="rtl">
                {preview.arabic}
              </bdi>
            </>
          ) : null}
        </small>
      ) : null}
    </div>
  );
}
