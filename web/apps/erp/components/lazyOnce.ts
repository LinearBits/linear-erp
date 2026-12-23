import { lazy, type ComponentType, type LazyExoticComponent } from 'react';

const made = new WeakMap<object, unknown>();

/**
 * The lazy component of a manifest entry (`owner`), made once per entry. React
 * keeps a lazy component's failed import for good, so a chunk that failed to
 * load (a dropped connection) is forgotten: the next render after the error
 * boundary resets imports it again instead of failing forever.
 */
export function lazyOnce<P>(
  owner: object,
  load: () => Promise<{ default: ComponentType<P> }>,
): LazyExoticComponent<ComponentType<P>> {
  const known = made.get(owner) as LazyExoticComponent<ComponentType<P>> | undefined;
  if (known) return known;
  const component: LazyExoticComponent<ComponentType<P>> = lazy(() =>
    load().catch((error: unknown) => {
      if (made.get(owner) === component) made.delete(owner);
      throw error;
    }),
  );
  made.set(owner, component);
  return component;
}
