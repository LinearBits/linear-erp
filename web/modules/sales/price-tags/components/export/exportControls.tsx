import { useId, type ReactNode } from 'react';
import { LayoutGridIcon } from 'lucide-react';
import type { ResolvedLabel } from '../../lib/types';
import { LabelCanvas } from '../label/LabelCanvas';
import { previewScale } from './exportDialogModel';

export function Segment<T extends string | number>({
  value,
  options,
  onChange,
  label,
  disabled = false,
  title,
}: {
  value: T;
  options: ReadonlyArray<{
    value: T;
    label: string;
    hint?: string | undefined;
    unavailable?: boolean | undefined;
    title?: string | undefined;
  }>;
  onChange(next: T): void;
  label: string;
  disabled?: boolean | undefined;
  title?: string | undefined;
}) {
  return (
    <div className="export-segment" role="group" aria-label={label} title={title}>
      {options.map((option) => (
        <button
          tabIndex={disabled ? -1 : 0}
          key={String(option.value)}
          type="button"
          className={option.value === value ? 'is-active' : undefined}
          aria-pressed={option.value === value}
          aria-disabled={option.unavailable || undefined}
          title={option.title}
          disabled={disabled}
          onClick={() => {
            if (!option.unavailable) onChange(option.value);
          }}
        >
          <span>{option.label}</span>
          {option.hint ? <small>{option.hint}</small> : null}
        </button>
      ))}
    </div>
  );
}

export function SwitchField({
  label,
  hint,
  checked,
  disabled = false,
  title,
  onChange,
}: {
  label: string;
  hint?: string | undefined;
  checked: boolean;
  disabled?: boolean | undefined;
  title?: string | undefined;
  onChange(next: boolean): void;
}) {
  const labelId = useId();
  const hintId = useId();
  const titleId = useId();
  const describedBy = [hint ? hintId : null, title ? titleId : null].filter(Boolean).join(' ');
  return (
    <label className={`export-switch${disabled ? ' is-locked' : ''}`} title={title}>
      <input
        type="checkbox"
        role="switch"
        checked={checked}
        disabled={disabled}
        onChange={(event) => onChange(event.target.checked)}
        aria-labelledby={labelId}
        aria-describedby={describedBy || undefined}
      />
      <span className="switch export-switch__track" aria-hidden="true" />
      <span className="export-switch__text">
        <span id={labelId} className="export-switch__label">
          {label}
        </span>
        {hint ? (
          <span id={hintId} className="export-switch__hint">
            {hint}
          </span>
        ) : null}
        {title ? (
          <span id={titleId} className="lp-sr-only">
            {title}
          </span>
        ) : null}
      </span>
    </label>
  );
}

export function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="export-section">
      <h3 className="export-section__title">{title}</h3>
      {children}
    </section>
  );
}

export function DimensionFrame({
  widthLabel,
  heightLabel,
  children,
}: {
  widthLabel: string;
  heightLabel: string;
  children: ReactNode;
}) {
  return (
    <figure className="export-dims">
      <div className="export-dims__x" aria-hidden="true">
        <span>{widthLabel}</span>
      </div>
      <div className="export-dims__art">{children}</div>
      <div className="export-dims__y" aria-hidden="true">
        <span>{heightLabel}</span>
      </div>
      <figcaption className="export-visually-hidden">
        {widthLabel} wide by {heightLabel} high
      </figcaption>
    </figure>
  );
}

export function FittedLabel({
  resolved,
  width,
  height,
  max = 4,
}: {
  resolved: ResolvedLabel;
  width: number;
  height: number;
  max?: number | undefined;
}) {
  const scale = previewScale(resolved.widthMm, resolved.heightMm, {
    width,
    height,
    max,
  });
  return (
    <LabelCanvas
      resolved={resolved}
      scale={scale}
      showImagePlaceholders={false}
      showCodeErrors={false}
    />
  );
}

export function StageEmpty({ title, body }: { title: string; body: string }) {
  return (
    <div className="export-stage__empty">
      <span className="export-stage__empty-icon" aria-hidden="true">
        <LayoutGridIcon size={20} />
      </span>
      <strong>{title}</strong>
      <span>{body}</span>
    </div>
  );
}
