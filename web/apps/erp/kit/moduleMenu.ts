import type { EntitySurface, PlatformModule } from '@linearbits/sdk';

/** A module apart from its entities: what access, suite and enablement checks read. */
export type ErpModuleInfo = Omit<PlatformModule, 'entities'>;

/** What menus and screen search read of an entity surface. */
export type ErpEntityMenu = Pick<
  EntitySurface,
  'id' | 'title' | 'description' | 'noun' | 'resource' | 'allowCreate' | 'backendModules'
>;

/**
 * A module without its entity definitions: enough to list, search and gate its
 * screens. Every `PlatformModule` is one.
 */
export interface ErpModuleMenu<E extends ErpEntityMenu = ErpEntityMenu> extends ErpModuleInfo {
  readonly entities?: readonly E[] | undefined;
}
