import { readdirSync, readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
  areBackendCodesEnabled,
  ERP_SUITE_METADATA,
  ERP_SUITES,
  moduleBackendCodes,
  moduleSuite,
  parseErpSuitesProfile,
  PLATFORM_CATEGORIES,
} from '@linearbits/sdk';
import { FEATURE_FLAG_KEYS } from '@/lib/featureFlags';
import { getExtendedFeatureFlags } from '@/lib/featureFlags/extensions';
import { isLegacyLearnPathname, pagePath, parsePageFromPathname } from '@/lib/navigation/appRoute';
import { JOBS_LINK_PATHS, jobsLink, type JobsLinkPage } from '@/lib/navigation/jobsRoute';
import { ERP_PATHS } from '@erp/erpPaths';
import { isFilterable } from '@erp/kit/filterFields';
import { isSortable } from '@erp/kit/sortFields';
import { filterErpModulesBySuites, isErpModuleEnabled, mergeErpModules } from './moduleMenu';
import { ERP_ALL_MODULES, ERP_MODULES, moduleNeedsErpRuntime } from './moduleRegistry';

const JOBS_HREFS = new Set(Object.keys(JOBS_LINK_PATHS).map((k) => jobsLink(k as JobsLinkPage)));
const MEMORY_HUB_HREFS = new Set([
  '/learn/memory',
  '/learn/memory/rooms',
  '/learn/memory/worlds',
  '/learn/memory/recall',
  '/learn/memory/recall?view=alphabet',
  '/learn/memory/code-to-pattern',
]);
const MERGED_LEARN_SUBHREFS = new Set([
  '/learn/plans?practiceView=companies',
  '/learn/dojo/duel',
  '/learn/dojo/quiz',
  '/interviews/scheduling',
]);

function appLinkedPages() {
  return ERP_ALL_MODULES.flatMap((module) =>
    (module.pages ?? []).flatMap((page) => (page.href ? [{ module, page }] : [])),
  );
}

const erpRoot = new URL('../../../../backend/', import.meta.url);
const schemas = (
  JSON.parse(readFileSync(new URL('docs/entity-schemas.json', erpRoot), 'utf8')) as {
    schemas: Record<string, { properties?: Record<string, unknown> }>;
  }
).schemas;
const moduleCodesGo = readFileSync(
  new URL('internal/platform/pluginkit/module_codes.go', erpRoot),
  'utf8',
);
const knownCodes = new Set<string>([
  ...readdirSync(new URL('internal/modules/', erpRoot), { withFileTypes: true })
    .filter((d) => d.isDirectory() && d.name !== 'allimports')
    .map((d) => d.name),
  ...[...moduleCodesGo.matchAll(/"([a-z_]+)":\s+"([a-z_]+)"/g)].flatMap((m) => [m[1]!, m[2]!]),
]);

function schemaFor(entity: string) {
  const key = `Entity_${entity.charAt(0).toUpperCase()}${entity.slice(1).toLowerCase()}`;
  return schemas[key];
}

describe('ERP module registry', () => {
  it('points record and create pages at pages of the same module', () => {
    for (const module of ERP_MODULES) {
      const paths = new Set((module.pages ?? []).map((p) => p.path));
      for (const surface of module.entities ?? []) {
        for (const page of [surface.recordPage, surface.createPage]) {
          if (page !== undefined)
            expect(paths, `${module.id}/${surface.id} → ${page}`).toContain(page.split('?', 1)[0]);
        }
      }
    }
  });

  it('has unique module ids in known categories and valid suites synchronized with backend catalog', () => {
    const ids = ERP_ALL_MODULES.map((m) => m.id);
    expect(new Set(ids).size).toBe(ids.length);
    for (const module of ERP_ALL_MODULES) {
      expect(PLATFORM_CATEGORIES).toContain(module.category);
      expect(ERP_SUITES).toContain(moduleSuite(module));
    }
    const catalogGo = readFileSync(new URL('internal/suites/catalog.go', erpRoot), 'utf8');
    for (const suite of ERP_SUITES) {
      expect(catalogGo).toContain(`"${ERP_SUITE_METADATA[suite].backendId}"`);
      expect(catalogGo).toContain(`Schema: "${ERP_SUITE_METADATA[suite].schema}"`);
    }
  });

  it('filters ERP modules by VITE_ERP_SUITES profile while always retaining kernel', () => {
    const commerce = parseErpSuitesProfile('commerce');
    expect(commerce.has('kernel')).toBe(true);
    expect(commerce.has('commerce')).toBe(true);
    expect(commerce.has('people')).toBe(false);

    const filtered = filterErpModulesBySuites(ERP_ALL_MODULES, commerce);
    expect(filtered.some((m) => m.id === 'access' && m.suite === 'kernel')).toBe(true);
    expect(filtered.some((m) => m.id === 'sales' && m.suite === 'commerce')).toBe(true);
    expect(filtered.some((m) => m.id === 'hr')).toBe(false);

    const crmOpsAlias = parseErpSuitesProfile('crmops');
    expect(crmOpsAlias.has('crm-ops')).toBe(true);
    expect(crmOpsAlias.has('kernel')).toBe(true);

    expect(() => parseErpSuitesProfile('not_a_suite')).toThrow(/Unknown ERP suite/);
    expect(parseErpSuitesProfile('all').size).toBe(ERP_SUITES.length);
  });

  it("extends only records that another module's screens show, for backend modules that exist", () => {
    const owners = new Map<string, Set<string>>();
    for (const module of ERP_MODULES) {
      for (const surface of module.entities ?? []) {
        owners.set(
          surface.entity,
          (owners.get(surface.entity) ?? new Set<string>()).add(module.id),
        );
      }
    }
    const extending = ERP_MODULES.filter((module) => module.recordExtensions?.length);
    expect(extending.map((module) => module.id)).toContain('loyalty');
    for (const module of extending) {
      for (const extension of module.recordExtensions ?? []) {
        const name = `${module.id}/${extension.id}`;
        expect([...(owners.get(extension.entity) ?? [])], name).not.toEqual([]);
        expect(owners.get(extension.entity)?.has(module.id), name).toBe(false);
        for (const code of extension.backendModules ?? []) expect(knownCodes, name).toContain(code);
      }
    }
  });

  it('gates every module, page, and surface on ERP backend modules that exist', () => {
    for (const module of ERP_MODULES) {
      const screens = [...(module.pages ?? []), ...(module.entities ?? [])];
      const codes = [
        ...moduleBackendCodes(module),
        ...screens.flatMap((s) => s.backendModules ?? []),
      ];
      for (const code of codes) {
        expect(knownCodes, `${module.id} names unknown backend module "${code}"`).toContain(code);
      }
    }
  });

  it('gates modules and pages only on feature flags the site config defines', () => {
    const known = new Set<string>([
      ...FEATURE_FLAG_KEYS,
      ...getExtendedFeatureFlags().map((flag) => flag.key),
    ]);
    const unknown = ERP_ALL_MODULES.flatMap((module) =>
      [module.featureFlag, ...(module.pages ?? []).map((page) => page.featureFlag)]
        .filter((flag): flag is string => Boolean(flag) && !known.has(flag as string))
        .map((flag) => `${module.id}: ${flag}`),
    );
    expect(unknown).toEqual([]);
  });

  it('links every app-owned screen to its canonical URL, never a legacy alias or a 404', () => {
    const pages = appLinkedPages();
    expect(pages.length).toBeGreaterThan(20);
    const wrong = pages.flatMap(({ module, page }) => {
      const href = page.href!;
      const target = parsePageFromPathname(href);
      const canonical =
        target === 'jobs'
          ? JOBS_HREFS.has(href)
          : target === 'learn-memory'
            ? MEMORY_HUB_HREFS.has(href)
            : MERGED_LEARN_SUBHREFS.has(href) || (target !== null && href === pagePath(target));
      return canonical && !isLegacyLearnPathname(href)
        ? []
        : [`${module.id}/${page.path}: ${href}`];
    });
    expect(wrong).toEqual([]);
  });

  it('builds every Linear Jobs link from the Jobs route table', () => {
    const jobs = ERP_ALL_MODULES.find((m) => m.id === 'career-jobs')!;
    expect(jobs.basePath).toBe(pagePath('jobs'));
    for (const page of jobs.pages ?? []) {
      expect(JOBS_HREFS, `career-jobs/${page.path}`).toContain(page.href);
    }
    // Learn spans several modules; claiming /learn would open Learn Studio on every Learn page.
    expect(ERP_ALL_MODULES.find((m) => m.id === 'learn-studio')?.basePath).toBeUndefined();
  });

  it('registers native Learn and Jobs screens with canonical hrefs and no redirect shims', () => {
    const linked = appLinkedPages();
    expect(linked.length).toBeGreaterThan(20);
    for (const { page } of linked) {
      expect(page.load, page.title).toBeUndefined();
      expect(page.href, page.title).toMatch(/^\//);
      expect(page.href, page.title).not.toMatch(/^\/erp(\/|$)/);
    }
    const shellPaths = new Set<string>(Object.values(ERP_PATHS));
    expect(linked.filter(({ page }) => shellPaths.has(page.href!))).toEqual([]);
  });

  it('keeps personal modules off the ERP runtime and company modules on it', () => {
    const personal = [
      'company',
      'games',
      'docs',
      'big-o-city',
      'palaces',
      'dev-tools',
      'resume-parser',
      'learn-studio',
      'learn-practice',
      'learn-memory',
      'learn-collab',
      'learn-editorial',
      'career-jobs',
      'study-journal',
      'course-workbench',
      'animation-hub',
      'article-studio',
      'rooms-studio',
      'memory-language',
    ];
    for (const id of personal) {
      const module = ERP_ALL_MODULES.find((m) => m.id === id);
      expect(module, id).toBeTruthy();
      expect(moduleNeedsErpRuntime(module!), id).toBe(false);
    }
    const company = ERP_ALL_MODULES.filter((m) => !personal.includes(m.id));
    expect(company.length).toBeGreaterThan(10);
    for (const module of company) {
      expect(moduleNeedsErpRuntime(module), module.id).toBe(true);
    }
    const games = ERP_ALL_MODULES.find((m) => m.id === 'games')!;
    expect(moduleNeedsErpRuntime({ ...games, backendModules: ['tips'] })).toBe(true);
    const [first, ...rest] = games.pages ?? [];
    expect(
      moduleNeedsErpRuntime({
        ...games,
        pages: [{ ...first!, backendModules: ['tips'] }, ...rest],
      }),
    ).toBe(true);
  });

  it('sorts lists only by columns the server orders by', () => {
    const unsortable = ERP_MODULES.flatMap((module) =>
      (module.entities ?? [])
        .filter((s) => s.defaultSort && !isSortable(s.entity, s.defaultSort))
        .map((s) => `${module.id}/${s.id}: ${s.defaultSort}`),
    );
    expect(unsortable).toEqual([]);
  });

  it('splits lists into tabs only by a field the server filters on', () => {
    const refused = ERP_MODULES.flatMap((module) =>
      (module.entities ?? [])
        .filter((surface) => surface.statusTabs?.length)
        .filter((surface) => !isFilterable(surface.entity, surface.statusField ?? 'status'))
        .map((surface) => `${module.id}/${surface.id}: ${surface.statusField ?? 'status'}`),
    );
    expect(refused).toEqual([]);
  });

  it('declares only entities and fields the ERP backend serves', () => {
    for (const module of ERP_MODULES) {
      for (const surface of module.entities ?? []) {
        const schema = schemaFor(surface.entity);
        expect(
          schema,
          `${module.id}/${surface.id}: no backend entity "${surface.entity}"`,
        ).toBeTruthy();
        const properties = schema?.properties ?? {};
        for (const field of surface.fields) {
          expect(
            properties,
            `${module.id}/${surface.id}: "${surface.entity}" has no field "${field.key}"`,
          ).toHaveProperty([field.key]);
        }
        for (const key of Object.keys(surface.baseFilter ?? {})) {
          expect(
            properties,
            `${module.id}/${surface.id}: base filter on unknown field "${key}"`,
          ).toHaveProperty([key]);
        }
      }
    }
  });

  it('shows a module when the tenant enables one of its codes, and everything when the bootstrap lists none', () => {
    const tips = ERP_MODULES.find((m) => m.id === 'tips')!;
    expect(isErpModuleEnabled(tips, new Set(['sales']))).toBe(false);
    expect(isErpModuleEnabled(tips, new Set(['tips']))).toBe(true);
    expect(isErpModuleEnabled(tips, new Set())).toBe(true);
    expect(isErpModuleEnabled(tips, undefined)).toBe(true);
    // Platform services never appear in the bootstrap's plugin list but are always on.
    expect(areBackendCodesEnabled(['templates'], new Set(['sales']))).toBe(true);
  });
});

describe('ERP modules from extension packs', () => {
  const builtIn = ERP_ALL_MODULES.filter((m) => m.id === 'sales' || m.id === 'access');
  const addOn = {
    ...builtIn[0]!,
    id: 'field-notes',
    title: 'Field notes',
    category: 'Customers' as const,
    suite: 'crm-ops' as const,
  };

  it('merges pack modules after the built-ins, ordered like the rail', () => {
    const merged = mergeErpModules(builtIn, [
      { source: '@linearbits/field-notes/erp', module: addOn },
    ]);
    expect(merged.map((m) => m.id)).toEqual(
      [...builtIn, addOn]
        .sort(
          (a, b) =>
            PLATFORM_CATEGORIES.indexOf(a.category) - PLATFORM_CATEGORIES.indexOf(b.category) ||
            (a.order ?? 100) - (b.order ?? 100) ||
            a.title.localeCompare(b.title),
        )
        .map((m) => m.id),
    );
    expect(filterErpModulesBySuites(merged, parseErpSuitesProfile('commerce'))).not.toContain(
      addOn,
    );
  });

  it('refuses a pack module that would shadow a built-in or another pack', () => {
    expect(() =>
      mergeErpModules(builtIn, [{ source: '@acme/erp/erp', module: { ...addOn, id: 'sales' } }]),
    ).toThrow('@acme/erp/erp: ERP module id "sales" is already used by built-in');
    expect(() =>
      mergeErpModules(builtIn, [
        { source: 'a/erp', module: addOn },
        { source: 'b/erp', module: addOn },
      ]),
    ).toThrow('b/erp: ERP module id "field-notes" is already used by a/erp');
  });
});
