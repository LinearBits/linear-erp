import { useEffect, useState, type ReactNode } from 'react';
import { BriefcaseIcon, FileTextIcon, HomeIcon, KanbanIcon, SearchIcon } from 'lucide-react';
import {
  SidebarControlMenu,
  SidebarFrame,
  SidebarGroup,
  type SidebarBehavior,
} from '@linearbits/sdk/ui';
import { useSidebarPulseHostSetter } from '@/shell/AppHeaderContext';
import { useLearnHeaderDestinations } from '@/shell/learnHeaderDestinations';
import { useNavRegistry } from '@/shell/navRegistryContext';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { ErpChordHud } from './ErpChordHud';
import { GuestSignIn } from './GuestSignIn';
import { ErpSidebarHelpPopover } from './ErpSidebarHelpPopover';
import { LearnSectionSlot, RailLink } from './ErpSidebarLinks';
import { learnRailBesideHeader, visibleLearnRail } from './learnRail';
import { RailSearch, useRailSearch } from './RailSearch';
import type { TrackNavItem } from './railTypes';
import { useNavChords } from './useNavChords';

/**
 * The Jobs rail lists areas, not pages: the tab row under the Jobs header
 * (`JobsAreaTabs` in linear-job) lists the pages of the area you are in.
 */
const CAREER_AREA_ITEMS: readonly TrackNavItem[] = [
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
    aliases: ['/jobs/work-search'],
    icon: KanbanIcon,
    hue: 'teal',
  },
  {
    id: 'jobs-search',
    chord: 'f',
    label: 'Find jobs',
    href: '/jobs/search',
    aliases: ['/jobs/companies', '/jobs/market'],
    icon: SearchIcon,
    hue: 'teal',
  },
  {
    id: 'jobs-apply-kit',
    chord: 'a',
    label: 'Apply Kit',
    href: '/jobs/resumes',
    aliases: ['/jobs/apply', '/jobs/resume-parser'],
    icon: FileTextIcon,
    hue: 'indigo',
  },
];

const CAREER_MORE_ITEMS: readonly TrackNavItem[] = [
  {
    id: 'jobs-employer',
    chord: 'e',
    label: 'Hiring',
    href: '/jobs/employer',
    icon: BriefcaseIcon,
    hue: 'indigo',
  },
];

/**
 * Compact, context-aware Supabase-style sidebar mounted on Learn (`/learn/*`)
 * and Career (`/jobs/*`) routes: keeps only the active product's clean grouped
 * links (product switching lives in the header 9-dots launcher), an inline
 * filter on Jobs (Learn carries `LearnPageFinder`), and a bottom footer with
 * Sidebar Control (`PanelLeftDashed`) + Help (`?`).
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
  sidebarBehavior = 'expandable',
  autoCollapsed = false,
  onChangeBehavior,
  onPopoverOpenChange,
  onNavigate,
  onSelect,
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
  readonly canOpenAdmin?: boolean | undefined;
  readonly canLaunchPlatformAdmin?: boolean | undefined;
  readonly sidebarBehavior?: SidebarBehavior | undefined;
  readonly autoCollapsed?: boolean | undefined;
  readonly onChangeBehavior?: ((next: SidebarBehavior) => void) | undefined;
  readonly onPopoverOpenChange?: ((open: boolean) => void) | undefined;
  readonly onNavigate?: (() => void) | undefined;
  readonly onSelect: (href: string) => void;
  readonly onOpenPalette?: (() => void) | undefined;
}) {
  const [query, setQuery] = useState('');
  const setPulseHost = useSidebarPulseHostSetter();
  const [pulseNode, setPulseNode] = useState<HTMLDivElement | null>(null);
  useEffect(() => {
    if (!setPulseHost) return undefined;
    setPulseHost(collapsed ? null : pulseNode);
    return () => setPulseHost(null);
  }, [collapsed, pulseNode, setPulseHost]);
  const { searchProps } = useRailSearch(navRef, query, setQuery);
  const prepModules = modules.filter((m) => m.category === 'Learning' || m.category === 'Career');
  const hasLearn = prepModules.some((m) => m.category === 'Learning');
  const hasCareer = prepModules.some((m) => m.category === 'Career');
  const isCareer = hasCareer && (currentPath === '/jobs' || currentPath.startsWith('/jobs/'));
  const registry = useNavRegistry();
  const headerIds = useLearnHeaderDestinations();
  const learnSections =
    !isCareer && hasLearn
      ? visibleLearnRail({ modules: prepModules, canViewPage, isGuest, registry })
      : [];

  const needle = collapsed ? '' : query.trim().toLowerCase();
  const careerSections = [
    {
      id: 'career-areas',
      label: 'Job search',
      items: CAREER_AREA_ITEMS,
    },
    {
      id: 'career-more',
      label: 'Recruiting',
      items: CAREER_MORE_ITEMS,
    },
  ];
  const activeSections: ReadonlyArray<{
    readonly id: string;
    readonly label: string;
    readonly hideLabel?: boolean | undefined;
    readonly items: readonly (TrackNavItem & { readonly locked?: boolean })[];
  }> = isCareer
    ? needle
      ? careerSections
          .map((section) => ({
            ...section,
            items: section.items.filter((item) => item.label.toLowerCase().includes(needle)),
          }))
          .filter((section) => section.items.length > 0)
      : careerSections
    : learnRailBesideHeader(learnSections, headerIds);
  const chords = (isCareer ? careerSections : learnSections).flatMap((section) =>
    section.items.map(({ chord, label, href }) => ({ key: chord, label, href })),
  );
  if (isCareer) chords.push({ key: 't', label: 'Settings', href: '/jobs/settings' });
  const { pending: chordPending } = useNavChords(chords);

  return (
    <>
      <ErpChordHud pending={chordPending} chords={chords} />
      <SidebarFrame
        collapsed={collapsed}
        label={isCareer ? 'Career navigation' : 'Tech Prep navigation'}
        navRef={navRef}
        header={
          showUtilityControls && isGuest ? (
            <GuestSignIn
              collapsed={collapsed}
              showTooltips={showTooltips}
              onNavigate={onNavigate}
            />
          ) : undefined
        }
        tools={
          isCareer && !collapsed ? (
            <RailSearch {...searchProps} label="Filter areas" placeholder="Filter areas…" />
          ) : null
        }
        belowNav={
          !collapsed && setPulseHost ? (
            <div ref={setPulseNode} className="empty:hidden" />
          ) : undefined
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
        {isCareer && needle && activeSections.length === 0 ? (
          <p role="status" className="break-words px-2 py-3 text-xs text-ink3">
            No area matches “{query.trim()}”.
          </p>
        ) : (
          activeSections.map((section) => (
            <SidebarGroup
              key={section.id}
              label={section.label}
              collapsed={collapsed}
              hideLabel={section.hideLabel}
            >
              <ul aria-label={section.label} className="flex flex-col gap-0.5">
                {section.items.map((item) => (
                  <li key={item.id}>
                    <RailLink
                      label={item.label}
                      icon={item.icon}
                      chord={item.chord}
                      href={item.href}
                      exact={item.exact}
                      locked={item.locked}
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
          ))
        )}

        {!isCareer && learnSlot && (
          <SidebarGroup label="Courses & tracks" collapsed={collapsed} hideLabel>
            <LearnSectionSlot>{learnSlot}</LearnSectionSlot>
          </SidebarGroup>
        )}
      </SidebarFrame>
    </>
  );
}
