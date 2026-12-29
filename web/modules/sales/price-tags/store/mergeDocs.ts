import type { LabelNodeShape, Product, ProjectDoc } from '../lib/types';

export type MergeChoice = 'local' | 'remote' | 'both';
export type MergeItemStatus = 'modified' | 'local-only' | 'remote-only';

export interface MergeDiffItem {
  readonly key: string;
  readonly kind: 'node' | 'product' | 'settings';
  readonly id: string;
  readonly title: string;
  readonly status: MergeItemStatus;
  readonly summary: string;
  readonly allowBoth: boolean;
}

export interface ProjectDocDiff {
  readonly items: readonly MergeDiffItem[];
  readonly hasChanges: boolean;
}

function stableJson(value: unknown): string {
  if (value === null || typeof value !== 'object') return JSON.stringify(value);
  if (Array.isArray(value)) return `[${value.map(stableJson).join(',')}]`;
  const obj = value as Record<string, unknown>;
  const keys = Object.keys(obj).sort();
  return `{${keys.map((k) => `${JSON.stringify(k)}:${stableJson(obj[k])}`).join(',')}}`;
}

function productLabel(product: Product): string {
  return product.name?.trim() || product.sku?.trim() || product.id;
}

function nodeLabel(node: LabelNodeShape): string {
  return node.data.name?.trim() || node.id;
}

function summarizeNodeDiff(local: LabelNodeShape, remote: LabelNodeShape): string {
  const parts: string[] = [];
  if (local.data.name !== remote.data.name) parts.push('renamed');
  if (local.data.elements.length !== remote.data.elements.length) {
    parts.push(`${local.data.elements.length} vs ${remote.data.elements.length} elements`);
  } else if (stableJson(local.data.elements) !== stableJson(remote.data.elements)) {
    parts.push('elements changed');
  }
  if (stableJson(local.data.size) !== stableJson(remote.data.size)) parts.push('size changed');
  if (stableJson(local.position) !== stableJson(remote.position)) parts.push('moved');
  if (stableJson(local.data.background) !== stableJson(remote.data.background)) {
    parts.push('background changed');
  }
  return parts.length > 0 ? parts.join(', ') : 'content changed';
}

function summarizeProductDiff(local: Product, remote: Product): string {
  const parts: string[] = [];
  if (local.name !== remote.name) parts.push('name');
  if (local.priceMinor !== remote.priceMinor) parts.push('price');
  if (local.sku !== remote.sku) parts.push('SKU');
  if (local.barcode !== remote.barcode) parts.push('barcode');
  return parts.length > 0 ? `changed: ${parts.join(', ')}` : 'fields changed';
}

/**
 * Computes object-level differences between this device's ProjectDoc and the
 * newer stored/cloud copy so users can merge label by label instead of losing work.
 */
export function diffProjectDocs(local: ProjectDoc, remote: ProjectDoc): ProjectDocDiff {
  const items: MergeDiffItem[] = [];

  if (
    stableJson(local.settings) !== stableJson(remote.settings) ||
    stableJson(local.sheet) !== stableJson(remote.sheet) ||
    local.meta.name !== remote.meta.name
  ) {
    const parts: string[] = [];
    if (local.meta.name !== remote.meta.name) parts.push('project name');
    if (stableJson(local.settings) !== stableJson(remote.settings)) parts.push('currency/settings');
    if (stableJson(local.sheet) !== stableJson(remote.sheet)) parts.push('sheet layout');
    items.push({
      key: 'settings:project',
      kind: 'settings',
      id: 'project',
      title: 'Project settings & sheet',
      status: 'modified',
      summary: parts.join(', '),
      allowBoth: false,
    });
  }

  const localNodes = new Map(local.nodes.map((n) => [n.id, n]));
  const remoteNodes = new Map(remote.nodes.map((n) => [n.id, n]));
  const nodeIds = new Set([...remoteNodes.keys(), ...localNodes.keys()]);
  for (const id of nodeIds) {
    const l = localNodes.get(id);
    const r = remoteNodes.get(id);
    if (l && !r) {
      items.push({
        key: `node:${id}`,
        kind: 'node',
        id,
        title: nodeLabel(l),
        status: 'local-only',
        summary: 'Only in your copy',
        allowBoth: false,
      });
    } else if (!l && r) {
      items.push({
        key: `node:${id}`,
        kind: 'node',
        id,
        title: nodeLabel(r),
        status: 'remote-only',
        summary: 'Only in server copy',
        allowBoth: false,
      });
    } else if (l && r && stableJson(l) !== stableJson(r)) {
      items.push({
        key: `node:${id}`,
        kind: 'node',
        id,
        title: nodeLabel(l),
        status: 'modified',
        summary: summarizeNodeDiff(l, r),
        allowBoth: true,
      });
    }
  }

  const productIds = new Set([...remote.productOrder, ...local.productOrder]);
  for (const id of Object.keys(remote.products)) productIds.add(id);
  for (const id of Object.keys(local.products)) productIds.add(id);

  for (const id of productIds) {
    const l = local.products[id];
    const r = remote.products[id];
    if (l && !r) {
      items.push({
        key: `product:${id}`,
        kind: 'product',
        id,
        title: productLabel(l),
        status: 'local-only',
        summary: 'Only in your copy',
        allowBoth: false,
      });
    } else if (!l && r) {
      items.push({
        key: `product:${id}`,
        kind: 'product',
        id,
        title: productLabel(r),
        status: 'remote-only',
        summary: 'Only in server copy',
        allowBoth: false,
      });
    } else if (l && r && stableJson(l) !== stableJson(r)) {
      items.push({
        key: `product:${id}`,
        kind: 'product',
        id,
        title: productLabel(l),
        status: 'modified',
        summary: summarizeProductDiff(l, r),
        allowBoth: true,
      });
    }
  }

  return { items, hasChanges: items.length > 0 };
}

function defaultChoiceFor(item: MergeDiffItem): MergeChoice {
  return item.status === 'local-only' ? 'local' : 'remote';
}

export function defaultMergeChoices(diff: ProjectDocDiff): Record<string, MergeChoice> {
  const out: Record<string, MergeChoice> = {};
  for (const item of diff.items) out[item.key] = defaultChoiceFor(item);
  return out;
}

/**
 * Produces a merged ProjectDoc applying the chosen resolution per item.
 * When `both` is selected on a modified label or product, the server copy keeps
 * the original id and the local copy is cloned with a fresh id beside it.
 */
export function applyMergeChoices(
  local: ProjectDoc,
  remote: ProjectDoc,
  choices: Readonly<Record<string, MergeChoice>>,
  makeId: () => string = () =>
    typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
      ? crypto.randomUUID()
      : `copy-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
): ProjectDoc {
  const settingsChoice = choices['settings:project'] ?? 'remote';
  const useLocalSettings = settingsChoice === 'local';

  const localNodes = new Map(local.nodes.map((n) => [n.id, n]));
  const remoteNodes = new Map(remote.nodes.map((n) => [n.id, n]));
  const mergedNodes: LabelNodeShape[] = [];
  const seenNodes = new Set<string>();

  for (const n of remote.nodes) {
    seenNodes.add(n.id);
    const l = localNodes.get(n.id);
    if (!l) {
      if ((choices[`node:${n.id}`] ?? 'remote') !== 'local') mergedNodes.push(n);
      continue;
    }
    const choice = choices[`node:${n.id}`] ?? 'remote';
    if (choice === 'local') {
      mergedNodes.push(l);
    } else if (choice === 'both') {
      mergedNodes.push(n);
      const copyId = makeId();
      mergedNodes.push({
        ...l,
        id: copyId,
        position: { x: l.position.x + 24, y: l.position.y + 24 },
        data: { ...l.data, name: `${nodeLabel(l)} (mine)` },
      });
    } else {
      mergedNodes.push(n);
    }
  }
  for (const l of local.nodes) {
    if (seenNodes.has(l.id)) continue;
    if ((choices[`node:${l.id}`] ?? 'local') !== 'remote') mergedNodes.push(l);
  }

  const mergedProducts: Record<string, Product> = {};
  const mergedOrder: string[] = [];
  const seenProducts = new Set<string>();

  for (const id of remote.productOrder) {
    const r = remote.products[id];
    if (!r) continue;
    seenProducts.add(id);
    const l = local.products[id];
    if (!l) {
      if ((choices[`product:${id}`] ?? 'remote') !== 'local') {
        mergedProducts[id] = r;
        mergedOrder.push(id);
      }
      continue;
    }
    const choice = choices[`product:${id}`] ?? 'remote';
    if (choice === 'local') {
      mergedProducts[id] = l;
      mergedOrder.push(id);
    } else if (choice === 'both') {
      mergedProducts[id] = r;
      mergedOrder.push(id);
      const copyId = makeId();
      mergedProducts[copyId] = { ...l, id: copyId, name: `${productLabel(l)} (mine)` };
      mergedOrder.push(copyId);
    } else {
      mergedProducts[id] = r;
      mergedOrder.push(id);
    }
  }
  for (const id of local.productOrder) {
    if (seenProducts.has(id)) continue;
    const l = local.products[id];
    if (!l) continue;
    if ((choices[`product:${id}`] ?? 'local') !== 'remote') {
      mergedProducts[id] = l;
      mergedOrder.push(id);
    }
  }

  const nowIso = new Date().toISOString();
  const baseMeta = useLocalSettings ? local.meta : remote.meta;
  const updatedAt =
    nowIso > local.meta.updatedAt && nowIso > remote.meta.updatedAt
      ? nowIso
      : `${local.meta.updatedAt > remote.meta.updatedAt ? local.meta.updatedAt : remote.meta.updatedAt}`;

  return {
    ...remote,
    meta: { ...baseMeta, id: remote.meta.id, updatedAt },
    settings: useLocalSettings ? local.settings : remote.settings,
    sheet: useLocalSettings ? local.sheet : remote.sheet,
    nodes: mergedNodes,
    products: mergedProducts,
    productOrder: mergedOrder,
  };
}
