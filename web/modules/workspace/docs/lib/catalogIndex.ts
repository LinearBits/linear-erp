import { memoizePure } from '@/lib/utils/pureMemo';
import { DOC_CATALOG } from '../content/catalog';
import { flattenTree, sectionTree, type DocEntry, type DocTreeNode } from './tree';

const catalogById = new Map<string, DocEntry>(DOC_CATALOG.map((entry) => [entry.id, entry]));

export function docEntry(id: string): DocEntry | undefined {
  return catalogById.get(id);
}

/** A section's sidebar tree, built once (the catalog never changes at runtime). */
export const sectionNodes = memoizePure(
  (sectionId: string): readonly DocTreeNode[] => sectionTree(sectionId, DOC_CATALOG),
);

/** A section's doc ids in sidebar order: what previous/next walk and where the section opens. */
export const sectionDocs = memoizePure(
  (sectionId: string): readonly string[] => flattenTree(sectionNodes(sectionId)),
);
