import { useId, useMemo, useState, type KeyboardEvent, type ReactNode } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { CornerDownLeftIcon, SearchIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { useModulesOn } from '../lib/data';
import { buildSettingsIndex, visibleSettings, type SettingsEntry } from '../lib/settingsIndex';
import { matchRanges, searchSettings, settingHref } from '../lib/settingsSearch';

const INDEX = buildSettingsIndex();

/** The settings this viewer can open: their apps and their role decide. */
export function useVisibleSettings(): SettingsEntry[] {
  const can = useErpCan();
  const has = useModulesOn();
  const { apps, canOpen } = useErpConfiguration();
  return useMemo(() => {
    const settings = visibleSettings(INDEX, has, can).filter(
      (entry) => !canOpen || canOpen(entry.to),
    );
    const indexedPaths = new Set(settings.map((entry) => entry.to));
    for (const app of apps) {
      const page = `${app.title} configuration`;
      if (!indexedPaths.has(app.href) && canOpen?.(app.href) !== false) {
        settings.push({
          id: `app.${app.id}`,
          label: page,
          section: page,
          page,
          to: app.href,
          needs: [],
          focusable: false,
        });
        indexedPaths.add(app.href);
      }
      for (const link of [...app.settings, ...app.records]) {
        if (indexedPaths.has(link.href) || canOpen?.(link.href) === false) continue;
        indexedPaths.add(link.href);
        settings.push({
          id: `app.${app.id}.${link.href}`,
          label: link.title,
          section: 'Setup',
          page,
          to: link.href,
          hint: link.description,
          needs: [],
          focusable: false,
        });
      }
    }
    return settings;
  }, [apps, canOpen, has, can]);
}

export interface SettingsFinder {
  readonly results: readonly SettingsEntry[];
  readonly active: number;
  readonly setActive: (index: number) => void;
  readonly listId: string;
  readonly optionId: (index: number) => string;
  /** For the search input: ↑/↓ move, Enter opens, Escape clears. */
  readonly onKeyDown: (event: KeyboardEvent<HTMLInputElement>) => void;
  /** Props that make the input a combobox over the results. */
  readonly inputProps: {
    readonly role: 'combobox';
    readonly 'aria-expanded': boolean;
    readonly 'aria-controls': string | undefined;
    readonly 'aria-activedescendant': string | undefined;
    readonly 'aria-autocomplete': 'list';
  };
}

/** Keyboard-first search over the settings index, driven from one input. */
function useSettingsFinder(
  entries: readonly SettingsEntry[],
  query: string,
  onClear: () => void,
  limit?: number,
): SettingsFinder {
  const navigate = useNavigate();
  const listId = useId();
  const results = useMemo(() => searchSettings(entries, query), [entries, query]);
  // The cursor belongs to the query it was moved for; a new query starts at the top.
  const [cursor, setCursor] = useState({ query, index: 0 });
  const setActive = (index: number) => setCursor({ query, index });
  const optionId = (index: number) => `${listId}-opt-${index}`;
  const has = query.trim() !== '' && results.length > 0;
  const count = limit ? Math.min(limit, results.length) : results.length;
  const active = cursor.query === query && cursor.index < count ? cursor.index : 0;

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.nativeEvent.isComposing) return;
    if (event.key === 'Escape') {
      if (query) {
        event.preventDefault();
        onClear();
      }
      return;
    }
    if (!has) return;
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const step = event.key === 'ArrowDown' ? 1 : -1;
      const next = (active + step + count) % count;
      setActive(next);
      document.getElementById(optionId(next))?.scrollIntoView({ block: 'nearest' });
    } else if (event.key === 'Enter') {
      event.preventDefault();
      const target = results[Math.min(active, count - 1)];
      if (target) void navigate(settingHref(target));
    }
  };

  return {
    results,
    active,
    setActive,
    listId,
    optionId,
    onKeyDown,
    inputProps: {
      role: 'combobox',
      'aria-expanded': has,
      'aria-controls': has ? listId : undefined,
      'aria-activedescendant': has ? optionId(active) : undefined,
      'aria-autocomplete': 'list',
    },
  };
}

interface SettingsSearch {
  readonly query: string;
  readonly setQuery: (next: string) => void;
  /** Empties the search (a no-matches block's Clear; the kit puts focus back in the field). */
  readonly clear: () => void;
  readonly finder: SettingsFinder;
}

/**
 * The settings search a page drives from `?q=` (so a search is a link; the
 * URL follows once typing rests): the finder over `entries`, and Escape
 * clears it.
 */
export function useSettingsSearch(
  entries: readonly SettingsEntry[],
  limit?: number,
): SettingsSearch {
  const [query, setQuery] = useQueryText('q');
  const clear = () => setQuery('');
  const finder = useSettingsFinder(entries, query, clear, limit);
  return { query, setQuery, clear, finder };
}

/** The search input for a `useSettingsSearch`: a combobox over the finder's results; `/` jumps to it. */
export function SettingsSearchField({
  search,
  label,
  placeholder,
  large = false,
  autoFocus = false,
  className,
}: {
  readonly search: SettingsSearch;
  readonly label: string;
  readonly placeholder: string;
  /** The page's main control (the settings index) rather than a toolbar field. */
  readonly large?: boolean | undefined;
  readonly autoFocus?: boolean | undefined;
  readonly className?: string | undefined;
}) {
  const { query, setQuery, finder } = search;
  return (
    <SearchField
      {...finder.inputProps}
      value={query}
      onChange={setQuery}
      label={label}
      placeholder={placeholder}
      size={large ? 'lg' : 'md'}
      slashFocus
      autoFocus={autoFocus}
      onKeyDown={finder.onKeyDown}
      className={cn('w-full', className)}
    />
  );
}

/** `text` with the words of `query` marked. */
function Highlight({ text, query }: { readonly text: string; readonly query: string }) {
  const ranges = matchRanges(text, query);
  if (ranges.length === 0) return <>{text}</>;
  const parts: ReactNode[] = [];
  let at = 0;
  ranges.forEach(([start, end], i) => {
    if (start > at) parts.push(text.slice(at, start));
    parts.push(
      <mark
        key={i}
        className="rounded-sm bg-[var(--eh-soft-2,var(--eh-soft))] text-[var(--eh-ink)]"
      >
        {text.slice(start, end)}
      </mark>,
    );
    at = end;
  });
  if (at < text.length) parts.push(text.slice(at));
  return <>{parts}</>;
}

/** The finder's results: setting, where it lives, and its hint. */
export function SettingsResults({
  finder,
  query,
  limit,
  footer,
}: {
  readonly finder: SettingsFinder;
  readonly query: string;
  readonly limit?: number | undefined;
  readonly footer?: ReactNode;
}) {
  const shown = limit ? finder.results.slice(0, limit) : finder.results;
  if (shown.length === 0) return null;
  return (
    <div className="flex flex-col gap-1">
      <ul
        id={finder.listId}
        role="listbox"
        aria-label="Matching settings"
        className="flex flex-col divide-y divide-edge overflow-hidden rounded-[var(--radius)] border border-edge bg-panel"
      >
        {shown.map((entry, index) => {
          const active = index === finder.active;
          const where =
            entry.section === entry.label ? entry.page : `${entry.page} › ${entry.section}`;
          return (
            <li
              key={entry.id}
              id={finder.optionId(index)}
              role="option"
              aria-selected={active}
              onMouseEnter={() => finder.setActive(index)}
            >
              <Link
                to={settingHref(entry)}
                tabIndex={-1}
                className={cn(
                  focusRing,
                  'flex min-h-9 min-w-0 items-center gap-3 px-3 py-1.5',
                  active ? 'bg-[var(--eh-soft)]' : 'hover:bg-panel2',
                )}
              >
                <SearchIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                    <Highlight text={entry.label} query={query} />
                  </span>
                  <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                    {where}
                    {entry.hint ? ` · ${entry.hint}` : ''}
                  </span>
                </span>
                {active && (
                  <span
                    aria-hidden="true"
                    className={cn(
                      chromeText.xs,
                      'flex shrink-0 items-center gap-1 text-[var(--eh-ink)]',
                    )}
                  >
                    Open <CornerDownLeftIcon className="size-3" />
                  </span>
                )}
              </Link>
            </li>
          );
        })}
      </ul>
      {footer}
    </div>
  );
}
