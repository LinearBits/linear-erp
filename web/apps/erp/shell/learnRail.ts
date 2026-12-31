import {
  BadgeCheckIcon,
  BarChart3Icon,
  BrainIcon,
  Building2Icon,
  Code2Icon,
  CpuIcon,
  Gamepad2Icon,
  GraduationCapIcon,
  HomeIcon,
  ListChecksIcon,
  NetworkIcon,
  NotebookPenIcon,
} from 'lucide-react';
import type { NavItem, NavRegistry } from '@/lib/chrome/navTypes';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import type { TrackNavItem } from './railTypes';

interface LearnRailItem extends TrackNavItem {
  /** Module page whose feature flag and access rule decide whether the row shows. */
  readonly page?: string | undefined;
  /** Nav registry entry that knows whether the viewer's plan holds the page. */
  readonly navId?: string | undefined;
  /** Registry destination for the same page when its rail ID differs. */
  readonly headerId?: string | undefined;
  readonly signedInOnly?: boolean | undefined;
}

interface LearnRailGroup {
  readonly id: string;
  readonly label: string;
  /** The first group needs no heading: it is the way home. */
  readonly hideLabel?: boolean | undefined;
  readonly items: readonly LearnRailItem[];
}

interface VisibleLearnRailGroup extends Omit<LearnRailGroup, 'items'> {
  readonly items: readonly (LearnRailItem & { readonly locked: boolean })[];
}

const MEMORY_ROOTS = [
  '/learn/memory',
  '/learn/memory-rooms',
  '/learn/memory-language',
  '/learn/mind-maps',
  '/learn/scenes',
  '/learn/memory-alphabet',
];

function cleanRailPath(pathname: string): string {
  const clean = pathname.split(/[?#]/)[0] ?? '/';
  return clean.length > 1 && clean.endsWith('/') ? clean.slice(0, -1) : clean || '/';
}

function isUnder(path: string, root: string): boolean {
  return path === root || path.startsWith(`${root}/`);
}

function isCompanyPrepActive(pathname: string, search: string): boolean {
  const path = cleanRailPath(pathname);
  if (isUnder(path, '/company-prep')) return true;
  if (path !== '/learn/plans') return false;
  const params = new URLSearchParams(search);
  if (params.has('company')) return true;
  const view = params.get('practiceView');
  return view === 'companies' || view === null;
}

function isPlansActive(pathname: string, search: string): boolean {
  return isUnder(cleanRailPath(pathname), '/learn/plans') && !isCompanyPrepActive(pathname, search);
}

function isMemoryActive(pathname: string): boolean {
  const path = cleanRailPath(pathname);
  return MEMORY_ROOTS.some((root) => isUnder(path, root));
}

/** Tech Prep's rail: every Learn page a learner opens on purpose, once. */
const LEARN_RAIL_GROUPS: readonly LearnRailGroup[] = [
  {
    id: 'learn-home',
    label: 'Home',
    hideLabel: true,
    items: [
      {
        id: 'dashboard',
        headerId: 'my-learning',
        chord: 'h',
        label: 'Dashboard',
        href: '/learn',
        exact: true,
        icon: HomeIcon,
        hue: 'teal',
      },
    ],
  },
  {
    id: 'learn-study',
    label: 'Study spaces',
    items: [
      {
        id: 'courses',
        chord: 'c',
        label: 'Courses',
        href: '/learn/map',
        isActive: (pathname) => {
          const path = cleanRailPath(pathname);
          return isUnder(path, '/learn/map') && !isUnder(path, '/learn/map/design');
        },
        icon: GraduationCapIcon,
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
      {
        id: 'full-stack',
        headerId: 'tech',
        chord: 'f',
        label: 'Full-Stack Hub',
        href: '/learn/tech',
        page: '/learn/tech',
        icon: CpuIcon,
        hue: 'cyan',
      },
      {
        id: 'memory-system',
        headerId: 'memory',
        chord: 'm',
        label: 'Memory System',
        href: '/learn/memory',
        page: '/learn/memory',
        isActive: isMemoryActive,
        icon: BrainIcon,
        hue: 'purple',
      },
    ],
  },
  {
    id: 'learn-practice',
    label: 'Practice',
    items: [
      {
        id: 'plans',
        chord: 'l',
        label: 'Plans',
        href: '/learn/plans?practiceView=sets',
        page: '/learn/plans',
        navId: 'plans',
        isActive: isPlansActive,
        icon: ListChecksIcon,
        hue: 'teal',
      },
      {
        id: 'company-prep',
        chord: 'o',
        label: 'Company Prep',
        href: '/learn/plans?practiceView=companies',
        page: '/learn/plans',
        navId: 'plans',
        isActive: isCompanyPrepActive,
        icon: Building2Icon,
        hue: 'indigo',
      },
      {
        id: 'dojos',
        headerId: 'dojo',
        chord: 'd',
        label: 'Game Dojos',
        href: '/learn/dojo',
        page: '/learn/dojo',
        navId: 'dojo',
        icon: Gamepad2Icon,
        hue: 'teal',
      },
      {
        id: 'scratch',
        chord: 'n',
        label: 'My Scratch',
        href: '/learn/scratch',
        page: '/learn/scratch',
        icon: NotebookPenIcon,
        hue: 'cyan',
        signedInOnly: true,
      },
    ],
  },
  {
    id: 'learn-progress',
    label: 'Progress',
    items: [
      {
        id: 'analytics',
        chord: 'a',
        label: 'Analytics',
        href: '/learn/analytics',
        page: '/learn/analytics',
        icon: BarChart3Icon,
        hue: 'teal',
        signedInOnly: true,
      },
      {
        id: 'certifications',
        chord: 'e',
        label: 'Certifications',
        href: '/learn/certifications',
        page: '/learn/certifications',
        icon: BadgeCheckIcon,
        hue: 'indigo',
      },
    ],
  },
];

function isPlanLocked(items: readonly NavItem[], id: string): boolean {
  return items.some(
    (item) => (item.id === id && item.planLocked === true) || isPlanLocked(item.menu ?? [], id),
  );
}

/** The groups this viewer sees; a page the plan lacks stays listed with its lock. */
export function visibleLearnRail({
  modules,
  canViewPage,
  isGuest,
  registry,
}: {
  readonly modules: readonly ErpModuleMenu[];
  readonly canViewPage: (
    module: ErpModuleMenu,
    page: NonNullable<ErpModuleMenu['pages']>[number],
  ) => boolean;
  readonly isGuest: boolean;
  readonly registry: Pick<NavRegistry, 'primary'>;
}): readonly VisibleLearnRailGroup[] {
  const open = new Set(
    modules.flatMap((module) =>
      (module.pages ?? []).flatMap((page) =>
        page.href && canViewPage(module, page) ? [page.href] : [],
      ),
    ),
  );
  return LEARN_RAIL_GROUPS.map((group) => ({
    ...group,
    items: group.items
      .filter((item) => !(item.signedInOnly && isGuest) && (!item.page || open.has(item.page)))
      .map((item) => ({
        ...item,
        locked: item.navId !== undefined && isPlanLocked(registry.primary, item.navId),
      })),
  })).filter((group) => group.items.length > 0);
}

export function learnRailBesideHeader(
  groups: readonly VisibleLearnRailGroup[],
  headerIds: ReadonlySet<string>,
): readonly VisibleLearnRailGroup[] {
  if (!headerIds.size) return groups;
  return groups
    .map((group) => ({
      ...group,
      items: group.items.filter((item) => !headerIds.has(item.headerId ?? item.id)),
    }))
    .filter((group) => group.items.length > 0);
}
