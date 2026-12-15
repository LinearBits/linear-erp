import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from 'react';
import { ArrowRight, Clock, Lock, Pin, PinOff, Search, X } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, SpotIllustration } from '@linearbits/sdk/ui';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { updateErpPrefs, useErpPrefsSlice, withAppPinToggled } from '@erp/hooks/useErpPrefs';
import {
  currentLauncherAppId,
  groupLauncherApps,
  pickLauncherApps,
  searchLauncherApps,
  type LauncherApp,
  type LauncherLock,
  type LockedLauncherApp,
} from './launcherApps';

import '@erp/styles/erp.css';

const TILE = '[data-launcher-tile]';
const ARROWS = ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'];
const MENU_RECENTS = 4;
const PAGE_RECENTS = 6;

const LOCK_COPY: Readonly<Record<LauncherLock, { heading: string; why: string; cta: string }>> = {
  workspace: {
    heading: 'With a company workspace',
    why: 'needs a company workspace',
    cta: 'View workspaces',
  },
  disabled: {
    heading: 'Not enabled in this workspace',
    why: 'is not enabled in this workspace',
    cta: 'Check availability in Settings',
  },
};

export function isPlainLeftClick(event: {
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
}): boolean {
  return event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey;
}

/** The tile an arrow key lands on: the nearest one in the next row, or the neighbour in this one. */
function tileInDirection(tiles: HTMLElement[], from: HTMLElement, key: string): HTMLElement | null {
  const index = tiles.indexOf(from);
  if (index < 0) return null;
  const rtl = getComputedStyle(from).direction === 'rtl';
  if (key === 'Home') return tiles[0] ?? null;
  if (key === 'End') return tiles.at(-1) ?? null;
  if (key === 'ArrowLeft' || key === 'ArrowRight') {
    const forward = (key === 'ArrowRight') !== rtl;
    return tiles[index + (forward ? 1 : -1)] ?? null;
  }
  const origin = from.getBoundingClientRect();
  const down = key === 'ArrowDown';
  let best: HTMLElement | null = null;
  let bestRow = Infinity;
  let bestOffset = Infinity;
  for (const tile of tiles) {
    const rect = tile.getBoundingClientRect();
    const row = down ? rect.top - origin.top : origin.top - rect.top;
    if (row < 1) continue;
    const offset = Math.abs(rect.left - origin.left);
    if (row < bestRow - 1 || (Math.abs(row - bestRow) <= 1 && offset < bestOffset)) {
      best = tile;
      bestRow = row;
      bestOffset = offset;
    }
  }
  return best;
}

function Tile({
  tileKey,
  app,
  href,
  hint,
  current,
  pinned,
  tabStop,
  onOpen,
  onFocusTile,
  onTogglePin,
}: {
  readonly tileKey: string;
  readonly app: LauncherApp;
  readonly href: string;
  readonly hint?: string | undefined;
  readonly current: boolean;
  readonly pinned: boolean;
  readonly tabStop: boolean;
  readonly onOpen: (href: string) => void;
  readonly onFocusTile: (tileKey: string) => void;
  readonly onTogglePin: (appId: string) => void;
}) {
  const Icon = app.icon;
  const PinIcon = pinned ? PinOff : Pin;
  return (
    <li data-erp-hue={app.hue} className="erp-launcher__cell">
      <a
        href={href}
        data-launcher-tile={tileKey}
        data-app-id={app.id}
        tabIndex={tabStop ? 0 : -1}
        title={app.description}
        aria-current={current ? 'page' : undefined}
        aria-keyshortcuts="P"
        onFocus={() => onFocusTile(tileKey)}
        onClick={(event) => {
          if (!isPlainLeftClick(event)) return;
          event.preventDefault();
          onOpen(href);
        }}
        className={cn(focusRing, 'erp-launcher__tile')}
      >
        <span aria-hidden="true" className="erp-chip erp-chip--solid erp-launcher__icon">
          <Icon className="erp-launcher__glyph" />
        </span>
        <span className="erp-launcher__label">{app.title}</span>
        {hint && <span className="erp-launcher__hint">{hint}</span>}
      </a>
      <button
        type="button"
        tabIndex={-1}
        aria-pressed={pinned}
        aria-label={pinned ? `Unpin ${app.title}` : `Pin ${app.title}`}
        title={pinned ? 'Unpin (P)' : 'Pin to the top (P)'}
        onClick={() => onTogglePin(app.id)}
        className={cn(focusRing, 'erp-launcher__pin')}
      >
        <PinIcon aria-hidden="true" className="size-3" />
      </button>
    </li>
  );
}

function LockedTile({
  tileKey,
  app,
  why,
  href,
  tabStop,
  onOpen,
  onFocusTile,
}: {
  readonly tileKey: string;
  readonly app: LockedLauncherApp;
  readonly why: string;
  readonly href: string | null;
  readonly tabStop: boolean;
  readonly onOpen: (href: string) => void;
  readonly onFocusTile: (tileKey: string) => void;
}) {
  const Icon = app.icon;
  const body = (
    <>
      <span aria-hidden="true" className="erp-chip erp-launcher__icon">
        <Icon className="erp-launcher__glyph" />
        <span className="erp-launcher__lock">
          <Lock className="size-2.5" />
        </span>
      </span>
      <span className="erp-launcher__label">{app.title}</span>
    </>
  );
  return (
    <li data-erp-hue={app.hue} className="erp-launcher__cell">
      {href ? (
        <a
          href={href}
          data-launcher-tile={tileKey}
          tabIndex={tabStop ? 0 : -1}
          title={app.description}
          aria-label={`${app.title} ${why}`}
          onFocus={() => onFocusTile(tileKey)}
          onClick={(event) => {
            if (!isPlainLeftClick(event)) return;
            event.preventDefault();
            onOpen(href);
          }}
          className={cn(focusRing, 'erp-launcher__tile erp-launcher__tile--locked')}
        >
          {body}
        </a>
      ) : (
        <div
          title={app.description}
          aria-label={`${app.title} ${why}`}
          className="erp-launcher__tile erp-launcher__tile--locked"
        >
          {body}
        </div>
      )}
    </li>
  );
}

/** Apps the viewer cannot open yet, drawn under the grid with the way to get them. */
export interface LauncherLockedApps {
  readonly reason: LauncherLock;
  readonly apps: readonly LockedLauncherApp[];
  /** Where the viewer unlocks them; null when only someone else can. */
  readonly href: string | null;
}

/**
 * The app launcher: every app the viewer can open as an icon tile, with the
 * ones they pinned and opened lately on top, the rest by category, and a
 * search box. The Apps page and the header dropdown both draw it.
 *
 * The tiles are one Tab stop: arrow keys move between them, `P` pins the
 * focused one, and Enter in the search box opens the first match.
 */
export function AppLauncherGrid({
  apps,
  variant = 'page',
  onOpen,
  searchRef,
  locked,
  footer,
}: {
  readonly apps: readonly LauncherApp[];
  readonly variant?: 'page' | 'menu';
  readonly onOpen: (href: string) => void;
  readonly searchRef?: RefObject<HTMLInputElement | null> | undefined;
  readonly locked?: LauncherLockedApps | null | undefined;
  readonly footer?: ReactNode;
}) {
  const [query, setQuery] = useState('');
  const [selectedCategory, setSelectedCategory] = useState<string>('all');
  const [roving, setRoving] = useState('');
  const pathname = useAppPathname();
  const pinnedIds = useErpPrefsSlice((prefs) => prefs.pinnedApps);
  const recentIds = useErpPrefsSlice((prefs) => prefs.recentApps);
  const gridRef = useRef<HTMLDivElement>(null);
  const localSearchRef = useRef<HTMLInputElement>(null);
  const inputRef = searchRef ?? localSearchRef;
  const refocus = useRef(false);
  const headingId = useId();

  const currentId = currentLauncherAppId(apps, pathname);
  const pinnedSet = new Set(pinnedIds);
  const needle = query.trim();
  const matches = needle ? searchLauncherApps(apps, needle) : [];
  const lockedMatches =
    needle && locked
      ? locked.apps.filter((app) =>
          `${app.title} ${app.category}`.toLowerCase().includes(needle.toLowerCase()),
        )
      : (locked?.apps ?? []);
  const pinned = needle ? [] : pickLauncherApps(apps, pinnedIds);
  const recent = needle
    ? []
    : pickLauncherApps(apps, recentIds)
        .filter((app) => !pinnedSet.has(app.id) && app.id !== currentId)
        .slice(0, variant === 'menu' ? MENU_RECENTS : PAGE_RECENTS);
  const groups = needle ? [] : groupLauncherApps(apps);
  const activeCategory =
    selectedCategory === 'all' || groups.some((group) => group.category === selectedCategory)
      ? selectedCategory
      : 'all';
  const visibleGroups =
    activeCategory === 'all'
      ? groups
      : groups.filter((group) => group.category === activeCategory);
  const resultSummary = !needle
    ? ''
    : matches.length + lockedMatches.length === 0
      ? `No app matches “${needle}”.`
      : `${matches.length} available${lockedMatches.length ? ` · ${lockedMatches.length} locked` : ''}`;

  // Render order of every tile, so exactly one of them is the grid's Tab stop.
  const tileKeys = needle
    ? matches.map((match) => `match:${match.app.id}`)
    : [
        ...pinned.map((app) => `pinned:${app.id}`),
        ...recent.map((app) => `recent:${app.id}`),
        ...groups.flatMap((group) => group.apps.map((app) => `all:${app.id}`)),
      ];
  if (locked?.href) tileKeys.push(...lockedMatches.map((app) => `locked:${app.id}`));
  const tabStop = tileKeys.includes(roving) ? roving : (tileKeys[0] ?? '');

  const tiles = () => Array.from(gridRef.current?.querySelectorAll<HTMLElement>(TILE) ?? []);
  const togglePin = (appId: string) => updateErpPrefs((prefs) => withAppPinToggled(prefs, appId));

  // Unpinning the focused tile removes it: focus returns to the grid, not the page body.
  useLayoutEffect(() => {
    if (!refocus.current) return;
    refocus.current = false;
    const grid = gridRef.current;
    if (!grid || grid.contains(document.activeElement)) return;
    grid.querySelector<HTMLElement>(`${TILE}[tabindex="0"]`)?.focus();
  });

  const onGridKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    const from = (event.target as HTMLElement).closest<HTMLElement>(TILE);
    if (!from) return;
    if (event.key.toLowerCase() === 'p' && from.dataset['appId']) {
      event.preventDefault();
      refocus.current = true;
      togglePin(from.dataset['appId']);
      return;
    }
    if (!ARROWS.includes(event.key)) return;
    const next = tileInDirection(tiles(), from, event.key);
    if (next) {
      event.preventDefault();
      next.focus();
    } else if (event.key === 'ArrowUp' && inputRef.current) {
      event.preventDefault();
      inputRef.current.focus();
    }
  };

  const tile = (section: string, app: LauncherApp, href = app.href, hint?: string) => {
    const tileKey = `${section}:${app.id}`;
    return (
      <Tile
        key={tileKey}
        tileKey={tileKey}
        app={app}
        href={href}
        hint={hint}
        current={app.id === currentId}
        pinned={pinnedSet.has(app.id)}
        tabStop={tileKey === tabStop}
        onOpen={onOpen}
        onFocusTile={setRoving}
        onTogglePin={togglePin}
      />
    );
  };

  const section = (
    key: string,
    heading: ReactNode,
    sectionApps: readonly LauncherApp[],
    hue?: string,
  ) =>
    sectionApps.length > 0 && (
      <section key={key} aria-labelledby={`${headingId}-${key}`}>
        <h2
          id={`${headingId}-${key}`}
          data-erp-hue={hue}
          className={cn(
            chromeText.xs,
            'erp-launcher__heading',
            !hue && 'erp-launcher__heading--plain',
          )}
        >
          {heading}
        </h2>
        <ul className="erp-launcher__grid">{sectionApps.map((app) => tile(key, app))}</ul>
      </section>
    );

  const lock = locked ? LOCK_COPY[locked.reason] : null;

  return (
    <div className="erp-launcher" data-variant={variant}>
      <div className="erp-launcher__search relative block">
        <label htmlFor={`${headingId}-search`} className="sr-only">
          Search apps
        </label>
        <Search
          aria-hidden="true"
          className="pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-ink3"
        />
        <input
          id={`${headingId}-search`}
          ref={inputRef}
          type="search"
          value={query}
          placeholder="Search apps"
          autoComplete="off"
          spellCheck={false}
          onChange={(event) => setQuery(event.target.value)}
          onKeyDown={(event) => {
            if (event.nativeEvent.isComposing) return;
            if (event.key === 'ArrowDown') {
              event.preventDefault();
              tiles()[0]?.focus();
            } else if (event.key === 'Enter' && matches[0]) {
              event.preventDefault();
              onOpen(matches[0].href);
            } else if (event.key === 'Escape' && query) {
              event.preventDefault();
              event.stopPropagation();
              setQuery('');
            }
          }}
          className={cn(
            INPUT_CLS,
            'w-full ps-8 pe-10 [&::-webkit-search-cancel-button]:appearance-none',
          )}
        />
        {query && (
          <button
            type="button"
            aria-label="Clear app search"
            onClick={() => {
              setQuery('');
              inputRef.current?.focus();
            }}
            className={cn(
              focusRing,
              'absolute end-0.5 top-1/2 grid size-9 -translate-y-1/2 place-items-center rounded text-ink3 hover:bg-panel2 hover:text-ink',
            )}
          >
            <X aria-hidden="true" className="size-4" />
          </button>
        )}
      </div>
      {!needle && groups.length > 1 && (
        <div
          role="group"
          aria-label="Filter apps by suite"
          className="flex shrink-0 items-center gap-1 overflow-x-auto px-2 pb-1"
        >
          <button
            type="button"
            aria-pressed={activeCategory === 'all'}
            onClick={() => setSelectedCategory('all')}
            className={cn(
              chromeText.xs,
              focusRing,
              'shrink-0 rounded-full border px-2 py-0.5 font-medium transition-colors pointer-coarse:min-h-11 pointer-coarse:px-3',
              activeCategory === 'all'
                ? 'border-[var(--eh-line,var(--accent))] bg-panel text-ink shadow-xs'
                : 'border-edge/70 bg-panel2/50 text-ink3 hover:text-ink',
            )}
          >
            All ({apps.length})
          </button>
          {groups.map((group) => (
            <button
              key={group.category}
              type="button"
              aria-pressed={activeCategory === group.category}
              onClick={() => setSelectedCategory(group.category)}
              className={cn(
                chromeText.xs,
                focusRing,
                'shrink-0 rounded-full border px-2 py-0.5 font-medium transition-colors pointer-coarse:min-h-11 pointer-coarse:px-3',
                activeCategory === group.category
                  ? 'border-[var(--eh-line,var(--accent))] bg-panel text-ink shadow-xs'
                  : 'border-edge/70 bg-panel2/50 text-ink3 hover:text-ink',
              )}
            >
              {group.category}
            </button>
          ))}
        </div>
      )}
      <p
        role="status"
        className={cn(
          chromeText.xs,
          'wrap-anywhere px-2 text-ink3 tabular-nums',
          !needle && 'sr-only',
        )}
      >
        {resultSummary}
      </p>
      <div ref={gridRef} className="erp-launcher__body" onKeyDown={onGridKeyDown}>
        {needle ? (
          <>
            {matches.length > 0 ? (
              <ul className="erp-launcher__grid" aria-label="Matching apps">
                {matches.map((match) => tile('match', match.app, match.href, match.hint))}
              </ul>
            ) : lockedMatches.length === 0 ? (
              <div className="flex flex-col items-center py-5 text-center">
                <SpotIllustration name="empty-search" size="sm" className="mb-1" />
                <p className={cn(chromeText.xs, 'text-ink3')}>Try another app name or category.</p>
              </div>
            ) : null}
          </>
        ) : (
          <>
            {activeCategory === 'all' &&
              section(
                'pinned',
                <>
                  <Pin aria-hidden="true" className="size-3" />
                  Pinned
                </>,
                pinned,
              )}
            {activeCategory === 'all' &&
              section(
                'recent',
                <>
                  <Clock aria-hidden="true" className="size-3" />
                  Recent
                </>,
                recent,
              )}
            {visibleGroups.map((group) => (
              <section key={group.category} aria-labelledby={`${headingId}-${group.category}`}>
                <h2
                  id={`${headingId}-${group.category}`}
                  data-erp-hue={group.apps[0]?.hue}
                  className={cn(chromeText.xs, 'erp-launcher__heading')}
                >
                  <span aria-hidden="true" className="erp-rail__cat-dot size-1.5 rounded-full" />
                  {group.category}
                </h2>
                <ul className="erp-launcher__grid">{group.apps.map((app) => tile('all', app))}</ul>
              </section>
            ))}
          </>
        )}
        {locked && lock && lockedMatches.length > 0 && (
          <section aria-labelledby={`${headingId}-locked`} className="erp-launcher__locked">
            <div className="erp-launcher__locked-head">
              <h2
                id={`${headingId}-locked`}
                className={cn(chromeText.xs, 'erp-launcher__heading erp-launcher__heading--plain')}
              >
                <Lock aria-hidden="true" className="size-3" />
                {lock.heading}
                <span className="font-normal normal-case">· {lockedMatches.length}</span>
              </h2>
              {locked.href ? (
                <a
                  href={locked.href}
                  onClick={(event) => {
                    if (!isPlainLeftClick(event)) return;
                    event.preventDefault();
                    onOpen(locked.href as string);
                  }}
                  className={cn(chromeText.sm, focusRing, 'erp-launcher__unlock')}
                >
                  {lock.cta}
                  <ArrowRight aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
                </a>
              ) : (
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  A workspace owner can turn these on.
                </p>
              )}
            </div>
            <ul className="erp-launcher__grid">
              {lockedMatches.map((app) => (
                <LockedTile
                  key={app.id}
                  tileKey={`locked:${app.id}`}
                  app={app}
                  why={lock.why}
                  href={locked.href}
                  tabStop={`locked:${app.id}` === tabStop}
                  onOpen={onOpen}
                  onFocusTile={setRoving}
                />
              ))}
            </ul>
          </section>
        )}
      </div>
      {footer}
    </div>
  );
}
