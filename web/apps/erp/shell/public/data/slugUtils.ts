/** Normalize URL slug segments for case-insensitive lookup (React Router matches paths case-insensitively). */
export function normalizeSlugForLookup(slug: string): string {
  return slug.trim().toLowerCase();
}

export function findBySlug<T extends { slug: string }>(items: T[], slug: string): T | undefined {
  const normalized = normalizeSlugForLookup(slug);
  return items.find((item) => normalizeSlugForLookup(item.slug) === normalized);
}
