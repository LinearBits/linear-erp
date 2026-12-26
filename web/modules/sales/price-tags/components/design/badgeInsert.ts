import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import type { LabelNodeShape, Mm } from '../../lib/types';
import { AD_BLOCKS, buildAdBlock, type AdBlockKind, type BlockContext } from '../../lib/adBlocks';
import { buildBadge, getBadge, type BadgeId, type BadgeLanguage } from '../../lib/badges';
import { useProjectStore, type ProjectState } from '../../store/projectStore';

/** A block or badge the Create panel just added, clicked or dropped. */
export type CreateInsert =
  | { kind: 'block'; id: AdBlockKind; message: string }
  | { kind: 'badge'; id: BadgeId; message: string };

type InsertListener = (insert: CreateInsert) => void;

const INSERT_LISTENERS_TOKEN = createRuntimeToken<Set<InsertListener>>(
  'erp:price-tags:create-inserts',
);

const insertListeners = () =>
  currentAppRuntime().get(INSERT_LISTENERS_TOKEN, () => new Set<InsertListener>());

/**
 * Hears every insert, so a drop on the canvas gets the same announcement and
 * "added" tick in the panel as a click.
 */
export function subscribeCreateInserts(listener: InsertListener): () => void {
  const listeners = insertListeners();
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

function announceInsert(insert: CreateInsert): void {
  for (const listener of [...insertListeners()]) listener(insert);
}

/**
 * What a new block or badge has to fit in with: the design's size, artwork,
 * backdrop and product photo, and the project's brand kit.
 */
function surroundings(state: ProjectState, node: LabelNodeShape): BlockContext {
  const product = node.data.productId ? state.products[node.data.productId] : undefined;
  return {
    widthMm: node.data.size.widthMm,
    heightMm: node.data.size.heightMm,
    existing: node.data.elements,
    background: node.data.background,
    productPhoto: Boolean(product?.imageSrc),
    brandColors: state.settings.brandColors,
  };
}

/**
 * Adds a badge to a design as one undoable step and selects it, coloured by
 * the project's brand kit. Resolves nothing when the design is gone.
 */
export function insertBadge(
  nodeId: string | null,
  id: BadgeId,
  language: BadgeLanguage,
  at?: { xMm: Mm; yMm: Mm },
): LabelNodeShape | null {
  const state = useProjectStore.getState();
  const node = state.nodes.find((candidate) => candidate.id === nodeId);
  if (!node) return null;
  const elements = buildBadge(id, {
    ...surroundings(state, node),
    at,
    language,
  });
  state.setEditingLabel(node.id);
  state.addElements(node.id, elements);
  announceInsert({
    kind: 'badge',
    id,
    message: `${getBadge(id).name} badge added to ${node.data.name}.`,
  });
  return node;
}

/**
 * Adds a building block to a design as one undoable step and selects it, in
 * the chosen wording and coloured by the project's brand kit. Clicked blocks
 * find a clear spot; dropped ones centre on `at`.
 */
export function insertAdBlock(
  nodeId: string | null,
  kind: AdBlockKind,
  language: BadgeLanguage,
  at?: { xMm: Mm; yMm: Mm },
): LabelNodeShape | null {
  const state = useProjectStore.getState();
  const node = state.nodes.find((candidate) => candidate.id === nodeId);
  if (!node) return null;
  const elements = buildAdBlock(kind, {
    ...surroundings(state, node),
    at,
    language,
  });
  state.setEditingLabel(node.id);
  state.addElements(node.id, elements);
  const block = AD_BLOCKS.find((candidate) => candidate.id === kind);
  announceInsert({
    kind: 'block',
    id: kind,
    message: `${block?.name ?? 'Block'} added to ${node.data.name}.`,
  });
  return node;
}
