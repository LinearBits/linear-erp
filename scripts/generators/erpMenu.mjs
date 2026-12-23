/**
 * The menu data of an ERP module: what the shared sidebar, app launcher, `⌘K`
 * palette and access checks read, without entity fields, actions or page loaders.
 * `build-erp-menu.mjs` writes it; `shell/moduleMenu.test.ts` compares it with
 * the modules themselves. The page and entity keys are the ones the menu's
 * types allow, so a reader cannot ask for a field this leaves out.
 */
import { ERP_ENTITY_MENU_KEYS, ERP_PAGE_MENU_KEYS } from '../../web/apps/erp/kit/moduleMenu.ts';

const MODULE_KEYS = [
  'id',
  'suite',
  'title',
  'description',
  'icon',
  'category',
  'order',
  'scope',
  'basePath',
  'backendModules',
  'backendApiModule',
  'requires',
  'featureFlag',
  'access',
];

/** The rows below carry the first two; record pages read `recordExtensions` from the module itself. */
const DRAWN_ELSEWHERE = ['pages', 'entities', 'recordExtensions'];

const pick = (source, keys) =>
  Object.fromEntries(
    keys.filter((key) => source[key] !== undefined).map((key) => [key, source[key]]),
  );

const undeclared = (source, keys) =>
  Object.keys(source).filter((key) => source[key] !== undefined && !keys.includes(key));

/** Throws when a module or page declares something the menu has no place for, so nothing is dropped. */
export function menuOf(module) {
  const { pages, entities } = module;
  const unknown = [
    ...undeclared(module, [...MODULE_KEYS, ...DRAWN_ELSEWHERE]),
    ...(pages ?? []).flatMap((page) =>
      undeclared(page, [...ERP_PAGE_MENU_KEYS, 'load']).map((key) => `page ${key}`),
    ),
  ];
  if (unknown.length) {
    throw new Error(
      `ERP module "${module.id}" declares ${[...new Set(unknown)].join(', ')}, which the ERP menu does not carry: add it to scripts/generators/erpMenu.mjs (modules) or web/apps/erp/kit/moduleMenu.ts (pages) if it is plain data.`,
    );
  }
  return {
    ...pick(module, MODULE_KEYS),
    ...(pages && { pages: pages.map((page) => pick(page, ERP_PAGE_MENU_KEYS)) }),
    ...(entities && { entities: entities.map((entity) => pick(entity, ERP_ENTITY_MENU_KEYS)) }),
  };
}
