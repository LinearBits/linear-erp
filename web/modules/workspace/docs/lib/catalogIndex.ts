import { DOC_CATALOG } from '../content/catalog';
import { flattenTree, sectionTree, type DocEntry, type DocTreeNode } from './tree';

const catalogById = new Map<string, DocEntry>(DOC_CATALOG.map((entry) => [entry.id, entry]));

export function docEntry(id: string): DocEntry | undefined {
  return catalogById.get(id);
}

const sectionNodesCache = new Map<string, readonly DocTreeNode[]>();
const sectionDocsCache = new Map<string, readonly string[]>();

/** A section's sidebar tree, built once (the catalog never changes at runtime). */
export function sectionNodes(sectionId: string): readonly DocTreeNode[] {
  let nodes = sectionNodesCache.get(sectionId);
  if (!nodes) {
    nodes = sectionTree(sectionId, DOC_CATALOG);
    sectionNodesCache.set(sectionId, nodes);
  }
  return nodes;
}

/** A section's doc ids in sidebar order: what previous/next walk and where the section opens. */
export function sectionDocs(sectionId: string): readonly string[] {
  let order = sectionDocsCache.get(sectionId);
  if (!order) {
    order = flattenTree(sectionNodes(sectionId));
    sectionDocsCache.set(sectionId, order);
  }
  return order;
}
