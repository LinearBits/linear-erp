import { useEffect, useRef, useState } from 'react';
import type {
  JSX,
  KeyboardEvent as ReactKeyboardEvent,
  PointerEvent as ReactPointerEvent,
  ReactNode,
} from 'react';
import { useProjectStore } from '../../store/projectStore';
import {
  DEFAULT_FIELD_STEP,
  clampNumber,
  draftCommit,
  fieldDecimals,
  formatNumber,
  offsetBySteps,
  resolveDraft,
  SCRUB_THRESHOLD_PX,
  scrubValue,
  stepMultiplier,
} from './inspectorMath';
import type { ShownNumber } from './inspectorMath';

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
