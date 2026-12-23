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
import type { JSX, ReactNode } from 'react';
import { AlertCircleIcon, CheckIcon, ChevronRightIcon } from 'lucide-react';
import { useProjectStore } from '../../store/projectStore';
import { readJson, STORAGE_PREFIX, subscribeKey, writeJson } from '../../lib/storage';
import { tooltipProps } from '../app/useTooltip';
import {
  isBadHexDraft,
  isSectionOpen,
  markToneOn,
  normalizeHex,
  normalizeRecentColors,
  normalizeSectionState,
  parseHex,
  pushRecentColor,
  quickSwatches,
  setSectionOpen,
} from './inspectorMath';
import type { Swatch } from './inspectorMath';
import { NumberField } from './InspectorNumberField';
import {
  IconButton,
  InlineNameInput,
  InspectorEmpty,
  InspectorHeader,
  Segmented,
  SliderRow,
  TextField,
  ToggleRow,
} from './InspectorPrimitives';

export {
  IconButton,
  InlineNameInput,
  InspectorEmpty,
  InspectorHeader,
  NumberField,
  Segmented,
  SliderRow,
  TextField,
  ToggleRow,
};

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
            tabIndex={0}
            type="button"
            className="inspector-section__toggle"
            aria-expanded={open}
            aria-controls={bodyId}
            onClick={() => setOpen(!open)}
          >
            <ChevronRightIcon size={14} className="inspector-section__chevron" aria-hidden="true" />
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
      tabIndex={0}
      {...tooltipProps(`${swatch.label} · ${hex}`)}
      onClick={() => onPick(swatch.color)}
    >
      {active ? <CheckIcon size={11} strokeWidth={3} aria-hidden="true" /> : null}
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
          <AlertCircleIcon size={11} aria-hidden="true" />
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
