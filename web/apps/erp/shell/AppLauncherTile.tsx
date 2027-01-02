import { ArrowUpRightIcon, LockIcon, PinIcon as Pin, PinOffIcon } from 'lucide-react';
import { AppCardIcon } from '../components/AppCardArt';
import { cn, focusRing } from '@linearbits/sdk/ui';
import type { LauncherApp, LockedLauncherApp } from './launcherApps';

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
export function tileInDirection(
  tiles: HTMLElement[],
  from: HTMLElement,
  key: string,
): HTMLElement | null {
  if (!tiles.includes(from)) return null;
  const rtl = getComputedStyle(from).direction === 'rtl';
  // Dense placement can bring a later category forward. Ignore the small hover lift.
  const isPage = from.closest('.erp-launcher[data-variant="page"]') !== null;
  const rowTolerance = isPage ? 4 : 1;
  if (isPage && key !== 'ArrowUp' && key !== 'ArrowDown') {
    tiles = tiles
      .map((tile) => ({ tile, rect: tile.getBoundingClientRect() }))
      .sort((a, b) => {
        const row = a.rect.top - b.rect.top;
        if (Math.abs(row) >= rowTolerance) return row;
        return rtl ? b.rect.left - a.rect.left : a.rect.left - b.rect.left;
      })
      .map(({ tile }) => tile);
  }
  const index = tiles.indexOf(from);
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
    if (row < rowTolerance) continue;
    const offset = Math.abs(rect.left - origin.left);
    if (
      row < bestRow - rowTolerance ||
      (Math.abs(row - bestRow) <= rowTolerance && offset < bestOffset)
    ) {
      best = tile;
      bestRow = row;
      bestOffset = offset;
    }
  }
  return best;
}

export function LauncherTile({
  tileKey,
  app,
  card,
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
  readonly card: boolean;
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
  const PinIcon = pinned ? PinOffIcon : Pin;
  const screenCount = app.screenCount ?? app.screens.length;
  return (
    <li
      data-erp-hue={app.hue}
      className={card ? 'erp-app-card erp-launcher__card' : 'erp-launcher__cell'}
    >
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
        className={cn(focusRing, card ? 'erp-launcher__open' : 'erp-launcher__tile')}
      >
        {card ? (
          <>
            <AppCardIcon icon={Icon} />
            <span className="erp-app-card__body">
              <span className="erp-app-card__title">{app.title}</span>
              {hint && <span className="erp-app-card__description">{hint}</span>}
            </span>
          </>
        ) : (
          <>
            <span aria-hidden="true" className="erp-chip erp-chip--solid erp-launcher__icon">
              <Icon className="erp-launcher__glyph" />
            </span>
            <span className="erp-launcher__label">{app.title}</span>
            {hint && <span className="erp-launcher__hint">{hint}</span>}
          </>
        )}
      </a>
      {card && (
        <span className="erp-app-card__footer">
          {screenCount
            ? `${screenCount} ${screenCount === 1 ? 'screen' : 'screens'}`
            : app.category}
          <ArrowUpRightIcon aria-hidden="true" className="size-4 rtl:-scale-x-100" />
        </span>
      )}
      <button
        type="button"
        tabIndex={-1}
        aria-pressed={pinned}
        aria-label={pinned ? `Unpin ${app.title}` : `Pin ${app.title}`}
        title={pinned ? 'Unpin (P)' : 'Pin to the top (P)'}
        onClick={() => onTogglePin(app.id)}
        className={cn(focusRing, card ? 'erp-launcher__card-pin' : 'erp-launcher__pin')}
      >
        <PinIcon aria-hidden="true" className="size-3" />
      </button>
    </li>
  );
}

export function LockedLauncherTile({
  tileKey,
  app,
  card,
  why,
  href,
  tabStop,
  onOpen,
  onFocusTile,
}: {
  readonly tileKey: string;
  readonly app: LockedLauncherApp;
  readonly card: boolean;
  readonly why: string;
  readonly href: string | null;
  readonly tabStop: boolean;
  readonly onOpen: (href: string) => void;
  readonly onFocusTile: (tileKey: string) => void;
}) {
  const Icon = app.icon;
  const body = card ? (
    <>
      <AppCardIcon icon={Icon} />
      <span className="erp-app-card__body">
        <span className="erp-app-card__title">{app.title}</span>
        <span className="erp-app-card__footer">
          {app.category}
          <LockIcon className="size-4" aria-hidden="true" />
        </span>
      </span>
    </>
  ) : (
    <>
      <span aria-hidden="true" className="erp-chip erp-launcher__icon">
        <Icon className="erp-launcher__glyph" />
        <span className="erp-launcher__lock">
          <LockIcon className="size-2.5" />
        </span>
      </span>
      <span className="erp-launcher__label">{app.title}</span>
    </>
  );
  return (
    <li
      data-erp-hue={app.hue}
      className={card ? 'erp-app-card erp-launcher__card' : 'erp-launcher__cell'}
    >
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
          className={cn(
            focusRing,
            card ? 'erp-launcher__open' : 'erp-launcher__tile erp-launcher__tile--locked',
          )}
        >
          {body}
        </a>
      ) : (
        <div
          title={app.description}
          aria-label={`${app.title} ${why}`}
          className={card ? 'erp-launcher__open' : 'erp-launcher__tile erp-launcher__tile--locked'}
        >
          {body}
        </div>
      )}
    </li>
  );
}
