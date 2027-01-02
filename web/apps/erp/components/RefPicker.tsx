import {
  lazy, Suspense, useCallback, useEffect, useEffectEvent,
  useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type Ref, type RefObject,
} from 'react';
import { Loader2Icon, PencilIcon, PlusIcon, XIcon } from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  INPUT_CLS,
  RADIUS_CTRL,
  RADIUS_SHELL,
} from '@linearbits/sdk/ui';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import {
  canQuickCreate,
  entityNoun,
  labelFields,
  pickerFields,
  pickRecordLabel,
  type ErpRecord,
  type ErpRefAutoSelect,
} from '@erp/kit/entity';
import { refSource } from '@erp/kit/refSources';
import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { usePageKeys } from './pageKeys';
import {
  useCreatableEntitySurface,
  useEditableEntitySurface,
  useEntitySearchFields,
} from './registryContext';
import { PICKER_BADGE_TONE_CLS, pickerRowDetails } from './refPickerMeta';
import { useRefAutoDefault } from './useRefAutoDefault';

const LazyInlineCreateSheet = lazy(() =>
  import('./InlineCreateSheet').then((m) => ({ default: m.InlineCreateSheet })),
);
const LazyInlineEditSheet = lazy(() =>
  import('./InlineEditSheet').then((m) => ({ default: m.InlineEditSheet })),
);

const RESULT_COUNT = 8;
const NO_KEYS: Readonly<Record<string, () => void>> = {};
const PANEL_GAP = 4;
const PANEL_MAX_HEIGHT = 256;
/** Below this much room under the field, the results open upward if there is more room above. */
const PANEL_MIN_BELOW = 160;

interface PanelPlacement {
  readonly left: number;
  readonly width: number;
  readonly top: number | null;
  readonly bottom: number | null;
  readonly maxHeight: number;
}

/**
 * Where the results sit for a field at `anchor`: under it, or above it when
 * that has more room. `visibleBottom` is where the visible viewport ends (above
 * an on-screen keyboard); `layoutHeight` is the layout viewport `bottom` measures from.
 */
export function placeResults(
  anchor: DOMRect,
  visibleBottom: number,
  layoutHeight: number = visibleBottom,
): PanelPlacement {
  const below = visibleBottom - anchor.bottom - PANEL_GAP * 2;
  const above = anchor.top - PANEL_GAP * 2;
  const upward = below < PANEL_MIN_BELOW && above > below;
  return {
    left: anchor.left,
    width: anchor.width,
    top: upward ? null : anchor.bottom + PANEL_GAP,
    bottom: upward ? layoutHeight - anchor.top + PANEL_GAP : null,
    maxHeight: Math.max(96, Math.min(PANEL_MAX_HEIGHT, upward ? above : below)),
  };
}

/** Ancestors that clip their content: the field is out of sight once it leaves any of them. */
function clippingAncestors(el: HTMLElement): HTMLElement[] {
  const out: HTMLElement[] = [];
  for (let node = el.parentElement; node && node !== document.body; node = node.parentElement) {
    const style = getComputedStyle(node);
    if (/(auto|scroll|hidden|clip)/.test(`${style.overflowY}${style.overflowX}`)) out.push(node);
  }
  return out;
}

function visibleWithin(
  rect: DOMRect,
  clips: readonly HTMLElement[],
  viewportBottom: number,
): boolean {
  if (rect.bottom <= 0 || rect.top >= viewportBottom) return false;
  return clips.every((clip) => {
    const box = clip.getBoundingClientRect();
    return rect.bottom > box.top && rect.top < box.bottom;
  });
}

const supportsPopover = () =>
  typeof HTMLElement !== 'undefined' && typeof HTMLElement.prototype.showPopover === 'function';

/**
 * Shows `panel` in the top layer, pinned to `anchor`, so no scrolling,
 * sticky, or transformed ancestor clips it. It stays in place in the DOM, so
 * focus traps, `aria-modal` sheets, and click-outside checks still see it.
 * Calls `onAnchorGone` once the field has scrolled out of the viewport.
 */
function useAnchoredPanel(
  open: boolean,
  anchorRef: RefObject<HTMLElement | null>,
  panelRef: RefObject<HTMLElement | null>,
  onAnchorGone: () => void,
): boolean {
  const [popover] = useState(supportsPopover);
  const anchorGone = useEffectEvent(onAnchorGone);

  useLayoutEffect(() => {
    const anchor = anchorRef.current;
    const panel = panelRef.current;
    if (!open || !popover || !anchor || !panel) return undefined;
    let frame = 0;
    const clips = clippingAncestors(anchor);
    const viewport = window.visualViewport;
    const place = () => {
      frame = 0;
      const rect = anchor.getBoundingClientRect();
      const visibleBottom = viewport ? viewport.offsetTop + viewport.height : window.innerHeight;
      if (!visibleWithin(rect, clips, visibleBottom)) {
        anchorGone();
        return;
      }
      const at = placeResults(rect, visibleBottom, window.innerHeight);
      Object.assign(panel.style, {
        position: 'fixed',
        margin: '0',
        left: `${at.left}px`,
        right: 'auto',
        width: `${at.width}px`,
        top: at.top === null ? 'auto' : `${at.top}px`,
        bottom: at.bottom === null ? 'auto' : `${at.bottom}px`,
        maxHeight: `${at.maxHeight}px`,
      });
    };
    const schedule = () => {
      if (!frame) frame = window.requestAnimationFrame(place);
    };
    place();
    try {
      panel.showPopover();
    } catch {
      // Already showing, or detached mid-render: the next open shows it.
    }
    window.addEventListener('scroll', schedule, true);
    window.addEventListener('resize', schedule);
    viewport?.addEventListener('resize', schedule);
    viewport?.addEventListener('scroll', schedule);
    const resizes = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(schedule);
    resizes?.observe(anchor);
    return () => {
      if (frame) window.cancelAnimationFrame(frame);
      window.removeEventListener('scroll', schedule, true);
      window.removeEventListener('resize', schedule);
      viewport?.removeEventListener('resize', schedule);
      viewport?.removeEventListener('scroll', schedule);
      resizes?.disconnect();
      try {
        panel.hidePopover();
      } catch {
        // Removed from the DOM first, which already hid it.
      }
    };
  }, [open, popover, anchorRef, panelRef]);

  return popover;
}

/**
 * Picks a record of `entity` by name (a customer, an employee, a warehouse)
 * and yields its id: the form field a reference needs instead of a raw UUID.
 * An `entity` registered as a ref source (`@erp/kit/refSources`) is searched
 * and labelled through that source instead of the entity API.
 * `required` makes the browser refuse an empty value and drops the clear
 * button; `aria-required` (a surrounding `Field required` passes it) only
 * tells assistive tech, keeping the clear button for a form that checks itself.
 */
export function RefPicker({
  entity,
  filter,
  value,
  onChange,
  name,
  label,
  required = false,
  allowCreate = true,
  allowEdit = true,
  autoSelect,
  onAutoSelect,
  placeholder,
  slashFocus = false,
  inputRef: outerRef,
  'aria-describedby': describedBy,
  'aria-invalid': invalid,
  'aria-required': ariaRequired,
}: {
  readonly entity: string;
  /** Only records matching these fields are offered. */
  readonly filter?: Readonly<Record<string, string | number | boolean>> | undefined;
  readonly value: string;
  readonly onChange: (id: string) => void;
  readonly name: string;
  /** The field's label; names the combobox (the surrounding label also holds the options). */
  readonly label?: string | undefined;
  readonly required?: boolean;
  /** Offers "+ New <entity>" inside the dropdown when the viewer may create one. */
  readonly allowCreate?: boolean | undefined;
  /** Offers a compact inline SVG edit button on each dropdown row when the viewer may edit it. */
  readonly allowEdit?: boolean | undefined;
  /** Auto-selects the company's default or sole active record when empty on a create form. */
  readonly autoSelect?: ErpRefAutoSelect | undefined;
  /** Called instead of `onChange` when the picker fills itself in, which is not an edit. */
  readonly onAutoSelect?: ((id: string) => void) | undefined;
  readonly placeholder?: string | undefined;
  /** `/` jumps to this picker from anywhere on the page (the page's main finder). */
  readonly slashFocus?: boolean | undefined;
  readonly inputRef?: Ref<HTMLInputElement> | undefined;
  /** The field's hint or error (a surrounding `Field` passes it). */
  readonly 'aria-describedby'?: string | undefined;
  readonly 'aria-invalid'?: boolean | undefined;
  /** Marks the field required for assistive tech only (a surrounding `Field required` passes it). */
  readonly 'aria-required'?: boolean | 'true' | 'false' | undefined;
}) {
  const accessibleName = label ?? entityNoun(entity);
  const currency = useErpCurrency();
  const { markUserCleared } = useRefAutoDefault({
    entity,
    filter,
    value,
    autoSelect,
    onChange: onAutoSelect ?? onChange,
  });
  const inputId = useId();
  const listId = useId();
  const statusId = useId();
  const [open, setOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [createSeed, setCreateSeed] = useState('');
  const [text, setText] = useState('');
  const [query, setQuery] = useState('');
  const [active, setActive] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const inTopLayer = useAnchoredPanel(open, inputRef, panelRef, () => setOpen(false));
  usePageKeys(slashFocus ? { '/': () => inputRef.current?.focus() } : NO_KEYS);
  const setInputRef = useCallback(
    (node: HTMLInputElement | null) => {
      inputRef.current = node;
      if (typeof outerRef === 'function') outerRef(node);
      else if (outerRef) outerRef.current = node;
    },
    [outerRef],
  );

  useEffect(() => {
    if (!open) return;
    document.getElementById(`${listId}-${active}`)?.scrollIntoView?.({ block: 'nearest' });
  }, [open, active, listId]);

  useEffect(() => {
    const timer = window.setTimeout(() => setQuery(text.trim()), 200);
    return () => window.clearTimeout(timer);
  }, [text]);

  const runtime = useAppRuntime();
  const filterKey = filter ? JSON.stringify(filter) : '';
  const source = refSource(entity, runtime);
  const searchFields = useEntitySearchFields(entity);
  const creatableEntity = useCreatableEntitySurface(allowCreate && !source ? entity : undefined);
  const creatable =
    creatableEntity && canQuickCreate(creatableEntity.surface, filter) ? creatableEntity : null;
  const editable = useEditableEntitySurface(allowEdit && !source ? entity : undefined);
  const results = useErpResource(
    open ? `entity:${entity}:pick:${filterKey}:${query}` : null,
    async (signal) =>
      source
        ? { items: await source.search(query, RESULT_COUNT, signal) }
        : listEntities(entity, {
            q: query,
            size: RESULT_COUNT,
            countMode: 'pending',
            fields: pickerFields(entity),
            ...(searchFields
              ? { searchFields: [...new Set([...searchFields, ...(labelFields(entity) ?? [])])] }
              : {}),
            ...(filter ? { filter } : {}),
            signal,
          }),
  );
  const selected = useErpResource(
    value ? `entity:${entity}:label:${value}` : null,
    async (signal) => {
      const [record] = await (source
        ? source.byIds([value], signal)
        : fetchEntitiesById(entity, [value], signal, labelFields(entity)));
      return record ? pickRecordLabel(record) : value;
    },
  );
  const options: readonly ErpRecord[] = results.data?.items ?? [];
  // The results answer the text typed, not a query still waiting on the debounce.
  const current = text.trim() === query;
  const settled = current && results.data !== undefined;
  const pendingEnter = useRef(false);

  const blurTimer = useRef<number | null>(null);
  const cancelBlur = () => {
    window.clearTimeout(blurTimer.current ?? undefined);
    blurTimer.current = null;
  };
  useEffect(() => cancelBlur, []);

  const choose = (record: ErpRecord | undefined) => {
    cancelBlur();
    if (!record || typeof record.id !== 'string') return;
    onChange(record.id);
    setText('');
    setOpen(false);
  };

  // Enter pressed before the results caught up picks the first fresh match.
  const choosePending = useEffectEvent(() => {
    pendingEnter.current = false;
    choose(options[0]);
  });
  useEffect(() => {
    if (!open || results.error) pendingEnter.current = false;
  }, [open, results.error]);
  useEffect(() => {
    pendingEnter.current = false;
  }, [text]);
  useEffect(() => {
    if (pendingEnter.current && settled && open) choosePending();
  }, [settled, open]);

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      setOpen(true);
      setActive((i) => Math.min(i + 1, Math.max(options.length - 1, 0)));
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      setActive((i) => Math.max(i - 1, 0));
    } else if (event.key === 'Enter' && open) {
      event.preventDefault();
      if (settled) choose(options[active]);
      else {
        pendingEnter.current = true;
        setQuery(text.trim());
      }
    } else if (event.key === 'Escape' && open) {
      event.stopPropagation();
      setOpen(false);
    }
  };

  const shown = open ? text : value ? (selected.data ?? (selected.error ? value : 'Loading…')) : '';
  const status =
    results.loading && options.length === 0
      ? 'Searching…'
      : options.length === 0
        ? (results.error ?? 'No matches')
        : '';

  return (
    <div className="relative">
      <input type="hidden" name={name} value={value} />
      <input
        id={inputId}
        ref={setInputRef}
        role="combobox"
        aria-keyshortcuts={slashFocus ? '/' : undefined}
        autoComplete="off"
        aria-label={accessibleName}
        aria-expanded={open}
        aria-controls={listId}
        aria-describedby={
          [describedBy, open && status ? statusId : null].filter(Boolean).join(' ') || undefined
        }
        aria-invalid={invalid || undefined}
        aria-required={required || ariaRequired === true || ariaRequired === 'true' || undefined}
        aria-autocomplete="list"
        aria-activedescendant={
          open && current && options[active] ? `${listId}-${active}` : undefined
        }
        required={required && !value}
        className={cn(
          INPUT_CLS,
          'border-border-control bg-field hover:border-border-control-hover',
          value && !open && 'pe-9',
        )}
        value={shown}
        placeholder={placeholder ?? `Search ${entityNoun(entity)}`}
        onFocus={() => {
          cancelBlur();
          pendingEnter.current = false;
          setText('');
          setActive(0);
          setOpen(true);
        }}
        onBlur={(e) => {
          if (!panelRef.current?.contains(e.relatedTarget as Node | null))
            blurTimer.current = window.setTimeout(() => setOpen(false), 120);
        }}
        onChange={(e) => {
          pendingEnter.current = false;
          setText(e.target.value);
          setActive(0);
          setOpen(true);
        }}
        onKeyDown={onKeyDown}
      />
      {value && !open && !required && (
        <button
          tabIndex={0}
          type="button"
          aria-label={`Clear ${accessibleName.toLowerCase()}`}
          className={cn(
            'absolute end-1.5 top-1/2 grid size-6 -translate-y-1/2 place-items-center text-ink3 hover:bg-surface-200 hover:text-ink',
            RADIUS_CTRL,
            focusRing,
          )}
          onClick={() => {
            markUserCleared();
            onChange('');
            inputRef.current?.focus();
          }}
        >
          <XIcon aria-hidden="true" className="size-3.5" />
        </button>
      )}
      {open && (
        <div
          ref={panelRef}
          popover={inTopLayer ? 'manual' : undefined}
          className={cn(
            'min-w-[min(19rem,calc(100vw-1rem))] overflow-y-auto border border-border-overlay bg-overlay px-0 py-1 text-ink shadow-theme-lg',
            !inTopLayer && 'absolute z-10 mt-1 max-h-64 w-full',
            RADIUS_SHELL,
          )}
        >
          {status && (
            <p
              id={statusId}
              role="status"
              className={cn(chromeText.xs, 'flex items-center gap-2 px-3 py-2 text-ink3')}
            >
              {results.loading && (
                <Loader2Icon
                  aria-hidden="true"
                  className="size-3.5 animate-spin motion-reduce:animate-none"
                />
              )}
              {status}
            </p>
          )}
          <ul id={listId} role="listbox" aria-label={`${accessibleName} results`} className="m-0 list-none p-0">
            {options.map((record, index) => {
              const rowLabel = pickRecordLabel(record);
              const { subtitle, badges } = pickerRowDetails(entity, record, currency);
              const recordId = typeof record.id === 'string' ? record.id : '';
              return (
                <li
                  key={String(record.id)}
                  id={`${listId}-${index}`}
                  role="option"
                  aria-selected={record.id === value}
                  className={cn(
                    chromeText.sm,
                    'group/opt flex cursor-pointer items-center justify-between gap-2.5 px-3 py-2 transition-colors',
                    index === active ? 'bg-surface-200 text-ink' : 'text-ink2 hover:bg-surface-200',
                  )}
                  onMouseDown={(e) => e.preventDefault()}
                  onMouseEnter={() => setActive(index)}
                  onClick={() => choose(record)}
                >
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-medium text-ink">
                      <bdi dir="auto">{rowLabel}</bdi>
                    </span>
                    {subtitle && (
                      <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                        <bdi dir="auto">{subtitle}</bdi>
                      </span>
                    )}
                  </span>
                  {(badges.length > 0 || (editable && recordId)) && (
                    <span className="ms-auto flex shrink-0 items-center gap-1.5">
                      {badges.map((badge, bi) => (
                        <span
                          key={`${badge.text}-${bi}`}
                          className={cn(
                            'inline-flex items-center rounded-full border px-2 py-0.5 text-[12px] leading-tight whitespace-nowrap tabular-nums shadow-2xs',
                            PICKER_BADGE_TONE_CLS[badge.tone],
                          )}
                        >
                          {badge.text}
                        </span>
                      ))}
                      {editable && recordId && (
                        <button
                          type="button"
                          tabIndex={-1}
                          title={`Edit ${rowLabel}`}
                          aria-label={`Edit ${rowLabel}`}
                          onMouseDown={(e) => {
                            e.preventDefault();
                            e.stopPropagation();
                          }}
                          onClick={(e) => {
                            e.preventDefault();
                            e.stopPropagation();
                            setOpen(false);
                            setEditingId(recordId);
                          }}
                          className={cn(
                            focusRing,
                            'grid size-6 shrink-0 place-items-center rounded border border-transparent text-ink3 transition-colors hover:border-edge hover:bg-panel hover:text-ink',
                          )}
                        >
                          <PencilIcon aria-hidden="true" className="size-3.5" />
                        </button>
                      )}
                    </span>
                  )}
                </li>
              );
            })}
          </ul>
          {creatable && (
            <div className="mt-1 border-t border-border-muted px-1 pt-1">
              <button
                tabIndex={0}
                type="button"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  setCreateSeed(text.trim());
                  setOpen(false);
                  setCreating(true);
                }}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'flex w-full items-center gap-1.5 rounded px-2 py-1.5 text-start font-medium text-[var(--eh-ink)] hover:bg-[var(--eh-soft)]',
                )}
              >
                <PlusIcon aria-hidden="true" className="size-3.5 shrink-0" />
                <span className="truncate">
                  {text.trim() ? `Create “${text.trim()}”` : `New ${entityNoun(entity)}`}
                </span>
              </button>
            </div>
          )}
        </div>
      )}
      {creating && creatable && (
        <Suspense fallback={<span role="status" className="sr-only">Loading form…</span>}>
          <LazyInlineCreateSheet
            open={creating}
            surface={creatable.surface}
            initialQuery={createSeed}
            baseFilter={filter}
            onClose={() => { setCreating(false); inputRef.current?.focus(); }}
            onCreated={(record) => {
              if (typeof record.id === 'string') onChange(record.id);
              setText(''); setCreating(false); inputRef.current?.focus();
            }}
          />
        </Suspense>
      )}
      {editingId && editable && (
        <Suspense fallback={<span role="status" className="sr-only">Loading editor…</span>}>
          <LazyInlineEditSheet
            open
            surface={editable.surface}
            recordId={editingId}
            onClose={() => { setEditingId(null); inputRef.current?.focus(); }}
            onUpdated={() => { results.reload(); selected.reload(); }}
          />
        </Suspense>
      )}
    </div>
  );
}
