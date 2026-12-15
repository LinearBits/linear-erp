export interface DocEntry {
  /** Path under `content/docs` without `.md`, e.g. `linear-erp/backend/intro`. */
  readonly id: string;
  readonly title: string;
  /** `sidebar_position` front matter. */
  readonly position: number | undefined;
}

export type DocTreeNode =
  | { readonly kind: 'doc'; readonly id: string; readonly label: string }
  | {
      readonly kind: 'category';
      /** Directory path, e.g. `linear-erp/backend`. */
      readonly key: string;
      readonly label: string;
      readonly children: readonly DocTreeNode[];
    };

/** `backend` → `Backend`, `edge_functions` → `Edge functions`. */
export function categoryLabel(dir: string): string {
  const words = dir.replace(/[-_]+/g, ' ').trim();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

export function sectionOf(id: string): string {
  return id.split('/', 1)[0] ?? id;
}

interface Pending {
  readonly name: string;
  readonly position: number | undefined;
  readonly node: DocTreeNode;
}

function byPosition(a: Pending, b: Pending): number {
  if (a.position !== undefined && b.position !== undefined && a.position !== b.position)
    return a.position - b.position;
  if (a.position !== undefined && b.position === undefined) return -1;
  if (a.position === undefined && b.position !== undefined) return 1;
  return a.name < b.name ? -1 : a.name > b.name ? 1 : 0;
}

function buildLevel(prefix: string, entries: readonly DocEntry[]): DocTreeNode[] {
  const items: Pending[] = [];
  const dirs = new Map<string, DocEntry[]>();
  for (const entry of entries) {
    const rest = entry.id.slice(prefix.length + 1);
    const slash = rest.indexOf('/');
    if (slash === -1) {
      items.push({
        name: rest,
        position: entry.position,
        node: { kind: 'doc', id: entry.id, label: entry.title },
      });
    } else {
      const dir = rest.slice(0, slash);
      const list = dirs.get(dir) ?? [];
      list.push(entry);
      dirs.set(dir, list);
    }
  }
  for (const [dir, list] of dirs) {
    const key = `${prefix}/${dir}`;
    items.push({
      name: dir,
      position: undefined,
      node: { kind: 'category', key, label: categoryLabel(dir), children: buildLevel(key, list) },
    });
  }
  return items.sort(byPosition).map((item) => item.node);
}

/**
 * A section's sidebar, the way Docusaurus autogenerates it: docs by
 * `sidebar_position`, unpositioned items (and every sub-folder) after them,
 * ties in file-name order.
 */
export function sectionTree(section: string, entries: readonly DocEntry[]): DocTreeNode[] {
  return buildLevel(
    section,
    entries.filter((entry) => sectionOf(entry.id) === section),
  );
}

/** Doc ids in sidebar order (what previous/next walk). */
export function flattenTree(nodes: readonly DocTreeNode[]): string[] {
  return nodes.flatMap((node) => (node.kind === 'doc' ? [node.id] : flattenTree(node.children)));
}

/** Category keys from the section down to the doc's folder. */
export function ancestorKeys(id: string): string[] {
  const parts = id.split('/');
  const keys: string[] = [];
  for (let i = 2; i < parts.length; i++) keys.push(parts.slice(0, i).join('/'));
  return keys;
}

export interface DocNeighbours {
  readonly previous: string | undefined;
  readonly next: string | undefined;
}

export function neighbours(order: readonly string[], id: string): DocNeighbours {
  const at = order.indexOf(id);
  if (at === -1) return { previous: undefined, next: undefined };
  return { previous: order[at - 1], next: order[at + 1] };
}
