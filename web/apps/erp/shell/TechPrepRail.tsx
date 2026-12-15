import { useState, type ReactNode } from 'react';
import {
  Brain,
  Briefcase,
  Building2,
  CalendarClock,
  Code2,
  Command,
  Compass,
  Cpu,
  FileText,
  Home,
  Kanban,
  ListChecks,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import type { PlatformModule } from '@linearbits/sdk';
import { isExtendedFeatureFlagEnabled } from '@/lib/featureFlags';
import { shortcutHint } from '@/lib/utils/keyboard';
import { useSiteConfig } from '@/platform/config/siteConfigContext';
import { GuestSignIn } from './GuestSignIn';
import { AdminLinks, LearnSectionSlot, UnifiedLink } from './ErpSidebarLinks';
import { matchNavQuery } from './navSearch';
import { RailSearch, useRailSearch } from './RailSearch';
import { searchScreens } from './screens';

interface TrackNavItem {
  readonly id: string;
  readonly label: string;
  readonly href: string;
  readonly icon: LucideIcon;
  readonly hue: string;
  readonly exact?: boolean | undefined;
  readonly alias?: string | undefined;
  readonly aliases?: readonly string[] | undefined;
}

const TECH_PREP_ITEMS: readonly TrackNavItem[] = [
  { id: 'dashboard', label: 'Dashboard', href: '/learn', exact: true, icon: Home, hue: 'teal' },
  { id: 'full-stack', label: 'Full-Stack Hub', href: '/learn/tech', icon: Cpu, hue: 'cyan' },
  {
    id: 'dsa-studio',
    label: 'DSA & Coding',
    href: '/learn/studio',
    alias: '/workspace',
    icon: Code2,
    hue: 'cyan',
  },
  {
    id: 'system-design',
    label: 'System Design',
    href: '/learn/map/design',
    icon: Network,
    hue: 'indigo',
  },
  { id: 'courses', label: 'Courses', href: '/learn/map', icon: Compass, hue: 'cyan' },
  {
    id: 'company-prep',
    label: 'Company Prep',
    href: '/company-prep',
    icon: Building2,
    hue: 'indigo',
  },
  {
    id: 'plans-dojos',
    label: 'Plans & Dojos',
    href: '/learn/plans',
    alias: '/learn/dojo',
    icon: ListChecks,
    hue: 'teal',
  },
  {
    id: 'memory-system',
    label: 'Memory System',
    href: '/learn/memory',
    aliases: [
      '/learn/memory/city',
      '/learn/memory/palaces',
      '/learn/memory-rooms',
      '/learn/memory-language',
      '/learn/mind-maps',
      '/learn/scenes',
      '/learn/memory-alphabet',
    ],
    icon: Brain,
    hue: 'purple',
  },
];

const CAREER_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'jobs-home',
    label: 'Linear Jobs',
    href: '/jobs',
    exact: true,
    icon: Briefcase,
    hue: 'teal',
  },
  { id: 'jobs-search', label: 'Find Jobs', href: '/jobs/search', icon: Search, hue: 'teal' },
  {
    id: 'jobs-resumes',
    label: 'Résumés',
    href: '/jobs/resumes',
    alias: '/jobs/resume-parser',
    icon: FileText,
    hue: 'teal',
  },
  {
    id: 'jobs-pipeline',
    label: 'Pipeline',
    href: '/jobs/pipeline',
    exact: true,
    icon: Kanban,
    hue: 'teal',
  },
  {
    id: 'jobs-interviews',
    label: 'Interviews',
    href: '/jobs/pipeline/interviews',
    icon: CalendarClock,
    hue: 'teal',
  },
  {
    id: 'jobs-companies',
    label: 'Companies',
    href: '/jobs/companies',
    icon: Building2,
    hue: 'teal',
  },
];

function RailItemLink({
  item,
  collapsed,
  currentPath,
  onSelect,
}: {
  readonly item: TrackNavItem;
  readonly collapsed: boolean;
  readonly currentPath: string;
  readonly onSelect: (href: string) => void;
}) {
  const Icon = item.icon;
  const exactForCourses = item.id === 'courses' && currentPath.startsWith('/learn/map/design');
  return (
    <UnifiedLink
      href={item.href}
      exact={Boolean(item.exact || exactForCourses)}
      alias={item.alias}
      aliases={item.aliases}
      hue={item.hue}
      title={collapsed ? item.label : undefined}
      onSelect={onSelect}
      className={collapsed ? 'justify-center px-0' : undefined}
    >
      <span aria-hidden="true" className="erp-chip size-6">
        <Icon className="size-3.5" />
      </span>
      {collapsed ? (
        <span className="sr-only">{item.label}</span>
      ) : (
        <span className="truncate">{item.label}</span>
      )}
    </UnifiedLink>
  );
}

/**
 * Clean Tech Prep + Career left track rail mounted on `/learn/*`, `/jobs/*`,
 * and related prep surfaces so learners stay focused without ERP business
 * suite clutter.
 */
export function TechPrepRail({
  collapsed,
  isGuest,
  currentPath,
  navRef,
  learnSlot,
  modules,
  enabled,
  can,
  canViewPage,
  canOpenAdmin,
  canLaunchPlatformAdmin,
  onNavigate,
  onSelect,
  onToggleCollapse,
  onOpenPalette,
}: {
  readonly collapsed: boolean;
  readonly isGuest: boolean;
  readonly currentPath: string;
  readonly navRef: React.RefObject<HTMLElement | null>;
  readonly learnSlot: ReactNode;
  readonly modules: readonly PlatformModule[];
  readonly enabled: ReadonlySet<string> | undefined;
  readonly can: (permission: string | undefined) => boolean;
  readonly canViewPage: (
    module: PlatformModule,
    page: NonNullable<PlatformModule['pages']>[number],
  ) => boolean;
  readonly canOpenAdmin: boolean;
  readonly canLaunchPlatformAdmin: boolean;
  readonly onNavigate?: (() => void) | undefined;
  readonly onSelect: (href: string) => void;
  readonly onToggleCollapse?: (() => void) | undefined;
  readonly onOpenPalette?: (() => void) | undefined;
}) {
  const [query, setQuery] = useState('');
  const { searchProps, onResultKeyDown } = useRailSearch(navRef, query, setQuery);
  const { config: siteConfig, configTrusted: siteConfigTrusted } = useSiteConfig();
  const erpEnabled = isExtendedFeatureFlagEnabled(siteConfig, 'erp', {
    configTrusted: siteConfigTrusted,
  });
  const needle = collapsed ? '' : query.trim();

  const prepModules = modules.filter((m) => m.category === 'Learning' || m.category === 'Career');
  const hasLearn = prepModules.some((m) => m.category === 'Learning');
  const hasCareer = prepModules.some((m) => m.category === 'Career');
  const hasTech =
    hasLearn &&
    prepModules.some(
      (m) =>
        m.id === 'learn-practice' &&
        (m.pages ?? []).some((p) => p.href === '/learn/tech' && canViewPage(m, p)),
    );

  const techPrepItems = hasLearn
    ? TECH_PREP_ITEMS.filter((item) => item.id !== 'full-stack' || hasTech)
    : [];
  const careerItems = hasCareer ? CAREER_ITEMS : [];
  const isCareer = hasCareer && (currentPath === '/jobs' || currentPath.startsWith('/jobs/'));
  const prep = { label: 'Tech Prep', items: techPrepItems };
  const career = { label: 'Career', items: careerItems };
  const groups = (isCareer ? [career, prep] : [prep, career]).filter((group) => group.items.length);
  const trackItems = groups.flatMap((group) => group.items);
  const matches = matchNavQuery(needle);

  const moduleMatches = needle
    ? searchScreens(prepModules, can, enabled, needle, canViewPage).filter(
        (screen) => !isGuest || !(screen.href === '/erp' || screen.href.startsWith('/erp/')),
      )
    : [];
  const trackMatches = needle
    ? trackItems.filter(
        (item) => matches(item.label) && !moduleMatches.some((match) => match.href === item.href),
      )
    : [];

  return (
    <div className="flex h-full min-h-0 flex-col">
      {isGuest ? (
        <GuestSignIn collapsed={collapsed} onNavigate={onNavigate} />
      ) : (
        <div className="erp-rail__identity flex shrink-0 flex-col gap-1 border-b border-edge">
          <UnifiedLink
            href={isCareer ? '/jobs' : '/learn'}
            exact
            hue="teal"
            title={collapsed ? (isCareer ? 'Jobs Dashboard' : 'Tech Prep Dashboard') : undefined}
            onSelect={onSelect}
            className={cn(
              'erp-rail__workspace flex min-w-0 items-center gap-2',
              collapsed ? 'justify-center px-0' : 'px-2',
            )}
          >
            <span
              aria-hidden="true"
              data-erp-hue="teal"
              className={cn(chromeText.tight, 'erp-chip size-8 font-bold')}
            >
              {isCareer ? <Briefcase className="size-4" /> : <Compass className="size-4" />}
            </span>
            {!collapsed && (
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate font-semibold text-ink')}>
                  {isCareer ? 'Linear Jobs' : 'Tech Prep'}
                </span>
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {isCareer ? 'Search · Pipeline · Interviews' : 'Full Stack · DSA · Career'}
                </span>
              </span>
            )}
          </UnifiedLink>
        </div>
      )}

      {!collapsed && (
        <div className="shrink-0 px-2 pt-2">
          <RailSearch
            {...searchProps}
            label="Search Tech Prep & Career tracks"
            placeholder={isCareer ? 'Search Jobs & tracks…' : 'Search tracks & tools…'}
          />
        </div>
      )}
      <nav
        ref={navRef}
        aria-label="Tech Prep navigation"
        className="erp-rail__nav flex min-h-0 flex-1 flex-col overflow-x-hidden overflow-y-auto px-2 pb-2"
      >
        {needle ? (
          moduleMatches.length === 0 && trackMatches.length === 0 ? (
            <p
              role="status"
              className={cn(
                chromeText.sm,
                'px-2 py-4 text-center text-ink3 [overflow-wrap:anywhere]',
              )}
            >
              Nothing matches “{needle}”.
            </p>
          ) : (
            <ul
              className="mt-1 flex flex-col gap-0.5"
              aria-label="Matching screens"
              onKeyDown={onResultKeyDown}
            >
              {trackMatches.map((item) => {
                const Icon = item.icon;
                return (
                  <li key={item.id}>
                    <UnifiedLink
                      href={item.href}
                      hue={item.hue}
                      onSelect={(href) => {
                        setQuery('');
                        onSelect(href);
                      }}
                    >
                      <span aria-hidden="true" className="erp-chip size-6">
                        <Icon className="size-3.5" />
                      </span>
                      <span className="truncate">{item.label}</span>
                    </UnifiedLink>
                  </li>
                );
              })}
              {moduleMatches.map((screen) => {
                const Icon = screen.module.icon;
                const sameAsModule = screen.label === screen.module.title;
                return (
                  <li key={screen.href}>
                    <UnifiedLink
                      href={screen.href}
                      hue={screen.hue}
                      onSelect={(href) => {
                        setQuery('');
                        onSelect(href);
                      }}
                    >
                      <span aria-hidden="true" className="erp-chip size-6">
                        <Icon className="size-3.5" />
                      </span>
                      <span className="min-w-0 flex-1 py-1">
                        <span className="block truncate leading-tight">{screen.label}</span>
                        {!sameAsModule && (
                          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                            {screen.module.title}
                          </span>
                        )}
                      </span>
                    </UnifiedLink>
                  </li>
                );
              })}
            </ul>
          )
        ) : (
          <>
            {groups.map(({ label, items }, index) => (
              <div key={label} className={index === 0 ? 'mt-1' : 'mt-3 border-t border-edge pt-2'}>
                {!collapsed && (
                  <p
                    className={cn(
                      chromeText.xs,
                      'px-2 pb-1 font-semibold tracking-wider text-ink3 uppercase',
                    )}
                  >
                    {label}
                  </p>
                )}
                <ul aria-label={label} className="flex flex-col gap-0.5">
                  {items.map((item) => (
                    <li key={item.id}>
                      <RailItemLink
                        item={item}
                        collapsed={collapsed}
                        currentPath={currentPath}
                        onSelect={onSelect}
                      />
                    </li>
                  ))}
                </ul>
                {label === prep.label && learnSlot && (
                  <LearnSectionSlot>{learnSlot}</LearnSectionSlot>
                )}
              </div>
            ))}

            {(canOpenAdmin || canLaunchPlatformAdmin) && (
              <div className="mt-2 border-t border-edge pt-2">
                <AdminLinks
                  collapsed={collapsed}
                  showConsole={canOpenAdmin}
                  showPlatform={canLaunchPlatformAdmin}
                  onSelect={onSelect}
                />
              </div>
            )}

            {!isGuest && erpEnabled && (
              <div className={collapsed ? 'mt-auto pt-2' : 'mt-auto border-t border-edge pt-2'}>
                {!collapsed && (
                  <p
                    className={cn(
                      chromeText.xs,
                      'px-2 pb-1 font-semibold tracking-wider text-ink3 uppercase',
                    )}
                  >
                    Other product
                  </p>
                )}
                <UnifiedLink
                  href="/erp"
                  hue="slate"
                  title={collapsed ? 'Linear ERP (business suite)' : undefined}
                  onSelect={onSelect}
                  className={collapsed ? 'justify-center px-0' : undefined}
                >
                  <span aria-hidden="true" className="erp-chip size-6">
                    <Building2 className="size-3.5" />
                  </span>
                  {collapsed ? (
                    <span className="sr-only">Linear ERP</span>
                  ) : (
                    <span className="min-w-0 flex-1 truncate">Linear ERP</span>
                  )}
                </UnifiedLink>
              </div>
            )}
          </>
        )}
      </nav>

      <div className="erp-rail__foot shrink-0 border-t border-edge p-2">
        <div className={cn('flex items-center gap-1', collapsed && 'flex-col')}>
          {onOpenPalette && (
            <button
              type="button"
              onClick={onOpenPalette}
              aria-label={collapsed ? `Jump to (${shortcutHint('K')})` : undefined}
              title={
                collapsed
                  ? `Jump to (${shortcutHint('K')})`
                  : `Search every track and job (${shortcutHint('K')})`
              }
              className={cn(
                chromeText.sm,
                focusRing,
                RADIUS_CTRL,
                'erp-rail__foot-btn flex h-8 flex-1 items-center gap-2 border border-edge bg-panel2/50 px-2 text-ink2 hover:bg-panel2 hover:text-ink',
                collapsed && 'w-full justify-center px-0',
              )}
            >
              <Command aria-hidden="true" className="size-3.5 shrink-0" />
              {!collapsed && (
                <>
                  <span className="min-w-0 flex-1 truncate text-start">Jump to…</span>
                  <kbd className={cn(chromeText.xs, 'font-mono text-ink3')}>
                    {shortcutHint('K')}
                  </kbd>
                </>
              )}
            </button>
          )}
          {onToggleCollapse && (
            <button
              type="button"
              data-erp-rail-toggle=""
              onClick={onToggleCollapse}
              aria-label={collapsed ? 'Expand the sidebar' : 'Collapse the sidebar'}
              title={collapsed ? 'Expand sidebar ([)' : 'Collapse sidebar ([)'}
              className={cn(
                focusRing,
                RADIUS_CTRL,
                'grid size-8 shrink-0 place-items-center text-ink2 hover:bg-panel2 hover:text-ink',
              )}
            >
              {collapsed ? (
                <PanelLeftOpen aria-hidden="true" className="size-4" />
              ) : (
                <PanelLeftClose aria-hidden="true" className="size-4" />
              )}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
