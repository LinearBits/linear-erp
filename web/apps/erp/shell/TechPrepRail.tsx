import type { ReactNode } from 'react';
import { BriefcaseIcon, FileTextIcon, HomeIcon, KanbanIcon, SearchIcon } from 'lucide-react';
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
import { useLearnHeaderDestinations } from '@/shell/learnHeaderDestinations';
import { useNavRegistry } from '@/shell/navRegistryContext';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { ErpChordHud } from './ErpChordHud';
import { GuestSignIn } from './GuestSignIn';
import { ErpSidebarHelpPopover } from './ErpSidebarHelpPopover';
import { LearnSectionSlot, RailLink } from './ErpSidebarLinks';
import { learnRailBesideHeader, visibleLearnRail } from './learnRail';
import { ProductSwitcher } from './ProductSwitcher';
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
  const isCareer = hasCareer && (currentPath === '/jobs' || currentPath.startsWith('/jobs/'));
  const registry = useNavRegistry();
  const headerIds = useLearnHeaderDestinations();
  const learnSections =
    !isCareer && hasLearn
      ? visibleLearnRail({ modules: prepModules, canViewPage, isGuest, registry })
      : [];

  const activeSections: ReadonlyArray<{
    readonly id: string;
    readonly label: string;
    readonly hideLabel?: boolean | undefined;
    readonly items: readonly (TrackNavItem & { readonly locked?: boolean })[];
  }> = isCareer
    ? [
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
      ]
    : learnRailBesideHeader(learnSections, headerIds);
  const chords = (isCareer ? activeSections : learnSections).flatMap((section) =>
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
