import type { ReactNode } from 'react';
import {
  BanknoteIcon,
  BellRingIcon,
  BotIcon,
  BrainIcon,
  BriefcaseIcon,
  Building2Icon,
  CalendarCheck2Icon,
  CalendarClockIcon,
  Code2Icon,
  CompassIcon,
  CpuIcon,
  FileTextIcon,
  HomeIcon,
  InboxIcon,
  KanbanIcon,
  ListChecksIcon,
  NetworkIcon,
  PenToolIcon,
  SearchIcon,
  SettingsIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  SidebarCommandButton,
  SidebarControlMenu,
  SidebarFrame,
  SidebarGroup,
  type SidebarBehavior,
} from '@linearbits/sdk/ui';
import { isExtendedFeatureFlagEnabled } from '@/lib/featureFlags';
import { shortcutHint } from '@/lib/utils/keyboard';
import { useSiteConfig } from '@/platform/config/siteConfigContext';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { ErpChordHud } from './ErpChordHud';
import { GuestSignIn } from './GuestSignIn';
import { ErpSidebarHelpPopover } from './ErpSidebarHelpPopover';
import { LearnSectionSlot, RailLink } from './ErpSidebarLinks';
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
    icon: HomeIcon,
    hue: 'teal',
  },
  {
    id: 'full-stack',
    chord: 'f',
    label: 'Full-Stack Hub',
    href: '/learn/tech',
    icon: CpuIcon,
    hue: 'cyan',
  },
  {
    id: 'dsa-studio',
    chord: 'p',
    label: 'DSA & Coding',
    href: '/learn/studio',
    alias: '/workspace',
    icon: Code2Icon,
    hue: 'cyan',
  },
  {
    id: 'system-design',
    chord: 's',
    label: 'System Design',
    href: '/learn/map/design',
    icon: NetworkIcon,
    hue: 'indigo',
  },
];

const TECH_PREP_STUDY_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'courses',
    chord: 'c',
    label: 'Courses',
    href: '/learn/map',
    icon: CompassIcon,
    hue: 'cyan',
  },
  {
    id: 'company-prep',
    chord: 'o',
    label: 'Company Prep',
    href: '/learn/plans?practiceView=companies',
    alias: '/company-prep',
    isActive: isCompanyPrepActive,
    icon: Building2Icon,
    hue: 'indigo',
  },
  {
    id: 'plans-dojos',
    chord: 'l',
    label: 'Plans & Dojos',
    href: '/learn/plans?practiceView=sets',
    aliases: ['/learn/dojo', '/learn/dojo/duel', '/learn/dojo/quiz'],
    isActive: isPlansDojosActive,
    icon: ListChecksIcon,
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
    icon: BrainIcon,
    hue: 'purple',
  },
];

const CAREER_TRACK_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'jobs-home',
    chord: 'h',
    label: 'Home',
    href: '/jobs',
    exact: true,
    icon: HomeIcon,
    hue: 'teal',
  },
  {
    id: 'jobs-pipeline',
    chord: 'p',
    label: 'Pipeline',
    href: '/jobs/pipeline',
    exact: true,
    icon: KanbanIcon,
    hue: 'teal',
  },
  {
    id: 'jobs-follow-ups',
    chord: 'u',
    label: 'Follow-ups',
    href: '/jobs/pipeline/follow-ups',
    icon: BellRingIcon,
    hue: 'teal',
  },
  {
    id: 'jobs-inbox',
    chord: 'i',
    label: 'Inbox',
    href: '/jobs/pipeline/inbox',
    icon: InboxIcon,
    hue: 'teal',
  },
  {
    id: 'jobs-interviews',
    chord: 'v',
    label: 'Interviews',
    href: '/jobs/pipeline/interviews',
    icon: CalendarClockIcon,
    hue: 'teal',
  },
  {
    id: 'jobs-scheduler',
    chord: 's',
    label: 'Scheduler',
    href: '/jobs/pipeline/scheduler',
    icon: CalendarCheck2Icon,
    hue: 'amber',
  },
  {
    id: 'jobs-work-search',
    chord: 'k',
    label: 'Work search',
    href: '/jobs/work-search',
    icon: ListChecksIcon,
    hue: 'teal',
  },
];

const CAREER_FIND_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'jobs-search',
    chord: 'f',
    label: 'Find jobs',
    href: '/jobs/search',
    icon: SearchIcon,
    hue: 'teal',
  },
  {
    id: 'jobs-companies',
    chord: 'c',
    label: 'Companies',
    href: '/jobs/companies',
    icon: Building2Icon,
    hue: 'teal',
  },
  {
    id: 'jobs-market',
    chord: 'm',
    label: 'Comp Lab',
    href: '/jobs/market',
    icon: BanknoteIcon,
    hue: 'teal',
  },
];

const CAREER_APPLY_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'jobs-resumes',
    chord: 'r',
    label: 'Résumés',
    href: '/jobs/resumes',
    aliases: ['/jobs/resume-parser', '/jobs/resume-parser/templates'],
    icon: FileTextIcon,
    hue: 'teal',
  },
  {
    id: 'jobs-ai-apply',
    chord: 'a',
    label: 'AI Apply',
    href: '/jobs/apply/ai',
    icon: BotIcon,
    hue: 'indigo',
  },
  {
    id: 'jobs-writing-kit',
    chord: 'w',
    label: 'Writing Kit',
    href: '/jobs/apply/profile',
    icon: PenToolIcon,
    hue: 'indigo',
  },
];

const CAREER_MORE_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'jobs-employer',
    chord: 'e',
    label: 'Employers',
    href: '/jobs/employer',
    icon: BriefcaseIcon,
    hue: 'indigo',
  },
  {
    id: 'jobs-settings',
    chord: 't',
    label: 'Settings',
    href: '/jobs/settings',
    icon: SettingsIcon,
    hue: 'teal',
  },
];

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
  readonly modules: readonly ErpModuleMenu[];
  readonly canViewPage: (
    module: ErpModuleMenu,
    page: NonNullable<ErpModuleMenu['pages']>[number],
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
        { id: 'career-track', label: 'Your job search', items: CAREER_TRACK_ITEMS },
        { id: 'career-find', label: 'Find jobs', items: CAREER_FIND_ITEMS },
        { id: 'career-apply', label: 'Apply', items: CAREER_APPLY_ITEMS },
        { id: 'career-more', label: 'Employers and settings', items: CAREER_MORE_ITEMS },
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
    <>
      <ErpChordHud pending={chordPending} chords={chords} />
      <SidebarFrame
        collapsed={collapsed}
        label={isCareer ? 'Career navigation' : 'Tech Prep navigation'}
        navRef={navRef}
        header={
          <>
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
              <GuestSignIn
                collapsed={collapsed}
                showTooltips={showTooltips}
                onNavigate={onNavigate}
              />
            )}
          </>
        }
        tools={
          showUtilityControls && onOpenPalette ? (
            <SidebarCommandButton
              collapsed={collapsed}
              showTooltip={showTooltips}
              onOpen={onOpenPalette}
              shortcut={shortcutHint('K')}
            />
          ) : null
        }
        footer={
          <>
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
          </>
        }
      >
        {activeSections.map((section) => (
          <SidebarGroup key={section.id} label={section.label} collapsed={collapsed} hideLabel>
            <ul aria-label={section.label} className="flex flex-col gap-0.5">
              {section.items.map((item) => (
                <li key={item.id}>
                  <RailLink
                    label={item.label}
                    icon={item.icon}
                    chord={item.chord}
                    href={item.href}
                    exact={Boolean(
                      item.exact ||
                      (item.id === 'courses' && currentPath.startsWith('/learn/map/design')),
                    )}
                    alias={item.alias}
                    aliases={item.aliases}
                    isActive={item.isActive}
                    hue={item.hue}
                    collapsed={collapsed}
                    showTooltips={showTooltips}
                    onSelect={onSelect}
                  />
                </li>
              ))}
            </ul>
          </SidebarGroup>
        ))}

        {!isCareer && learnSlot && (
          <SidebarGroup label="Courses & tracks" collapsed={collapsed} hideLabel>
            <LearnSectionSlot>{learnSlot}</LearnSectionSlot>
          </SidebarGroup>
        )}
      </SidebarFrame>
    </>
  );
}
