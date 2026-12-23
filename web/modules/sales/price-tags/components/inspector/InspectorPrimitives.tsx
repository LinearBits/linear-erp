import { useEffect, useId, useRef, useState } from 'react';
import type { CSSProperties, JSX, ReactNode, Ref } from 'react';
import { tooltipProps } from '../app/useTooltip';
import { clampNumber, fieldDecimals, formatNumber } from './inspectorMath';

interface InspectorHeaderProps {
  icon: ReactNode;
  name: string;
  placeholder: string;
  nameLabel: string;
  onRename?: ((next: string) => void) | undefined;
  meta?: ReactNode | undefined;
  /** The meta line in full, for a meta that is not plain text. */
  metaTitle?: string | undefined;
  actions?: ReactNode | undefined;
}

export function InspectorHeader({
  icon,
  name,
  placeholder,
  nameLabel,
  onRename,
  meta,
  metaTitle = typeof meta === 'string' ? meta : undefined,
  actions,
}: InspectorHeaderProps): JSX.Element {
  return (
    <header className="inspector-header">
      <span className="inspector-header__icon" aria-hidden="true">
        {icon}
      </span>
      <div className="inspector-header__text">
        {onRename ? (
          <InlineNameInput
            value={name}
            placeholder={placeholder}
            ariaLabel={nameLabel}
            onCommit={onRename}
          />
        ) : (
          <h2 className="inspector-header__title" title={name || undefined}>
            {name || placeholder}
          </h2>
        )}
        {meta ? (
          // The line clips in a narrow panel; the title keeps it readable.
          <p className="inspector-header__meta" title={metaTitle || undefined}>
            {meta}
          </p>
        ) : null}
      </div>
      {actions ? <div className="inspector-header__actions">{actions}</div> : null}
    </header>
  );
}

interface InlineNameInputProps {
  value: string;
  placeholder: string;
  ariaLabel: string;
  onCommit(next: string): void;
  /** Called after the input blurs, whether the edit was kept or cancelled. */
  onDone?: (() => void) | undefined;
  autoFocus?: boolean | undefined;
  className?: string | undefined;
}

export function InlineNameInput({
  value,
  placeholder,
  ariaLabel,
  onCommit,
  onDone,
  autoFocus,
  className,
}: InlineNameInputProps): JSX.Element {
  const [draft, setDraft] = useState(value);
  const [focused, setFocused] = useState(false);
  const skipCommit = useRef(false);

  useEffect(() => {
    if (!focused) setDraft(value);
  }, [value, focused]);

  return (
    <input
      type="text"
      className={className ?? 'inspector-name'}
      dir="auto"
      value={draft}
      autoFocus={autoFocus}
      placeholder={placeholder}
      aria-label={ariaLabel}
      title={ariaLabel}
      spellCheck={false}
      onFocus={(event) => {
        setFocused(true);
        event.currentTarget.select();
      }}
      onBlur={() => {
        setFocused(false);
        if (skipCommit.current) {
          skipCommit.current = false;
          setDraft(value);
        } else {
          const next = draft.trim();
          if (next !== value.trim()) onCommit(next);
        }
        onDone?.();
      }}
      onChange={(event) => setDraft(event.target.value)}
      onKeyDown={(event) => {
        if (event.key === 'Enter') event.currentTarget.blur();
        if (event.key === 'Escape') {
          event.stopPropagation();
          skipCommit.current = true;
          event.currentTarget.blur();
        }
      }}
    />
  );
}

interface InspectorEmptyProps {
  icon: ReactNode;
  title: string;
  children?: ReactNode | undefined;
  action?: ReactNode | undefined;
}

export function InspectorEmpty({
  icon,
  title,
  children,
  action,
}: InspectorEmptyProps): JSX.Element {
  return (
    <div className="inspector-empty" role="status">
      <span className="inspector-empty__icon" aria-hidden="true">
        {icon}
      </span>
      <p className="inspector-empty__title">{title}</p>
      {children ? <p className="inspector-empty__body">{children}</p> : null}
      {action ? <div className="inspector-empty__action">{action}</div> : null}
    </div>
  );
}

interface TextFieldProps {
  label: string;
  value: string;
  onCommit(next: string): void;
  placeholder?: string | undefined;
}

export function TextField({ label, value, onCommit, placeholder }: TextFieldProps): JSX.Element {
  const [text, setText] = useState(value);
  const [focused, setFocused] = useState(false);
  const skipCommit = useRef(false);

  useEffect(() => {
    if (!focused) setText(value);
  }, [value, focused]);

  const commit = () => {
    if (text !== value) onCommit(text);
  };

  return (
    <label className="field">
      <span>{label}</span>
      <input
        type="text"
        value={text}
        placeholder={placeholder}
        onFocus={() => setFocused(true)}
        onBlur={() => {
          setFocused(false);
          if (skipCommit.current) {
            skipCommit.current = false;
            setText(value);
          } else {
            commit();
          }
        }}
        onChange={(event) => setText(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter') event.currentTarget.blur();
          if (event.key === 'Escape') {
            event.stopPropagation();
            skipCommit.current = true;
            event.currentTarget.blur();
          }
        }}
      />
    </label>
  );
}

interface ToggleRowProps {
  label: string;
  checked: boolean;
  onChange(next: boolean): void;
  hint?: string | undefined;
  /** The setting has no effect right now, e.g. hidden cents. */
  disabled?: boolean | undefined;
}

export function ToggleRow({
  label,
  checked,
  onChange,
  hint,
  disabled,
}: ToggleRowProps): JSX.Element {
  const labelId = useId();
  const hintId = useId();
  return (
    <label className={`toggle-row${disabled ? ' is-disabled' : ''}`}>
      <span className="toggle-row__text">
        <span id={labelId} className="toggle-row__label">
          {label}
        </span>
        {hint ? (
          <span id={hintId} className="toggle-row__hint">
            {hint}
          </span>
        ) : null}
      </span>
      <input
        type="checkbox"
        role="switch"
        className="toggle-row__input"
        checked={checked}
        disabled={disabled}
        onChange={(event) => onChange(event.target.checked)}
        aria-labelledby={labelId}
        aria-describedby={hint ? hintId : undefined}
      />
      <span className="switch" aria-hidden="true" />
    </label>
  );
}

interface SliderRowProps {
  label: string;
  value: number;
  min: number;
  max: number;
  step: number;
  onChange(next: number): void;
  format?: ((value: number) => string) | undefined;
  /** A short line under the slider, e.g. why it is off. */
  hint?: string | undefined;
  disabled?: boolean | undefined;
}

export function SliderRow({
  label,
  value,
  min,
  max,
  step,
  onChange,
  format,
  hint,
  disabled,
}: SliderRowProps): JSX.Element {
  const hintId = useId();
  const readout = format ? format(value) : formatNumber(value, fieldDecimals(step));
  const fill = max === min ? 0 : ((value - min) / (max - min)) * 100;
  return (
    <label className={`slider-row${disabled ? ' is-disabled' : ''}`}>
      <span className="slider-row__label">{label}</span>
      <input
        type="range"
        min={min}
        max={max}
        step={step}
        value={value}
        disabled={disabled}
        aria-valuetext={readout}
        aria-describedby={hint ? hintId : undefined}
        style={{ '--pt-fill': `${clampNumber(fill, 0, 100)}%` } as CSSProperties}
        onChange={(event) => {
          const next = Number(event.target.value);
          if (Number.isFinite(next)) onChange(next);
        }}
      />
      <span className="slider-row__value" aria-hidden="true">
        {readout}
      </span>
      {hint ? (
        <span id={hintId} className="slider-row__hint">
          {hint}
        </span>
      ) : null}
    </label>
  );
}

interface SegmentedOption<T extends string> {
  value: T;
  label?: string | undefined;
  icon?: ReactNode | undefined;
  title?: string | undefined;
  /** The label's language when it differs from the interface's. */
  lang?: string | undefined;
}

interface SegmentedProps<T extends string> {
  options: ReadonlyArray<SegmentedOption<T>>;
  /** Null when the selection mixes values: no option is pressed. */
  value: T | null;
  onChange(next: T): void;
  ariaLabel?: string | undefined;
  /** The choice has no effect right now, e.g. no currency is shown. */
  disabled?: boolean | undefined;
}

export function Segmented<T extends string>({
  options,
  value,
  onChange,
  ariaLabel,
  disabled,
}: SegmentedProps<T>): JSX.Element {
  return (
    <div
      className={`segmented${disabled ? ' is-disabled' : ''}`}
      role="group"
      aria-label={ariaLabel}
    >
      {options.map((option) => {
        const name = option.title ?? option.label;
        return (
          <button
            key={option.value}
            type="button"
            className={option.value === value ? 'is-active' : undefined}
            // A clipped text label keeps the native tooltip that reveals it.
            tabIndex={disabled ? -1 : 0}
            {...(option.icon && name ? tooltipProps(name) : { title: name })}
            aria-label={option.icon ? name : undefined}
            aria-pressed={option.value === value}
            disabled={disabled}
            onClick={() => onChange(option.value)}
            lang={option.lang}
          >
            {option.icon ?? option.label}
          </button>
        );
      })}
    </div>
  );
}

interface IconButtonProps {
  /** The accessible name, and the tooltip unless `tooltip` is set. */
  title: string;
  /**
   * What hovering shows when it differs from the name, e.g. "Unlock" on a
   * pressed Lock toggle, whose name stays constant while aria-pressed flips.
   */
  tooltip?: string | undefined;
  onClick(): void;
  active?: boolean | undefined;
  /** A toggle that is on for only part of the selection. */
  mixed?: boolean | undefined;
  disabled?: boolean | undefined;
  danger?: boolean | undefined;
  /** Borderless, for headers and joined groups. */
  ghost?: boolean | undefined;
  /** Combo like "mod+d", shown in the tooltip. */
  shortcut?: string | undefined;
  /** For roving focus inside composite widgets such as a grid. */
  tabIndex?: number | undefined;
  /** For handing focus to the button, e.g. when a control beside it goes. */
  buttonRef?: Ref<HTMLButtonElement> | undefined;
  children: ReactNode;
}

export function IconButton({
  title,
  tooltip = title,
  onClick,
  active,
  mixed,
  disabled,
  danger,
  ghost,
  shortcut,
  tabIndex,
  buttonRef,
  children,
}: IconButtonProps): JSX.Element {
  const classes = ['icon-btn'];
  if (active) classes.push('is-active');
  if (mixed) classes.push('is-mixed');
  if (danger) classes.push('icon-btn--danger');
  if (ghost) classes.push('icon-btn--ghost');
  return (
    <button
      ref={buttonRef}
      type="button"
      className={classes.join(' ')}
      {...tooltipProps(tooltip, shortcut)}
      aria-label={title}
      aria-pressed={mixed ? 'mixed' : active}
      disabled={disabled}
      tabIndex={tabIndex}
      onClick={onClick}
    >
      {children}
    </button>
  );
}
