import { useCallback, useMemo, useRef, useState } from 'react';
import { graphToJdm, isTableShape, jdmToGraph, type DecisionGraph } from '../decision-graph/graph';
import { starterGraph, tableAsGraph } from '../decision-graph/graphEdit';
import type { DecisionTableRow } from '../lib/logicStudio';
import { jdmToGrid } from './jdm';
import { serializeDecisionTableDoc, type DecisionTableDoc } from './model';
import { DECISION_TABLE_STARTERS } from './starters';

const STARTER_DOC: DecisionTableDoc = DECISION_TABLE_STARTERS[0]!.doc;

/** A stored table the grid has no way to show: what is stored, and why. */
export interface LockedTable {
  readonly content: unknown;
  readonly reason: string;
}

/** A tree as it would be stored, or as held when a step cannot be written yet. */
function graphSnapshot(graph: DecisionGraph): unknown {
  try {
    return graphToJdm(graph);
  } catch {
    return graph;
  }
}

const snapshotOf = (name: string, doc: DecisionTableDoc, graph: DecisionGraph | null = null) =>
  JSON.stringify([name.trim(), graph ? graphSnapshot(graph) : serializeDecisionTableDoc(doc)]);

/**
 * The decision table in the studio's editor: a saved one (`id`, at `version`)
 * or a new one, its name and document. `session` changes whenever another table is loaded,
 * so the editor starts afresh, and a save that answers after that is not
 * taken as the table now in the editor. `dirty` compares the name and
 * document with the version last loaded or saved, and holds while the JSON
 * view has text that does not parse (`jsonPending`), which only the editor has.
 * A saved document of several steps (a switch, more than one table, an
 * expression) opens as a decision tree: `graph` is set and the tree editor
 * edits it in place of the grid. A saved table neither can show is `locked`:
 * it is shown as stored and is not edited, so nothing can be saved over it.
 */
export function useTableDraft() {
  const [id, setId] = useState('');
  const [version, setVersion] = useState<number | null>(null);
  const [name, setName] = useState('');
  const [doc, setDoc] = useState<DecisionTableDoc>(STARTER_DOC);
  const [session, setSession] = useState(0);
  const [baseline, setBaseline] = useState(() => snapshotOf('', STARTER_DOC));
  const [jsonPending, setJsonPending] = useState(false);
  const [locked, setLocked] = useState<LockedTable | null>(null);
  const [graph, setGraph] = useState<DecisionGraph | null>(null);
  const sessionRef = useRef(0);
  const current = useMemo(() => snapshotOf(name, doc, graph), [name, doc, graph]);

  const load = useCallback(
    (next: {
      id: string;
      version: number | null;
      name: string;
      doc: DecisionTableDoc;
      locked?: LockedTable;
      graph?: DecisionGraph;
    }) => {
      sessionRef.current += 1;
      setId(next.id);
      setVersion(next.version);
      setName(next.name);
      setDoc(next.doc);
      setGraph(next.graph ?? null);
      setBaseline(snapshotOf(next.name, next.doc, next.graph ?? null));
      setJsonPending(false);
      setLocked(next.locked ?? null);
      setSession(sessionRef.current);
    },
    [],
  );

  const edit = useCallback(
    (table: DecisionTableRow) => {
      const stored = jdmToGrid(table.content);
      const base = {
        id: table.id,
        version: table.version,
        name: table.name || table.id,
      };
      if (stored.doc) {
        load({ ...base, doc: stored.doc });
        return;
      }
      // A tree opens in the tree editor. One table the grid cannot show stays
      // locked as stored, unless only a setting of the tree's (like keeping the
      // fields it received) is what the grid lacks.
      const tree = jdmToGraph(table.content);
      const opensAsTree =
        tree.graph &&
        (!isTableShape(tree.graph) ||
          tree.graph.nodes.some((n) => n.kind === 'table' && n.table !== null));
      load({
        ...base,
        doc: STARTER_DOC,
        ...(opensAsTree && tree.graph
          ? { graph: tree.graph }
          : { locked: { content: table.content, reason: stored.reason } }),
      });
    },
    [load],
  );

  const startNew = useCallback(
    () => load({ id: '', version: null, name: '', doc: STARTER_DOC }),
    [load],
  );

  /** A new decision tree, from the starter tree. */
  const startTree = useCallback(
    () =>
      load({
        id: '',
        version: null,
        name: '',
        doc: STARTER_DOC,
        graph: starterGraph(),
      }),
    [load],
  );

  /**
   * The table in the grid becomes a tree of the same table, to grow branches
   * from. It is the same stored table: saving stores the tree in its place.
   */
  const toTree = useCallback(() => setGraph(tableAsGraph(doc, name)), [doc, name]);

  /**
   * The name and document sent during session `from` are stored as table
   * `stored`: they are the new baseline, and the next update is based on its
   * version. A new table is the one the editor now edits.
   */
  const saved = useCallback(
    (
      from: number,
      sent: {
        name: string;
        doc: DecisionTableDoc;
        graph?: DecisionGraph | null;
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

  return {
    id,
    version,
    name,
    setName,
    doc,
    setDoc,
    session,
    locked,
    graph,
    setGraph,
    startTree,
    toTree,
    jsonPending,
    setJsonPending,
    dirty: current !== baseline || jsonPending,
    edit,
    startNew,
    saved,
  } as const;
}
