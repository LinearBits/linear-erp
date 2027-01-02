import {
  Code2Icon,
  CpuIcon,
  FactoryIcon,
  LayersIcon,
  LayoutGridIcon,
  Settings2Icon,
  type LucideIcon,
} from 'lucide-react';

export const DOC_GROUPS = ['Linear ERP'] as const;
export type DocGroup = (typeof DOC_GROUPS)[number];

export interface DocSection {
  /** Folder under `content/docs` (one sidebar tree each). */
  readonly id: string;
  readonly label: string;
  readonly group: DocGroup;
  readonly blurb: string;
  readonly icon: LucideIcon;
}

/** The library's sections, in sidebar and grid order. */
export const DOC_SECTIONS: readonly DocSection[] = [
  {
    id: 'linear-erp',
    label: 'Architecture & modules',
    group: 'Linear ERP',
    blurb:
      'Go modular-monolith architecture, every backend module (all 56 plugins and allimports), and React frontend architecture.',
    icon: FactoryIcon,
  },
  {
    id: 'erp-suites',
    label: 'Business suites & flows',
    group: 'Linear ERP',
    blurb:
      'The eight composable suites, cross-suite capability contracts, record hooks, and end-to-end operational flows.',
    icon: LayersIcon,
  },
  {
    id: 'api-reference',
    label: 'API, entities & rules',
    group: 'Linear ERP',
    blurb:
      'HTTP routes, 200 entities, 639 business functions, 37 built-in business rules, RBAC aliases, and domain events.',
    icon: Code2Icon,
  },
  {
    id: 'frontend-apps',
    label: 'Frontend apps & studios',
    group: 'Linear ERP',
    blurb:
      'Workspace shell, entity surfaces and presets, PriceTag Studio, Developer tools, Document templates, and public portals.',
    icon: LayoutGridIcon,
  },
  {
    id: 'operations',
    label: 'Setup, config & operations',
    group: 'Linear ERP',
    blurb:
      'Local workspace setup, environment configuration, RLS tenancy, audit log archival, backups, erasure, and CI checks.',
    icon: Settings2Icon,
  },
  {
    id: 'ecosystem',
    label: 'Add-ons & ML service',
    group: 'Linear ERP',
    blurb:
      'Data add-ons (13 industry packs, 255 label templates, Egypt locale) and the 34-task Python ERP ML service.',
    icon: CpuIcon,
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

/**
 * Legacy stub module pages removed when consolidating docs around the 56 real backend
 * plugin modules (`null` redirects to the library home; a string redirects to that doc id).
 */
const RETIRED_DOC_REDIRECTS: Readonly<Record<string, string | null>> = {
  'linear-erp/backend/modules/api': 'api-reference/http-api-surface',
  'linear-erp/backend/modules/campaigns': 'linear-erp/backend/modules/customers',
  'linear-erp/backend/modules/cash': 'linear-erp/backend/modules/pos',
  'linear-erp/backend/modules/crm': 'linear-erp/backend/modules/customers',
  'linear-erp/backend/modules/delivery': 'linear-erp/backend/modules/sales',
  'linear-erp/backend/modules/depreciation': 'linear-erp/backend/modules/assets',
  'linear-erp/backend/modules/drivers': 'linear-erp/backend/modules/pos',
  'linear-erp/backend/modules/ecommerce': 'linear-erp/backend/modules/sales',
  'linear-erp/backend/modules/expenses': 'linear-erp/backend/modules/finance',
  'linear-erp/backend/modules/fleet': 'linear-erp/backend/modules/assets',
  'linear-erp/backend/modules/integrations': 'linear-erp/backend/modules/system',
  'linear-erp/backend/modules/kitchen': 'linear-erp/backend/modules/pos',
  'linear-erp/backend/modules/maintenance': 'linear-erp/backend/modules/assets',
  'linear-erp/backend/modules/manufacturing': 'linear-erp/backend/modules/inventory',
  'linear-erp/backend/modules/mrm': 'linear-erp/backend/modules/purchasing',
  'linear-erp/backend/modules/payments': 'linear-erp/backend/modules/finance',
  'linear-erp/backend/modules/pgmeta': 'linear-erp/backend/modules/observability',
  'linear-erp/backend/modules/platformstatus': 'linear-erp/backend/modules/platformadmin',
  'linear-erp/backend/modules/plm': 'linear-erp/backend/modules/catalog',
  'linear-erp/backend/modules/portal': 'linear-erp/backend/modules/knowledge',
  'linear-erp/backend/modules/quality': 'linear-erp/backend/modules/receiving',
  'linear-erp/backend/modules/safety': 'linear-erp/backend/modules/hr',
  'linear-erp/backend/modules/shipping': 'linear-erp/backend/modules/sales',
  'linear-erp/backend/modules/storage': 'linear-erp/backend/modules/attachments',
  'linear-erp/backend/modules/surveys': 'linear-erp/backend/modules/customers',
  'linear-erp/backend/modules/test': null,
  'linear-erp/backend/modules/wms': 'linear-erp/backend/modules/inventory',
};

export function isRetiredDoc(id: string): boolean {
  return RETIRED_SECTIONS.has(id.split('/')[0] ?? '') || id in RETIRED_DOC_REDIRECTS;
}

/**
 * Returns the replacement doc id for a retired doc, `null` when it should go to
 * the docs library home, or `undefined` when `id` is not a retired path.
 */
export function retiredDocTarget(id: string): string | null | undefined {
  if (RETIRED_SECTIONS.has(id.split('/')[0] ?? '')) return null;
  if (id in RETIRED_DOC_REDIRECTS) return RETIRED_DOC_REDIRECTS[id] ?? null;
  return undefined;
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
