import type { EntitySurface, ModulePage, PlatformModule } from '@linearbits/sdk';

/** What menus keep of a page: everything but its lazy loader. */
export const ERP_PAGE_MENU_KEYS = [
  'path',
  'title',
  'href',
  'permission',
  'featureFlag',
  'access',
  'nav',
  'group',
  'icon',
  'backendModules',
] as const satisfies readonly Exclude<keyof ModulePage, 'load'>[];

/** What menus and screen search read of an entity surface. */
export const ERP_ENTITY_MENU_KEYS = [
  'id',
  'title',
  'description',
  'noun',
  'entity',
  'resource',
  'allowCreate',
  'createPage',
  'group',
  'backendModules',
] as const satisfies readonly (keyof EntitySurface)[];

/** A module apart from its entities: what access, suite and enablement checks read. */
export type ErpModuleInfo = Omit<PlatformModule, 'entities'>;

export type ErpPageMenu = Pick<ModulePage, (typeof ERP_PAGE_MENU_KEYS)[number]>;

export type ErpEntityMenu = Pick<EntitySurface, (typeof ERP_ENTITY_MENU_KEYS)[number]>;

/**
 * A module without its page loaders and entity definitions: enough to list,
 * search and gate its screens. Every `PlatformModule` is one.
 */
export interface ErpModuleMenu<E extends ErpEntityMenu = ErpEntityMenu> extends Omit<
  ErpModuleInfo,
  'pages'
> {
  readonly pages?: readonly ErpPageMenu[] | undefined;
  readonly entities?: readonly E[] | undefined;
}
