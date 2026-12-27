import { useCallback, useMemo, useRef, useState } from 'react';
import { graphToJdm, isTableShape, jdmToGraph, type DecisionGraph } from '../decision-graph/graph';
import { tableAsGraph } from '../decision-graph/graphEdit';
import type { DecisionTableRow } from '../lib/logicStudio';
import { gridToJdm, jdmToGrid } from './jdm';
import type { DecisionTableDoc } from './model';

const NO_TABLE: DecisionTableDoc = { hitPolicy: 'first', inputs: [], outputs: [], rules: [] };

/** A stored table the grid has no way to show: what is stored, and why. */
export interface LockedTable {
  readonly content: unknown;
  readonly reason: string;
}

/** What a stored document opens as: a table, a tree, or neither. */
export interface OpenedDocument {
  readonly doc: DecisionTableDoc;
  readonly graph: DecisionGraph | null;
  readonly locked: LockedTable | null;
}

/**
 * A stored document for the editor. A tree opens in the tree editor. One table
 * the grid cannot show stays locked as stored, unless only a setting of the
 * tree's (like keeping the fields it received) is what the grid lacks.
 */
export function openDocument(content: unknown): OpenedDocument {
  const stored = jdmToGrid(content);
  if (stored.doc) return { doc: stored.doc, graph: null, locked: null };
  const { graph } = jdmToGraph(content);
  const opensAsTree =
    graph && (!isTableShape(graph) || graph.nodes.some((n) => n.kind === 'table' && n.table));
  return opensAsTree
    ? { doc: NO_TABLE, graph, locked: null }
    : { doc: NO_TABLE, graph: null, locked: { content, reason: stored.reason } };
}

/** A tree as it would be stored, or as held when a step cannot be written yet. */
function graphSnapshot(graph: DecisionGraph): unknown {
  try {
    return graphToJdm(graph);
  } catch {
    return graph;
  }
}

const tableSnapshot = (doc: DecisionTableDoc) => [
  doc.hitPolicy,
  doc.inputs,
  doc.outputs,
  doc.rules.map((row) => [
    row.description?.trim() ?? '',
    doc.inputs.map((field) => [row.when[field]?.op ?? 'any', row.when[field]?.value ?? '']),
    doc.outputs.map((field) => row.then[field] ?? ''),
  ]),
];

const snapshotOf = (name: string, doc: DecisionTableDoc, graph: DecisionGraph | null) =>
  JSON.stringify([name.trim(), graph ? graphSnapshot(graph) : tableSnapshot(doc)]);

interface Loaded extends OpenedDocument {
  readonly id: string;
  readonly version: number | null;
  readonly name: string;
}

const NOTHING: Loaded = {
  id: '',
  version: null,
  name: '',
  doc: NO_TABLE,
  graph: null,
  locked: null,
};

/**
 * The decision table in the rule's editor: a saved one (`id`, at `version`) or
 * one that is not saved yet, its name and document. `open` is false until
 * something is loaded. `session` changes whenever another table is loaded, so
 * the editor starts afresh, and a save that answers after that is not taken as
 * the table now in the editor. `dirty` compares the name and document with the
 * version last loaded or saved, and holds while the JSON view has text that
 * does not parse (`jsonPending`), which only the editor has. A document of
 * several steps opens as a decision tree: `graph` is set and the tree editor
 * edits it in place of the grid. A table neither can show is `locked`: it is
 * shown as stored and is not edited, so nothing can be saved over it.
 */
export function useTableDraft() {
  const [id, setId] = useState('');
  const [version, setVersion] = useState<number | null>(null);
  const [name, setName] = useState('');
  const [doc, setDoc] = useState<DecisionTableDoc>(NO_TABLE);
  const [graph, setGraph] = useState<DecisionGraph | null>(null);
  const [locked, setLocked] = useState<LockedTable | null>(null);
  const [open, setOpen] = useState(false);
  const [session, setSession] = useState(0);
  const [baseline, setBaseline] = useState<string | null>(() => snapshotOf('', NO_TABLE, null));
  const [jsonPending, setJsonPending] = useState(false);
  const sessionRef = useRef(0);
  const current = useMemo(() => snapshotOf(name, doc, graph), [name, doc, graph]);

  const load = useCallback((next: Loaded, unsaved = false) => {
    sessionRef.current += 1;
    setId(next.id);
    setVersion(next.version);
    setName(next.name);
    setDoc(next.doc);
    setGraph(next.graph);
    setLocked(next.locked);
    setBaseline(unsaved ? null : snapshotOf(next.name, next.doc, next.graph));
    setJsonPending(false);
    setOpen(next !== NOTHING);
    setSession(sessionRef.current);
  }, []);

  const edit = useCallback(
    (table: DecisionTableRow) =>
      load({
        id: table.id,
        version: table.version,
        name: table.name || table.id,
        ...openDocument(table.content),
      }),
    [load],
  );

  /** A copy of `content` to change, which is lost work only once something was changed. */
  const startFrom = useCallback(
    (copyName: string, content: unknown) =>
      load({ id: '', version: null, name: copyName, ...openDocument(content) }),
    [load],
  );

  /** A new table or tree that is unsaved work from the start. */
  const startNew = useCallback(
    (newName: string, start: { readonly doc?: DecisionTableDoc; readonly graph?: DecisionGraph }) =>
      load(
        {
          id: '',
          version: null,
          name: newName,
          doc: start.doc ?? NO_TABLE,
          graph: start.graph ?? null,
          locked: null,
        },
        true,
      ),
    [load],
  );

  const close = useCallback(() => load(NOTHING), [load]);

  /**
   * The table in the grid becomes a tree of the same table, to grow branches
   * from. It is the same stored table: saving stores the tree in its place.
   */
  const toTree = useCallback(() => setGraph(tableAsGraph(doc, name)), [doc, name]);

  /** A tree that is one table again goes back to the grid. */
  const toTable = useCallback((table: DecisionTableDoc) => {
    setDoc(table);
    setGraph(null);
  }, []);

  /**
   * The name and document sent during session `from` are stored as table
   * `stored`: they are the new baseline, and the next update is based on its
   * version. A new table is the one the editor now edits.
   */
  const saved = useCallback(
    (
      from: number,
      sent: {
        readonly name: string;
        readonly doc: DecisionTableDoc;
        readonly graph?: DecisionGraph | null;
      },
      stored: { readonly id: string; readonly version: number | null },
    ) => {
      if (sessionRef.current !== from) return;
      setBaseline(snapshotOf(sent.name, sent.doc, sent.graph ?? null));
      if (stored.id) setId(stored.id);
      setVersion(stored.version);
    },
    [],
  );

  const dirty = open && (current !== baseline || jsonPending);
  return {
    id,
    version,
    name,
    setName,
    doc,
    setDoc,
    graph,
    setGraph,
    locked,
    open,
    session,
    jsonPending,
    setJsonPending,
    dirty,
    /** Something in the editor is not on the server: changes, or a copy that was never saved. */
    unsaved: open && !locked && (dirty || id === ''),
    edit,
    startFrom,
    startNew,
    close,
    toTree,
    toTable,
    saved,
  } as const;
}

export type TableDraft = ReturnType<typeof useTableDraft>;

/** The document in the editor as it would be stored. Throws an `Error` naming what cannot be. */
export const draftContent = (draft: Pick<TableDraft, 'graph' | 'doc' | 'name' | 'locked'>) =>
  draft.locked
    ? draft.locked.content
    : draft.graph
      ? graphToJdm(draft.graph)
      : gridToJdm(draft.doc, draft.name);
