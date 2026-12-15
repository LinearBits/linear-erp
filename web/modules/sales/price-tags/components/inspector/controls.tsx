import {
  createContext,
  useContext,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from 'react';
import type {
  CSSProperties,
  KeyboardEvent as ReactKeyboardEvent,
  PointerEvent as ReactPointerEvent,
  ReactNode,
  Ref,
} from 'react';
import { AlertCircle, Check, ChevronRight } from 'lucide-react';
import { useProjectStore } from '../../store/projectStore';
import { readJson, STORAGE_PREFIX, subscribeKey, writeJson } from '../../lib/storage';
import { tooltipProps } from '../app/useTooltip';
import {
  DEFAULT_FIELD_STEP,
  clampNumber,
  draftCommit,
  fieldDecimals,
  formatNumber,
  isBadHexDraft,
  isSectionOpen,
  markToneOn,
  normalizeHex,
  normalizeRecentColors,
  normalizeSectionState,
  offsetBySteps,
  parseHex,
  pushRecentColor,
  quickSwatches,
  resolveDraft,
  SCRUB_THRESHOLD_PX,
  scrubValue,
  setSectionOpen,
  stepMultiplier,
} from './inspectorMath';
import type { ShownNumber, Swatch } from './inspectorMath';
import type { JSX } from 'react';

const SECTIONS_KEY = `${STORAGE_PREFIX}.inspector-sections:v1`;
const RECENT_COLORS_KEY = `${STORAGE_PREFIX}.recent-colors:v1`;

function storedValue<T>(key: string, normalize: (raw: unknown) => T) {
  let cache: { value: T; json: string } | null = null;
  const listeners = new Set<() => void>();
  const load = () => {
    const value = readJson(key, normalize);
    const json = JSON.stringify(value);
    if (!cache || cache.json !== json) cache = { value, json };
  };
  return {
    get(): T {
      if (!cache) load();
      return (cache as { value: T }).value;
    },
    set(value: T): void {
      cache = { value, json: JSON.stringify(value) };
      writeJson(key, value);
      for (const listener of listeners) listener();
    },
    subscribe(listener: () => void): () => void {
      listeners.add(listener);
      const off = subscribeKey(key, () => {
        load();
        listener();
      });
      return () => {
        listeners.delete(listener);
        off();
      };
    },
  };
}

const sectionStore = storedValue(SECTIONS_KEY, normalizeSectionState);
const subscribeSections = (listener: () => void) => sectionStore.subscribe(listener);
const getSections = () => sectionStore.get();

const recentStore = storedValue(RECENT_COLORS_KEY, normalizeRecentColors);
const subscribeRecent = (listener: () => void) => recentStore.subscribe(listener);
const getRecent = () => recentStore.get();

export function useSectionOpen(id: string, defaultOpen = true): [boolean, (open: boolean) => void] {
  const state = useSyncExternalStore(subscribeSections, getSections, getSections);
  const open = isSectionOpen(state, id, defaultOpen);
  const setOpen = (next: boolean) =>
    sectionStore.set(setSectionOpen(getSections(), id, next, defaultOpen));
  return [open, setOpen];
}

export function openSection(id: string, defaultOpen = true): void {
  sectionStore.set(setSectionOpen(getSections(), id, true, defaultOpen));
}

function useRecentColors(): readonly string[] {
  return useSyncExternalStore(subscribeRecent, getRecent, getRecent);
}

function rememberColor(color: string): void {
  const current = getRecent();
  const next = pushRecentColor(current, color);
  if (next !== current) recentStore.set([...next]);
}

const SectionsReadOnly = createContext(false);

/**
 * Turns the controls inside every section below it read-only, as for a locked
 * element; the section headers still expand and collapse.
 */
export const ReadOnlySections = SectionsReadOnly.Provider;

interface InspectorSectionProps {
  id: string;
  title: string;
  defaultOpen?: boolean | undefined;
  /** Shown beside the title while the section is collapsed. */
  summary?: string | undefined;
  actions?: ReactNode | undefined;
  children: ReactNode;
}

export function InspectorSection({
  id,
  title,
  defaultOpen = true,
  summary,
  actions,
  children,
}: InspectorSectionProps): JSX.Element {
  const [open, setOpen] = useSectionOpen(id, defaultOpen);
  const readOnly = useContext(SectionsReadOnly);
  const bodyId = useId();
  return (
    <section className={`inspector-section${open ? ' is-open' : ''}`}>
      <div className="inspector-section__head">
        <h3 className="inspector-section__heading">
          <button
            type="button"
            className="inspector-section__toggle"
            aria-expanded={open}
            aria-controls={bodyId}
            onClick={() => setOpen(!open)}
          >
            <ChevronRight size={14} className="inspector-section__chevron" aria-hidden="true" />
            <span className="inspector-section__title">{title}</span>
            {!open && summary ? (
              <span className="inspector-section__summary">{summary}</span>
            ) : null}
          </button>
        </h3>
        {actions && open ? (
          <fieldset className="inspector-section__actions" role="none" disabled={readOnly}>
            {actions}
          </fieldset>
        ) : null}
      </div>
      <div id={bodyId} className="inspector-section__body" hidden={!open}>
        <fieldset className="inspector-section__fields" role="none" disabled={readOnly}>
          {children}
        </fieldset>
      </div>
    </section>
  );
}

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

interface ScrubState {
  pointerId: number;
  startX: number;
  start: number;
  last: number;
  moved: boolean;
  multiplier: number;
  historyKey: string | null;
  keepAlive: number | null;
}

const KEEP_ALIVE_MS = 400;

function stopScrubChrome(state: ScrubState): void {
  if (state.keepAlive !== null) window.clearInterval(state.keepAlive);
  state.keepAlive = null;
  document.documentElement.classList.remove('is-scrubbing');
}

interface NumberFieldProps {
  label: string;
  value: number;
  onCommit(next: number): void;
  step?: number | undefined;
  min?: number | undefined;
  max?: number | undefined;
  /** Suffix drawn inside the field, e.g. "mm". */
  unit?: string | undefined;
  /** Draw the label (or icon) as a prefix inside the field. */
  inline?: boolean | undefined;
  icon?: ReactNode | undefined;
  /** Accessible name when the visible label is terse. */
  ariaLabel?: string | undefined;
  /**
   * Live scrubs and arrow-key nudges commit on every step, relying on the
   * store's commit-key coalescing for a single undo entry. Set false for
   * handlers that open a history entry per call: a scrub then commits once on
   * release, and arrow nudges only change the text until Enter or blur.
   */
  liveScrub?: boolean | undefined;
  disabled?: boolean | undefined;
  /**
   * The selection holds different values: the field reads "Mixed" until a
   * value is typed, scrubbed or nudged, and any such value is committed.
   */
  mixed?: boolean | undefined;
}

export function NumberField({
  label,
  value,
  onCommit,
  step = DEFAULT_FIELD_STEP,
  min,
  max,
  unit,
  inline,
  icon,
  ariaLabel,
  liveScrub = true,
  disabled,
  mixed = false,
}: NumberFieldProps): JSX.Element {
  const decimals = fieldDecimals(step, unit);
  const [text, setText] = useState(() => (mixed ? '' : formatNumber(value, decimals)));
  const [focused, setFocused] = useState(false);
  const [scrubbing, setScrubbing] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const scrub = useRef<ScrubState | null>(null);
  const shown = useRef<ShownNumber>({ text, value });
  const skipBlurCommit = useRef(false);
  const onCommitRef = useRef(onCommit);
  onCommitRef.current = onCommit;
  const valueRef = useRef(value);
  valueRef.current = value;
  const mixedRef = useRef(mixed);
  mixedRef.current = mixed;

  const show = (next: number) => {
    const nextText = formatNumber(next, decimals);
    shown.current = { text: nextText, value: next };
    setText(nextText);
  };

  const showCurrent = () => {
    if (!mixedRef.current) {
      show(valueRef.current);
      return;
    }
    shown.current = { text: '', value: valueRef.current };
    setText('');
  };

  useEffect(() => {
    if (focused || scrubbing) return;
    const synced = mixed ? '' : formatNumber(value, decimals);
    shown.current = { text: synced, value };
    setText(synced);
  }, [value, decimals, focused, scrubbing, mixed]);

  useEffect(
    () => () => {
      if (scrub.current) stopScrubChrome(scrub.current);
    },
    [],
  );

  const apply = (next: number) => {
    const clamped = clampNumber(next, min, max);
    show(clamped);
    if (clamped !== valueRef.current || mixedRef.current) onCommitRef.current(clamped);
  };

  const commitText = () => {
    const next = draftCommit(text, shown.current, valueRef.current, mixedRef.current);
    if (next === null) showCurrent();
    else apply(next);
  };

  const blurWithoutCommit = (input: HTMLInputElement) => {
    skipBlurCommit.current = true;
    input.blur();
    skipBlurCommit.current = false;
  };

  const onKeyDown = (event: ReactKeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      commitText();
      blurWithoutCommit(event.currentTarget);
      return;
    }
    if (event.key === 'Escape') {
      event.stopPropagation();
      showCurrent();
      blurWithoutCommit(event.currentTarget);
      return;
    }
    if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
      event.preventDefault();
      const base = resolveDraft(text, shown.current) ?? valueRef.current;
      const next = offsetBySteps(base, event.key === 'ArrowUp' ? 1 : -1, {
        step,
        min,
        max,
        fast: event.shiftKey,
        fine: event.altKey,
      });
      if (liveScrub) apply(next);
      else show(next);
    }
  };

  const onScrubStart = (event: ReactPointerEvent<HTMLElement>) => {
    // A disabled fieldset around the field (a locked element) blocks scrubs too.
    if (disabled || event.button !== 0 || inputRef.current?.matches(':disabled')) return;
    event.preventDefault();
    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {
      // Synthetic or stale pointers cannot be captured; the scrub still works.
    }
    scrub.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      start: valueRef.current,
      last: valueRef.current,
      moved: false,
      multiplier: stepMultiplier({
        fast: event.shiftKey,
        fine: event.altKey,
      }),
      historyKey: null,
      keepAlive: null,
    };
  };

  const onScrubMove = (event: ReactPointerEvent<HTMLElement>) => {
    const state = scrub.current;
    if (!state || state.pointerId !== event.pointerId) return;
    const modifiers = { fast: event.shiftKey, fine: event.altKey };
    const multiplier = stepMultiplier(modifiers);
    if (multiplier !== state.multiplier) {
      state.start = state.last;
      state.startX = event.clientX;
      state.multiplier = multiplier;
    }
    const delta = event.clientX - state.startX;
    if (!state.moved) {
      if (Math.abs(delta) < SCRUB_THRESHOLD_PX) return;
      state.moved = true;
      setScrubbing(true);
      document.documentElement.classList.add('is-scrubbing');
      if (liveScrub) {
        state.keepAlive = window.setInterval(() => {
          const store = useProjectStore.getState();
          if (state.historyKey && store.lastCommitKey === state.historyKey)
            store.commit(state.historyKey);
        }, KEEP_ALIVE_MS);
      }
    }
    const next = scrubValue(state.start, delta, {
      step,
      min,
      max,
      ...modifiers,
    });
    if (next === state.last) return;
    state.last = next;
    show(next);
    if (liveScrub) {
      onCommitRef.current(next);
      if (state.historyKey === null) state.historyKey = useProjectStore.getState().lastCommitKey;
    }
  };

  const onScrubEnd = (event: ReactPointerEvent<HTMLElement>) => {
    const state = scrub.current;
    if (!state || state.pointerId !== event.pointerId) return;
    scrub.current = null;
    try {
      event.currentTarget.releasePointerCapture(event.pointerId);
    } catch {
      // Already released.
    }
    stopScrubChrome(state);
    setScrubbing(false);
    if (!state.moved) {
      inputRef.current?.focus();
      inputRef.current?.select();
      return;
    }
    if (!liveScrub && (state.last !== valueRef.current || mixedRef.current))
      onCommitRef.current(state.last);
  };

  const scrubHandlers = disabled
    ? {}
    : {
        onPointerDown: onScrubStart,
        onPointerMove: onScrubMove,
        onPointerUp: onScrubEnd,
        onPointerCancel: onScrubEnd,
        title: 'Drag to adjust · Shift ×10 · Alt ÷10',
      };

  const name = ariaLabel ?? (unit && !inline ? `${label} (${unit})` : label);
  const classes = ['field', 'num-field'];
  if (inline) classes.push('num-field--inline');
  if (scrubbing) classes.push('is-scrubbing');
  if (disabled) classes.push('is-disabled');
  if (mixed) classes.push('is-mixed');

  return (
    <div className={classes.join(' ')}>
      {!inline ? (
        <span className="num-field__label" {...scrubHandlers}>
          {label}
        </span>
      ) : null}
      <div className="num-field__box">
        {inline ? (
          <span className="num-field__prefix" aria-hidden="true" {...scrubHandlers}>
            {icon ?? label}
          </span>
        ) : null}
        <input
          ref={inputRef}
          type="text"
          inputMode="decimal"
          role="spinbutton"
          aria-label={name}
          aria-valuenow={mixed ? undefined : value}
          aria-valuetext={mixed ? 'Mixed' : undefined}
          aria-valuemin={min}
          aria-valuemax={max}
          autoComplete="off"
          spellCheck={false}
          disabled={disabled}
          value={text}
          placeholder={mixed ? 'Mixed' : undefined}
          onFocus={(event) => {
            setFocused(true);
            event.currentTarget.select();
          }}
          onBlur={() => {
            setFocused(false);
            if (!skipBlurCommit.current) commitText();
          }}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={onKeyDown}
        />
        {unit ? (
          <span className="num-field__unit" aria-hidden="true">
            {unit}
          </span>
        ) : null}
      </div>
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

function SwatchButton({
  swatch,
  active,
  onPick,
}: {
  swatch: Swatch;
  active: boolean;
  onPick(color: string): void;
}): JSX.Element {
  const hex = swatch.color.toUpperCase();
  return (
    <button
      type="button"
      className={`swatch swatch--${markToneOn(swatch.color)}${active ? ' is-active' : ''}`}
      style={{ background: swatch.color }}
      aria-label={`${swatch.label} ${hex}`}
      aria-pressed={active}
      {...tooltipProps(`${swatch.label} · ${hex}`)}
      onClick={() => onPick(swatch.color)}
    >
      {active ? <Check size={11} strokeWidth={3} aria-hidden="true" /> : null}
    </button>
  );
}

interface ColorFieldProps {
  label: string;
  value: string;
  onChange(next: string): void;
  /** Brand and recent quick swatches under the field. */
  swatches?: boolean | undefined;
  /** The selection holds different colours: a hatched well and "Mixed". */
  mixed?: boolean | undefined;
}

export function ColorField({
  label,
  value,
  onChange,
  swatches = true,
  mixed = false,
}: ColorFieldProps): JSX.Element {
  const hex = normalizeHex(value);
  const brandColors = useProjectStore((state) => state.settings.brandColors);
  const recent = useRecentColors();
  const quick = useMemo(() => quickSwatches(brandColors, recent), [brandColors, recent]);
  const pickerRef = useRef<HTMLInputElement>(null);
  const shownHex = mixed ? '' : hex.slice(1).toUpperCase();
  const [draft, setDraft] = useState(shownHex);
  const [focused, setFocused] = useState(false);
  // Enter on a draft that is not a colour keeps focus and says so.
  const [rejected, setRejected] = useState(false);
  const labelId = useId();
  const errorId = useId();
  const invalid = focused && (rejected || isBadHexDraft(draft));

  useEffect(() => {
    if (!focused) setDraft(shownHex);
  }, [shownHex, focused]);

  useEffect(() => {
    const input = pickerRef.current;
    if (!input) return undefined;
    const onCommitted = () => rememberColor(input.value);
    input.addEventListener('change', onCommitted);
    return () => input.removeEventListener('change', onCommitted);
  }, []);

  const commitDraft = () => {
    const parsed = parseHex(draft);
    if (!parsed) {
      setDraft(shownHex);
      return;
    }
    setDraft(parsed.slice(1).toUpperCase());
    if (parsed !== hex || mixed) {
      onChange(parsed);
      rememberColor(parsed);
    }
  };

  const showSwatches = swatches && quick.brand.length + quick.recent.length > 0;

  return (
    <div className="field color-field" role="group" aria-labelledby={labelId}>
      <span id={labelId}>{label}</span>
      <div className="color-field__row">
        <span className={`color-field__well${mixed ? ' is-mixed' : ''}`}>
          <input
            ref={pickerRef}
            type="color"
            value={hex}
            aria-label={`${label}${mixed ? ' (mixed)' : ''}: open colour picker`}
            {...tooltipProps('Open colour picker')}
            onChange={(event) => onChange(event.target.value)}
          />
        </span>
        <span className={`color-field__hex${invalid ? ' is-invalid' : ''}`}>
          <span className="color-field__hash" aria-hidden="true">
            #
          </span>
          <input
            type="text"
            value={draft}
            maxLength={7}
            spellCheck={false}
            autoComplete="off"
            placeholder={mixed ? 'Mixed' : undefined}
            aria-label={`${label} hex value`}
            aria-invalid={invalid || undefined}
            aria-describedby={invalid ? errorId : undefined}
            onFocus={(event) => {
              setFocused(true);
              event.currentTarget.select();
            }}
            onBlur={() => {
              setFocused(false);
              setRejected(false);
              commitDraft();
            }}
            onChange={(event) => {
              setDraft(event.target.value);
              setRejected(false);
            }}
            onKeyDown={(event) => {
              if (event.key === 'Enter') {
                if (draft.trim() !== '' && !parseHex(draft)) setRejected(true);
                else event.currentTarget.blur();
              }
              if (event.key === 'Escape') {
                event.stopPropagation();
                setRejected(false);
                setDraft(shownHex);
              }
            }}
          />
        </span>
      </div>
      {invalid ? (
        <small id={errorId} className="color-field__error" role="alert">
          <AlertCircle size={11} aria-hidden="true" />
          Use 3 or 6 hex digits, such as 0B57D0.
        </small>
      ) : null}
      {showSwatches ? (
        <div className="color-field__swatches">
          {quick.brand.map((swatch) => (
            <SwatchButton
              key={`brand-${swatch.color}`}
              swatch={swatch}
              active={!mixed && swatch.color === hex}
              onPick={onChange}
            />
          ))}
          {quick.brand.length > 0 && quick.recent.length > 0 ? (
            <span className="color-field__divider" aria-hidden="true" />
          ) : null}
          {quick.recent.map((swatch) => (
            <SwatchButton
              key={`recent-${swatch.color}`}
              swatch={swatch}
              active={!mixed && swatch.color === hex}
              onPick={onChange}
            />
          ))}
        </div>
      ) : null}
    </div>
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
