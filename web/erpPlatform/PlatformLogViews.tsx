import { useEffect, useId, useState } from 'react';
import { BookmarkIcon, ChevronDownIcon, LayersIcon, UserRoundIcon, CogIcon } from 'lucide-react';
import {
  Btn,
  cn,
  InnerSideMenu,
  InnerSideMenuCollapsible,
  InnerSideMenuItem,
} from '@linearbits/sdk/ui';
import { accountLocalKey } from '@/lib/persistence/accountCloudStorage';
import { readStored, writeStored } from '@/lib/persistence/studioStorage';
import {
  DEFAULT_VIEW,
  LOG_SOURCES,
  MAX_SAVED_LOG_VIEWS,
  readLogViews,
  sameLogView,
  SEARCH_FIELDS,
  type LogSource,
  type LogView,
} from './platformLogFilters';

const icons = { all: LayersIcon, user: UserRoundIcon, system: CogIcon };

function viewName(view: LogView) {
  const source = LOG_SOURCES.find(({ value }) => value === view.source)?.label;
  const field = SEARCH_FIELDS.find(({ value }) => value === view.field)?.label;
  return [
    view.query && `${field} · ${view.query}`,
    source,
    view.window === 'all' ? 'All time' : view.window,
  ]
    .filter(Boolean)
    .join(' · ');
}

export function PlatformLogViews({
  view,
  onSource,
  onOpen,
  counts,
  tenantId,
  accountId,
}: {
  accountId: string | null;
  view: LogView;
  onSource: (value: LogSource) => void;
  onOpen: (value: LogView) => void;
  counts: Record<LogSource, number> | null;
  tenantId?: string | undefined;
}) {
  const storageKey = accountLocalKey(
    `erp.platform.log-views.v1:${JSON.stringify(tenantId ?? null)}`,
    accountId,
  );
  const load = () => (accountId ? readStored('local', storageKey, readLogViews, () => []) : []);
  const [saved, setSaved] = useState(load);
  const [storageError, setStorageError] = useState('');
  useEffect(() => {
    if (!accountId) return;
    const sync = (event: StorageEvent) => {
      if (event.key === storageKey || event.key === null) {
        setSaved(readStored('local', storageKey, readLogViews, () => []));
        setStorageError('');
      }
    };
    window.addEventListener('storage', sync);
    return () => window.removeEventListener('storage', sync);
  }, [storageKey, accountId]);
  const menuId = useId();
  const [mobileOpen, setMobileOpen] = useState(false);
  const current = { ...view, query: view.query.trim() };
  const isSaved = saved.some((item) => sameLogView(item, current));
  function toggleSaved() {
    if (!accountId) return;
    const previous = load();
    const others = previous.filter((item) => !sameLogView(item, current));
    if (!isSaved && others.length >= MAX_SAVED_LOG_VIEWS) {
      setSaved(previous);
      return;
    }
    const next = isSaved ? others : [current, ...others];
    if (!writeStored('local', storageKey, next)) {
      setStorageError('Could not update saved views in this browser.');
      return;
    }
    setSaved(next);
    setStorageError('');
  }
  return (
    <div className="min-w-0 self-start">
      <Btn
        size="sm"
        variant="ghost"
        className="w-full justify-between lg:hidden"
        aria-expanded={mobileOpen}
        aria-controls={menuId}
        onClick={() => setMobileOpen(!mobileOpen)}
      >
        Log views · {LOG_SOURCES.find(({ value }) => value === view.source)?.label}
        <ChevronDownIcon aria-hidden="true" className={cn('size-4', mobileOpen && 'rotate-180')} />
      </Btn>
      <InnerSideMenu
        id={menuId}
        label="Log views"
        className={cn(
          'mt-1 rounded-[var(--radius)] border border-edge px-1 lg:mt-0 lg:flex',
          !mobileOpen && 'hidden',
        )}
      >
        <InnerSideMenuCollapsible title="Event views">
          {LOG_SOURCES.map(({ value, label }) => {
            const Icon = icons[value];
            return (
              <InnerSideMenuItem
                key={value}
                icon={<Icon />}
                active={view.source === value}
                trailing={counts?.[value]}
                onClick={() => onSource(value)}
              >
                {label}
              </InnerSideMenuItem>
            );
          })}
        </InnerSideMenuCollapsible>
        {accountId && (
          <InnerSideMenuCollapsible title="Saved views" count={saved.length}>
            {saved.map((item) => (
              <InnerSideMenuItem
                key={JSON.stringify(item)}
                active={sameLogView(item, current)}
                icon={<BookmarkIcon />}
                onClick={() => onOpen(item)}
              >
                <span title={viewName(item)}>{viewName(item)}</span>
              </InnerSideMenuItem>
            ))}
            <Btn
              size="sm"
              variant="quiet"
              className="w-full justify-start"
              disabled={
                !isSaved &&
                (sameLogView(DEFAULT_VIEW, current) ||
                  saved.length >= MAX_SAVED_LOG_VIEWS ||
                  current.query.length > 300)
              }
              onClick={toggleSaved}
            >
              {isSaved ? 'Remove saved view' : 'Save current view'}
            </Btn>
            {storageError && (
              <p role="alert" className="px-2 text-xs text-ink">
                {storageError}
              </p>
            )}
            {current.query.length > 300 && (
              <p className="px-2 text-xs text-ink2">
                Use 300 characters or fewer to save this search.
              </p>
            )}
            {saved.length >= MAX_SAVED_LOG_VIEWS && (
              <p className="px-2 text-xs text-ink2">
                Open a saved view to remove it before adding another.
              </p>
            )}
          </InnerSideMenuCollapsible>
        )}
      </InnerSideMenu>
    </div>
  );
}
