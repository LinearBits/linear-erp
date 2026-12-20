import type { ReactNode } from 'react';
import {
  Banknote,
  Bot,
  Brain,
  Briefcase,
  Building2,
  CalendarCheck2,
  CalendarClock,
  Code2,
  Compass,
  Cpu,
  FileText,
  Home,
  Inbox,
  Kanban,
  ListChecks,
  Network,
  PenTool,
  Rocket,
  Search,
  Settings,
  type LucideIcon,
} from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  KeyboardShortcut,
  RADIUS_CTRL,
  SidebarControlMenu,
  SidebarTooltip,
  type SidebarBehavior,
} from '@linearbits/sdk/ui';
import type { PlatformModule } from '@linearbits/sdk';
import { isExtendedFeatureFlagEnabled } from '@/lib/featureFlags';
import { shortcutHint } from '@/lib/utils/keyboard';
import { useSiteConfig } from '@/platform/config/siteConfigContext';
import { CHORD_HINT_DELAY_MS, chordHint } from '@erp/kit/navChords';
import { ErpChordHud } from './ErpChordHud';
import { GuestSignIn } from './GuestSignIn';
import { ErpSidebarHelpPopover } from './ErpSidebarHelpPopover';
import { LearnSectionSlot, UnifiedLink } from './ErpSidebarLinks';
import { ProductSwitcher } from './ProductSwitcher';
import { useNavChords } from './useNavChords';

interface TrackNavItem {
  readonly id: string;
  /** Letter pressed after `g` to open this item; unique within a product's rail. */
  readonly chord: string;
  readonly label: string;
  readonly href: string;
  readonly icon: LucideIcon;
  readonly hue: string;
  readonly exact?: boolean | undefined;
  readonly alias?: string | undefined;
  readonly aliases?: readonly string[] | undefined;
  readonly isActive?: ((pathname: string, search: string) => boolean) | undefined;
}

function cleanRailPath(pathname: string): string {
  const clean = pathname.split(/[?#]/)[0] ?? '/';
  return clean.length > 1 && clean.endsWith('/') ? clean.slice(0, -1) : clean || '/';
}

function isCompanyPrepActive(pathname: string, search: string): boolean {
  const path = cleanRailPath(pathname);
  if (path === '/company-prep' || path.startsWith('/company-prep/')) return true;
  if (path !== '/learn/plans') return false;
  const params = new URLSearchParams(search);
  if (params.has('company')) return true;
  const view = params.get('practiceView');
  return view === 'companies' || view === null;
}

function isPlansDojosActive(pathname: string, search: string): boolean {
  const path = cleanRailPath(pathname);
  if (path === '/learn/dojo' || path.startsWith('/learn/dojo/')) return true;
  if (path.startsWith('/learn/plans/')) return true;
  if (path !== '/learn/plans') return false;
  return !isCompanyPrepActive(pathname, search);
}

const TECH_PREP_CORE_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'dashboard',
    chord: 'h',
    label: 'Dashboard',
    href: '/learn',
    exact: true,
    icon: Home,
    hue: 'teal',
  },
  {
    id: 'full-stack',
    chord: 'f',
    label: 'Full-Stack Hub',
    href: '/learn/tech',
    icon: Cpu,
    hue: 'cyan',
  },
  {
    id: 'dsa-studio',
    chord: 'p',
    label: 'DSA & Coding',
    href: '/learn/studio',
    alias: '/workspace',
    icon: Code2,
    hue: 'cyan',
  },
  {
    id: 'system-design',
    chord: 's',
    label: 'System Design',
    href: '/learn/map/design',
    icon: Network,
    hue: 'indigo',
  },
];

const TECH_PREP_STUDY_ITEMS: readonly TrackNavItem[] = [
  { id: 'courses', chord: 'c', label: 'Courses', href: '/learn/map', icon: Compass, hue: 'cyan' },
  {
    id: 'company-prep',
    chord: 'o',
    label: 'Company Prep',
    href: '/learn/plans?practiceView=companies',
    alias: '/company-prep',
    isActive: isCompanyPrepActive,
    icon: Building2,
    hue: 'indigo',
  },
  {
    id: 'plans-dojos',
    chord: 'l',
    label: 'Plans & Dojos',
    href: '/learn/plans?practiceView=sets',
    aliases: ['/learn/dojo', '/learn/dojo/duel', '/learn/dojo/quiz'],
    isActive: isPlansDojosActive,
    icon: ListChecks,
    hue: 'teal',
  },
  {
    id: 'memory-system',
    chord: 'm',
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

const CAREER_OVERVIEW_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'jobs-home',
    chord: 'h',
    label: 'Linear Jobs',
    href: '/jobs',
    exact: true,
    icon: Briefcase,
    hue: 'teal',
  },
  {
    id: 'jobs-search',
    chord: 'f',
    label: 'Find Jobs',
    href: '/jobs/search',
    icon: Search,
    hue: 'teal',
  },
  {
    id: 'jobs-companies',
    chord: 'c',
    label: 'Companies',
    href: '/jobs/companies',
    icon: Building2,
    hue: 'teal',
  },
];

const CAREER_WORKSPACE_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'jobs-resumes',
    chord: 'r',
    label: 'Résumés',
    href: '/jobs/resumes',
    aliases: ['/jobs/resume-parser', '/jobs/resume-parser/templates'],
    icon: FileText,
    hue: 'teal',
  },
  {
    id: 'jobs-pipeline',
    chord: 'p',
    label: 'Pipeline',
    href: '/jobs/pipeline',
    exact: true,
    icon: Kanban,
    hue: 'teal',
  },
  {
    id: 'jobs-inbox',
    chord: 'i',
    label: 'Inbox',
    href: '/jobs/pipeline/inbox',
    icon: Inbox,
    hue: 'teal',
  },
  {
    id: 'jobs-interviews',
    chord: 'v',
    label: 'Interviews',
    href: '/jobs/pipeline/interviews',
    icon: CalendarClock,
    hue: 'teal',
  },
  {
    id: 'jobs-scheduler',
    chord: 's',
    label: 'Scheduler',
    href: '/jobs/pipeline/scheduler',
    icon: CalendarCheck2,
    hue: 'amber',
  },
  {
    id: 'jobs-ai-apply',
    chord: 'a',
    label: 'AI Apply',
    href: '/jobs/apply/ai',
    icon: Bot,
    hue: 'indigo',
  },
  {
    id: 'jobs-writing-kit',
    chord: 'w',
    label: 'Writing Kit',
    href: '/jobs/apply/profile',
    icon: PenTool,
    hue: 'indigo',
  },
  {
    id: 'jobs-market',
    chord: 'm',
    label: 'Comp Lab',
    href: '/jobs/market',
    icon: Banknote,
    hue: 'teal',
  },
  {
    id: 'jobs-employer',
    chord: 'e',
    label: 'Employers',
    href: '/jobs/employer',
    icon: Building2,
    hue: 'indigo',
  },
  {
    id: 'jobs-work-search',
    chord: 'k',
    label: 'Work search',
    href: '/jobs/work-search',
    icon: Rocket,
    hue: 'teal',
  },
  {
    id: 'jobs-settings',
    chord: 't',
    label: 'Settings',
    href: '/jobs/settings',
    icon: Settings,
    hue: 'teal',
  },
];

function RailItemLink({
  item,
  collapsed,
  showTooltips,
  currentPath,
  onSelect,
}: {
  readonly item: TrackNavItem;
  readonly collapsed: boolean;
  readonly showTooltips: boolean;
  readonly currentPath: string;
  readonly onSelect: (href: string) => void;
}) {
  const Icon = item.icon;
  const exactForCourses = item.id === 'courses' && currentPath.startsWith('/learn/map/design');
  return (
    <SidebarTooltip
      label={item.label}
      shortcut={chordHint(item.chord)}
      enabled={showTooltips}
      expandedDelayMs={CHORD_HINT_DELAY_MS}
    >
      <UnifiedLink
        href={item.href}
        exact={Boolean(item.exact || exactForCourses)}
        alias={item.alias}
        aliases={item.aliases}
        isActive={item.isActive}
        hue={item.hue}
        onSelect={onSelect}
        className={collapsed ? 'w-8 justify-center px-0' : undefined}
      >
        <span aria-hidden="true" className="erp-chip size-5">
          <Icon className="size-4" strokeWidth={1.65} />
        </span>
        {collapsed ? (
          <span className="sr-only">{item.label}</span>
        ) : (
          <span className="truncate">{item.label}</span>
        )}
      </UnifiedLink>
    </SidebarTooltip>
  );
}

/**
 * Compact, context-aware Supabase-style sidebar mounted on Learn (`/learn/*`)
 * and Career (`/jobs/*`) routes: shows ONLY the active product's clean grouped
 * links, a top Product Switcher, a single compact `⌘K` search trigger, and a
 * bottom footer with Supabase Sidebar Control (`PanelLeftDashed`) + Help (`?`).
 */
export function TechPrepRail({
  collapsed,
  showTooltips = collapsed,
  showUtilityControls = true,
  isGuest,
  currentPath,
  navRef,
  learnSlot,
  modules,
  canViewPage,
  canOpenAdmin,
  canLaunchPlatformAdmin,
  sidebarBehavior = 'expandable',
  autoCollapsed = false,
  onChangeBehavior,
  onPopoverOpenChange,
  onNavigate,
  onSelect,
  onOpenPalette,
}: {
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly showUtilityControls?: boolean | undefined;
  readonly isGuest: boolean;
  readonly currentPath: string;
  readonly navRef: React.RefObject<HTMLElement | null>;
  readonly learnSlot: ReactNode;
  readonly modules: readonly PlatformModule[];
  readonly canViewPage: (
    module: PlatformModule,
    page: NonNullable<PlatformModule['pages']>[number],
  ) => boolean;
  readonly canOpenAdmin: boolean;
  readonly canLaunchPlatformAdmin: boolean;
  readonly sidebarBehavior?: SidebarBehavior | undefined;
  readonly autoCollapsed?: boolean | undefined;
  readonly onChangeBehavior?: ((next: SidebarBehavior) => void) | undefined;
  readonly onPopoverOpenChange?: ((open: boolean) => void) | undefined;
  readonly onNavigate?: (() => void) | undefined;
  readonly onSelect: (href: string) => void;
  readonly onOpenPalette?: (() => void) | undefined;
}) {
  const { config: siteConfig, configTrusted: siteConfigTrusted } = useSiteConfig();
  const erpEnabled = isExtendedFeatureFlagEnabled(siteConfig, 'erp', {
    configTrusted: siteConfigTrusted,
  });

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

  const isCareer = hasCareer && (currentPath === '/jobs' || currentPath.startsWith('/jobs/'));
  const coreLearnItems = hasLearn
    ? TECH_PREP_CORE_ITEMS.filter((item) => item.id !== 'full-stack' || hasTech)
    : [];
  const studyLearnItems = hasLearn ? TECH_PREP_STUDY_ITEMS : [];

  const activeSections: ReadonlyArray<{
    readonly id: string;
    readonly label: string;
    readonly items: readonly TrackNavItem[];
  }> = isCareer
    ? [
        { id: 'career-overview', label: 'Career', items: CAREER_OVERVIEW_ITEMS },
        { id: 'career-workspace', label: 'Job Workspace', items: CAREER_WORKSPACE_ITEMS },
      ]
    : [
        { id: 'tech-prep', label: 'Tech Prep', items: coreLearnItems },
        { id: 'study-hub', label: 'Practice & Memory', items: studyLearnItems },
      ].filter((section) => section.items.length > 0);
  const chords = activeSections.flatMap((section) =>
    section.items.map(({ chord, label, href }) => ({ key: chord, label, href })),
  );
  const { pending: chordPending } = useNavChords(chords);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <ErpChordHud pending={chordPending} chords={chords} />
      {(hasLearn || hasCareer) && (
        <ProductSwitcher
          activeProduct={isCareer ? 'jobs' : 'learn'}
          collapsed={collapsed}
          showTooltips={showTooltips}
          isGuest={isGuest}
          hasLearn={hasLearn}
          hasCareer={hasCareer}
          erpEnabled={erpEnabled}
          canOpenAdmin={canOpenAdmin}
          canLaunchPlatformAdmin={canLaunchPlatformAdmin}
          onSelect={onSelect}
          onOpenChange={onPopoverOpenChange}
        />
      )}
      {showUtilityControls && isGuest && (
        <GuestSignIn collapsed={collapsed} showTooltips={showTooltips} onNavigate={onNavigate} />
      )}

      {showUtilityControls && onOpenPalette && (
        <div
          className={cn(
            'erp-rail__tools flex shrink-0 px-2 pt-2',
            collapsed && 'justify-center px-0',
          )}
        >
          <SidebarTooltip
            label="Search & Jump to…"
            shortcut={shortcutHint('K')}
            enabled={showTooltips}
          >
            <button
              type="button"
              onClick={onOpenPalette}
              aria-label={collapsed ? `Jump to (${shortcutHint('K')})` : undefined}
              aria-keyshortcuts="Meta+K Control+K"
              className={cn(
                chromeText.xs,
                focusRing,
                RADIUS_CTRL,
                'erp-rail__command flex min-w-0 items-center gap-2 border border-border-control bg-field text-foreground-light transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-ink',
                collapsed ? 'size-8 justify-center px-0' : 'flex-1 px-2',
              )}
            >
              <Search aria-hidden="true" className="size-3.5 shrink-0" />
              {!collapsed && (
                <>
                  <span className="min-w-0 flex-1 truncate text-start">Jump to…</span>
                  <KeyboardShortcut keys={['Meta', 'K']} variant="pill" className="erp-kbd" />
                </>
              )}
            </button>
          </SidebarTooltip>
        </div>
      )}

      <nav
        ref={navRef}
        aria-label={isCareer ? 'Career navigation' : 'Tech Prep navigation'}
        className="erp-rail__nav flex min-h-0 flex-1 flex-col overflow-x-hidden overflow-y-auto overscroll-contain px-2 py-2"
      >
        {activeSections.map((section, index) => (
          <div key={section.id} className={index === 0 ? undefined : 'mt-1.5'}>
            {index > 0 && <hr aria-hidden="true" className="erp-rail__sep my-1.5" />}
            <ul
              aria-label={section.label}
              className={cn('flex flex-col gap-0.5', collapsed && 'items-center')}
            >
              {section.items.map((item) => (
                <li key={item.id} className={collapsed ? 'w-full' : undefined}>
                  <RailItemLink
                    item={item}
                    collapsed={collapsed}
                    showTooltips={showTooltips}
                    currentPath={currentPath}
                    onSelect={onSelect}
                  />
                </li>
              ))}
            </ul>
          </div>
        ))}

        {!isCareer && learnSlot && (
          <>
            <hr aria-hidden="true" className="erp-rail__sep my-2" />
            <LearnSectionSlot>{learnSlot}</LearnSectionSlot>
          </>
        )}
      </nav>

      <footer
        aria-label="Sidebar controls"
        className={cn(
          'erp-rail__foot flex shrink-0 items-center border-t border-border-default bg-dash-sidebar p-1.5',
          collapsed ? 'flex-col gap-1' : 'justify-between gap-1',
        )}
      >
        {onChangeBehavior ? (
          <SidebarControlMenu
            value={sidebarBehavior}
            onChange={onChangeBehavior}
            autoCollapsed={autoCollapsed}
            onOpenChange={onPopoverOpenChange}
          />
        ) : null}
        <ErpSidebarHelpPopover
          collapsed={collapsed}
          showTooltips={showTooltips}
          onNavigate={onNavigate}
          onOpenChange={onPopoverOpenChange}
        />
      </footer>
    </div>
  );
}
