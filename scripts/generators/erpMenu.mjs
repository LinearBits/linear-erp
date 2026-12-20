/**
 * The menu data of an ERP module: what the shared sidebar, app launcher, `⌘K`
 * palette and access checks read, without entity fields, actions or page loaders.
 * `build-erp-menu.mjs` writes it; `shell/moduleMenu.test.ts` compares it with
 * the modules themselves.
 */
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
const PAGE_KEYS = [
  'path',
  'title',
  'href',
  'permission',
  'featureFlag',
  'access',
  'nav',
  'icon',
  'backendModules',
];
const ENTITY_KEYS = [
  'id',
  'title',
  'description',
  'noun',
  'resource',
  'allowCreate',
  'backendModules',
];

const pick = (source, keys) =>
  Object.fromEntries(
    keys.filter((key) => source[key] !== undefined).map((key) => [key, source[key]]),
  );

/** Throws when a module declares something the menu has no place for, so nothing is dropped. */
export function menuOf(module) {
  const { pages, entities, ...rest } = module;
  const unknown = Object.keys(rest).filter(
    (key) => rest[key] !== undefined && !MODULE_KEYS.includes(key),
  );
  if (unknown.length) {
    throw new Error(
      `ERP module "${module.id}" declares ${unknown.join(', ')}, which the ERP menu does not carry: add it to scripts/generators/erpMenu.mjs if it is plain data.`,
    );
  }
  return {
    ...pick(module, MODULE_KEYS),
    ...(pages && { pages: pages.map((page) => pick(page, PAGE_KEYS)) }),
    ...(entities && { entities: entities.map((entity) => pick(entity, ENTITY_KEYS)) }),
  };
}
