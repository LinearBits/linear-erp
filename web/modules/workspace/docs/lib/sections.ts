import { FactoryIcon, type LucideIcon } from 'lucide-react';

export const DOC_GROUPS = ['Linear ERP'] as const;
export type DocGroup = (typeof DOC_GROUPS)[number];

export interface DocSection {
  /** Folder under `content/docs` (one Docusaurus sidebar each). */
  readonly id: string;
  readonly label: string;
  readonly group: DocGroup;
  readonly blurb: string;
  readonly icon: LucideIcon;
}

/** The library's sections, in sidebar order. */
export const DOC_SECTIONS: readonly DocSection[] = [
  {
    id: 'linear-erp',
    label: 'Architecture & modules',
    group: 'Linear ERP',
    blurb:
      'The Go modular-monolith ERP: backend and frontend architecture and every backend module.',
    icon: FactoryIcon,
  },
];

/**
 * Sections the library used to carry. They repeated the platform's own guides, which live in
 * each repository's `docs/` folder, so their old addresses open the library home instead.
 */
const RETIRED_SECTIONS: ReadonlySet<string> = new Set([
  'getting-started',
  'linear-apps',
  'linear-asset',
  'linear-asset-platform',
  'linear-company',
  'linear-memory-2d',
  'linear-ml-python',
  'linear-pad',
  'linear-tools',
  'linear-trading',
]);

export function isRetiredDoc(id: string): boolean {
  return RETIRED_SECTIONS.has(id.split('/')[0] ?? '');
}

const SECTIONS_BY_GROUP = new Map<DocGroup, readonly DocSection[]>(
  DOC_GROUPS.map((group) => [group, DOC_SECTIONS.filter((section) => section.group === group)]),
);

/** The sections under one navbar group, in navbar order. */
export function sectionsIn(group: DocGroup): readonly DocSection[] {
  return SECTIONS_BY_GROUP.get(group) ?? [];
}

export function sectionById(id: string): DocSection | undefined {
  return DOC_SECTIONS.find((section) => section.id === id);
}

export const DEFAULT_DOC_ID = 'linear-erp/backend/intro';
