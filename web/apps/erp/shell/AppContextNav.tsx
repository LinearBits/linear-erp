import {
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import {
  CheckIcon,
  ChevronDownIcon,
  FolderOpenIcon,
  PanelsTopLeftIcon,
  SearchIcon,
} from 'lucide-react';
import { cn, focusRing } from '@linearbits/sdk/ui';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { isPlainLeftClick } from './AppLauncher';
import { resolveAppContext, type AppContext, type AppSection } from './appContext';
import { useLauncherApps } from './launcherApps';
import { matchNavQuery } from './navSearch';
import { filterModulesForProductMode, productModeForPathname } from '@/lib/navigation/productMode';
import { ERP_MENU } from './moduleMenu';

import '@erp/styles/erp.css';

const MENU_WIDTH = 320;
const TOOLS_MENU_WIDTH = 224;
const TOOLS_LABEL = 'My Tools';
const SEARCH_THRESHOLD = 6;
const MENU_MARGIN = 8;
const ITEM = '[data-app-section]';

type Open = (href: string) => void;

function useAppContext(): AppContext | null {
  const apps = useLauncherApps();
  const pathname = useAppPathname();
  const mode = productModeForPathname(pathname);
  return useMemo(
    () => resolveAppContext(apps, filterModulesForProductMode(ERP_MENU, mode), pathname),
    [apps, mode, pathname],
  );
}

function follow(open: Open, href: string) {
  return (event: MouseEvent<HTMLAnchorElement>) => {
    if (!isPlainLeftClick(event)) return;
    event.preventDefault();
    open(href);
  };
}

/**
 * The app the viewer is in, beside the brand: its icon in the app's hue, its
 * name, and (when its sections are not drawn as tabs) the open section. With
 * more than one section it is a button that drops the app's sections, so a
 * phone moves around an app without opening the sidebar. On a page no app
 * owns it shows `fallbackLabel`.
 */
export function AppContextIdentity({
  fallbackLabel,
  pageTitle,
  sectionsInline = false,
  onOpen = navigateToAppUrl,
}: {
  readonly fallbackLabel?: string | null | undefined;
  /** The page's own title (a problem, a document); shown after the app's name. */
  readonly pageTitle?: string | null | undefined;
  /** True while the header draws the sections as tabs, so the name drops the open one. */
  readonly sectionsInline?: boolean | undefined;
  readonly onOpen?: Open | undefined;
}) {
  const context = useAppContext();
  if (!context) {
    return fallbackLabel ? (
      <span className="app-header__location" title={fallbackLabel}>
        {fallbackLabel}
      </span>
    ) : null;
  }

  const { app, tabs, tools, current } = context;
  const sections = [...tabs, ...tools];
  const Icon = app.icon;
  const sectionLabel = sections.find((section) => section.href === current)?.label;
  const crumb =
    pageTitle && pageTitle !== app.title && pageTitle !== sectionLabel
      ? pageTitle
      : sectionsInline && app.id !== 'settings'
        ? null
        : sectionLabel !== app.title
          ? sectionLabel
          : null;
  const hasMenu = sections.length > 1 && app.id !== 'settings';
  const body = (
    <>
      <span aria-hidden="true" className="erp-chip app-context__chip">
        <Icon className="size-3.5" />
      </span>
      <span className="app-context__title">{app.title}</span>
      {crumb && (
        <>
          <span aria-hidden="true" className="app-context__sep">
            /
          </span>
          <span className="app-context__crumb">{crumb}</span>
        </>
      )}
    </>
  );

  if (!hasMenu) {
    return (
      <a
        href={app.href}
        className={cn(focusRing, 'app-context app-context__trigger')}
        data-erp-hue={app.hue}
        title={app.title}
        onClick={follow(onOpen, app.href)}
      >
        {body}
      </a>
    );
  }

  return (
    <SectionMenu app={app} sections={sections} current={current} onOpen={onOpen}>
      {body}
    </SectionMenu>
  );
}

function SectionMenu({
  app,
  sections,
  current,
  onOpen,
  children,
  tools = false,
}: {
  readonly app: AppContext['app'];
  readonly sections: readonly AppSection[];
  readonly current: string | null;
  readonly onOpen: Open;
  readonly children: ReactNode;
  readonly tools?: boolean;
}) {
  const Icon = app.icon;
  const label = tools ? TOOLS_LABEL : `${app.title} sections`;
  const active = tools && sections.some((section) => section.href === current);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const searchRef = useRef<HTMLInputElement>(null);
  const showMenu = () => {
    setQuery('');
    setOpen(true);
  };
  const [anchor, setAnchor] = useState<CSSProperties>({});
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const panelId = useId();
  const pathname = useAppPathname();

  useEffect(() => setOpen(false), [pathname]);

  useLayoutEffect(() => {
    if (!open) return undefined;
    const place = () => {
      const rect = triggerRef.current?.getBoundingClientRect();
      if (!rect) return;
      const width = Math.min(
        tools ? TOOLS_MENU_WIDTH : MENU_WIDTH,
        window.innerWidth - MENU_MARGIN * 2,
      );
      const rtl = getComputedStyle(triggerRef.current!).direction === 'rtl';
      const start = rtl ? rect.right - width : rect.left;
      const left = Math.max(MENU_MARGIN, Math.min(start, window.innerWidth - width - MENU_MARGIN));
      const top = rect.bottom + 6;
      setAnchor({ top, left, width, maxHeight: window.innerHeight - top - MENU_MARGIN });
    };
    place();
    const row = triggerRef.current?.closest('.app-context-tabs__list');
    row?.addEventListener('scroll', place, { passive: true });
    window.addEventListener('resize', place);
    return () => {
      row?.removeEventListener('scroll', place);
      window.removeEventListener('resize', place);
    };
  }, [open, tools]);

  useEffect(() => {
    if (!open) return undefined;
    const panel = panelRef.current;
    const items = Array.from(panel?.querySelectorAll<HTMLElement>(ITEM) ?? []);
    const current = items.find((item) => item.getAttribute('aria-current') === 'page') ?? items[0];
    if (searchRef.current && !window.matchMedia?.('(pointer: coarse)').matches) {
      searchRef.current.focus({ preventScroll: true });
    } else if (panel && current) {
      current.focus({ preventScroll: true });
      const view = panel.getBoundingClientRect();
      const active = current.getBoundingClientRect();
      if (active.top < view.top) panel.scrollBy({ top: active.top - view.top });
      else if (active.bottom > view.bottom) panel.scrollBy({ top: active.bottom - view.bottom });
    }
    const dismiss = (event: Event) => {
      const target = event.target as Node;
      if (panelRef.current?.contains(target) || triggerRef.current?.contains(target)) return;
      setOpen(false);
    };
    document.addEventListener('pointerdown', dismiss, true);
    document.addEventListener('focusin', dismiss);
    return () => {
      document.removeEventListener('pointerdown', dismiss, true);
      document.removeEventListener('focusin', dismiss);
    };
  }, [open]);

  const searchable = sections.length >= SEARCH_THRESHOLD;
  const matches = matchNavQuery(query);
  const filtered =
    searchable && query.trim() ? sections.filter((section) => matches(section.label)) : sections;

  const close = (refocus: boolean) => {
    setOpen(false);
    if (refocus) triggerRef.current?.focus({ preventScroll: true });
  };

  const onPanelKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const items = Array.from(panelRef.current?.querySelectorAll<HTMLElement>(ITEM) ?? []);
    const inSearch = searchRef.current === event.target;
    if (event.nativeEvent.isComposing) return;
    if (query && event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      setQuery('');
      searchRef.current?.focus();
      return;
    }
    if (inSearch && ['Home', 'End'].includes(event.key)) return;
    if (
      inSearch &&
      event.key === 'Enter' &&
      !event.ctrlKey &&
      !event.metaKey &&
      !event.altKey &&
      !event.shiftKey
    ) {
      event.preventDefault();
      items[0]?.click();
      return;
    }
    const index = items.indexOf(document.activeElement as HTMLElement);
    const tabLeavesPanel =
      event.key === 'Tab' &&
      (event.shiftKey ? (searchable ? inSearch : index === 0) : index === items.length - 1);
    // Leaving the portal returns focus to its disclosure in the header.
    if (event.key === 'Escape' || tabLeavesPanel) {
      event.preventDefault();
      event.stopPropagation();
      close(true);
      return;
    }
    const next =
      event.key === 'ArrowDown'
        ? items[(index + 1) % items.length]
        : event.key === 'ArrowUp'
          ? inSearch
            ? items.at(-1)
            : items[(index - 1 + items.length) % items.length]
          : event.key === 'Home'
            ? items[0]
            : event.key === 'End'
              ? items.at(-1)
              : undefined;
    if (!next) return;
    event.preventDefault();
    next.focus();
  };

  return (
    <>
      <button
        tabIndex={0}
        ref={triggerRef}
        type="button"
        className={cn(
          focusRing,
          tools ? 'app-context-tabs__tab' : 'app-context app-context__trigger',
        )}
        data-erp-hue={app.hue}
        aria-current={active ? 'true' : undefined}
        aria-expanded={open}
        aria-controls={panelId}
        title={label}
        onClick={() => (open ? close(false) : showMenu())}
        onKeyDown={(event) => {
          if (event.key !== 'ArrowDown' || open) return;
          event.preventDefault();
          showMenu();
        }}
      >
        {children}
        <ChevronDownIcon aria-hidden="true" className="app-context__caret size-3.5" />
      </button>
      {typeof document !== 'undefined' &&
        createPortal(
          <div
            ref={panelRef}
            id={panelId}
            className="app-context-menu"
            data-erp-hue={app.hue}
            hidden={!open}
            inert={!open}
            aria-hidden={!open || undefined}
            style={anchor}
            onKeyDown={onPanelKeyDown}
          >
            <nav aria-label={label}>
              {!tools && (
                <div className="app-context-menu__head">
                  <span aria-hidden="true" className="erp-chip erp-chip--solid size-7">
                    <Icon className="size-4" />
                  </span>
                  <span className="min-w-0">
                    <span className="app-context-menu__title">{app.title}</span>
                    {app.description && (
                      <span className="app-context-menu__description">{app.description}</span>
                    )}
                  </span>
                </div>
              )}
              {searchable && (
                <div className="app-context-menu__filter">
                  <SearchIcon className="size-4 shrink-0" aria-hidden="true" />
                  <input
                    ref={searchRef}
                    type="search"
                    value={query}
                    onChange={(event) => setQuery(event.target.value)}
                    placeholder="Find a section…"
                    aria-label={`Find a section in ${app.title}`}
                    aria-controls={`${panelId}-links`}
                    className="min-w-0 flex-1 bg-transparent text-sm text-ink outline-none"
                  />
                  <span role="status" className="text-xs tabular-nums text-ink3">
                    {filtered.length}
                    <span className="sr-only"> sections</span>
                  </span>
                </div>
              )}
              {!filtered.length && (
                <p className="p-4 text-center text-sm text-ink2">No matching sections</p>
              )}
              <ul id={`${panelId}-links`} className="app-context-menu__list">
                {filtered.map((section) => {
                  const active = section.href === current;
                  const SectionIcon = section.icon ?? PanelsTopLeftIcon;
                  return (
                    <li key={section.href}>
                      <a
                        href={section.href}
                        data-app-section=""
                        aria-current={active ? 'page' : undefined}
                        className="app-context-menu__item"
                        onClick={follow((href) => {
                          setOpen(false);
                          onOpen(href);
                        }, section.href)}
                      >
                        <span aria-hidden="true" className="app-context-menu__icon">
                          <SectionIcon className="size-3.5" />
                        </span>
                        <span className="min-w-0 flex-1 truncate">{section.label}</span>
                        {active && <CheckIcon aria-hidden="true" className="size-3.5 shrink-0" />}
                      </a>
                    </li>
                  );
                })}
              </ul>
            </nav>
          </div>,
          document.body,
        )}
    </>
  );
}

/**
 * The app's sections as a row of tabs for the header's centre, on screens wide
 * enough to hold them. The row scrolls sideways rather than wrap, and keeps the
 * open tab in view. Nothing renders for an app with a single section.
 */
export function AppContextSections({ onOpen = navigateToAppUrl }: { readonly onOpen?: Open }) {
  const context = useAppContext();
  const listRef = useRef<HTMLUListElement>(null);
  const [edges, setEdges] = useState({ start: false, end: false });
  const current = context?.current ?? null;
  const appId = context?.app.id;
  const sectionCount = context ? context.tabs.length + context.tools.length : 0;

  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list) return;

    const syncEdges = () => {
      const first = list.firstElementChild?.getBoundingClientRect();
      const last = list.lastElementChild?.getBoundingClientRect();
      if (!first || !last) return;
      const view = list.getBoundingClientRect();
      const rtl = getComputedStyle(list).direction === 'rtl';
      const start = rtl ? first.right > view.right + 1 : first.left < view.left - 1;
      const end = rtl ? last.left < view.left - 1 : last.right > view.right + 1;
      setEdges((previous) =>
        previous.start === start && previous.end === end ? previous : { start, end },
      );
    };

    const revealCurrent = () => {
      const tab =
        list.querySelector<HTMLElement>('.app-context-tabs__tab:focus') ??
        list.querySelector<HTMLElement>('.app-context-tabs__tab[aria-current]');
      if (tab) {
        const view = list.getBoundingClientRect();
        const active = tab.getBoundingClientRect();
        if (active.left < view.left) list.scrollBy({ left: active.left - view.left - 16 });
        else if (active.right > view.right) list.scrollBy({ left: active.right - view.right + 16 });
      }
      syncEdges();
    };

    revealCurrent();
    list.addEventListener('scroll', syncEdges, { passive: true });
    const resize = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(revealCurrent);
    resize?.observe(list);
    return () => {
      list.removeEventListener('scroll', syncEdges);
      resize?.disconnect();
    };
  }, [appId, current, sectionCount]);

  if (!context || context.app.id === 'settings' || sectionCount < 2) return null;
  const { app, tabs, tools } = context;

  return (
    <nav
      className="app-context-tabs"
      aria-label={`${app.title} sections`}
      data-app={app.id}
      data-erp-hue={app.hue}
      data-overflow-start={edges.start ? '' : undefined}
      data-overflow-end={edges.end ? '' : undefined}
    >
      <ul ref={listRef} className="app-context-tabs__list">
        {tabs.map((section) => {
          const SectionIcon = section.icon ?? PanelsTopLeftIcon;
          return (
            <li key={section.href}>
              <a
                href={section.href}
                aria-current={section.href === current ? 'page' : undefined}
                className={cn(focusRing, 'app-context-tabs__tab')}
                onClick={follow(onOpen, section.href)}
              >
                <SectionIcon aria-hidden="true" className="app-context-tabs__icon" />
                {section.label}
              </a>
            </li>
          );
        })}
        {tools.length > 0 && (
          <li>
            <SectionMenu app={app} sections={tools} current={current} onOpen={onOpen} tools>
              <FolderOpenIcon aria-hidden="true" className="app-context-tabs__icon" />
              {TOOLS_LABEL}
            </SectionMenu>
          </li>
        )}
      </ul>
    </nav>
  );
}
