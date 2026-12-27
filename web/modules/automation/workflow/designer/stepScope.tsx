import { createContext, useContext, useMemo, type ReactNode } from 'react';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { hasOwnPayload, recordTypeOfStart, startFields } from '../lib/eventPayloads';
import type { FieldChoice } from '../lib/recordFields';
import { MANUAL_EVENT, RECORD_TYPE_EVENTS, WEBHOOK_EVENT } from '../lib/stepKinds';
import { answeredRecordType, stepResults, stepsBefore } from '../lib/stepOutputs';
import type { WorkflowEdge, WorkflowNode, WorkflowNodeData } from '../lib/types';
import { useFieldsByType, useRecordFields } from '../lib/useRecordFields';
import { NOTHING_READABLE, type ReadableValues } from '../lib/valueChoices';

/** What the settings of the selected step can read: the run's record and the steps before it. */
export interface StepScope extends ReadableValues {
  /** `none`: the start does not say which kind of record a run is about. */
  readonly state: 'ready' | 'loading' | 'failed' | 'none';
  /** Another system starts it, with data of its own instead of a record. */
  readonly called: boolean;
  readonly retry: () => void;
}

const StepScopeContext = createContext<StepScope>({
  ...NOTHING_READABLE,
  state: 'none',
  called: false,
  retry: () => undefined,
});

export const useStepScope = () => useContext(StepScopeContext);

/** What every record has, for a start that any kind of record sets off. */
const ANY_RECORD: readonly FieldChoice[] = [
  { name: 'name', label: 'Name or number', kind: 'text' },
  { name: 'status', label: 'Status', kind: 'text' },
  { name: 'id', label: 'ID', kind: 'text' },
];

const isAboutAnyRecord = (start: WorkflowNodeData | undefined) =>
  RECORD_TYPE_EVENTS.has(start?.event?.trim() ?? '');

export function StepScopeProvider({
  nodeId,
  nodes,
  edges,
  manualRecordType,
  children,
}: {
  readonly nodeId: string;
  readonly nodes: readonly WorkflowNode[];
  readonly edges: readonly WorkflowEdge[];
  /** The kind of record a workflow that is started by hand is for. */
  readonly manualRecordType: string;
  readonly children: ReactNode;
}) {
  const catalog = useAutomationCatalog();
  const start = nodes.find((node) => node.type === 'trigger')?.data;
  const recordType = recordTypeOfStart(start);
  const startedFor = start?.event === MANUAL_EVENT ? manualRecordType : '';
  const before = useMemo(() => stepsBefore(nodeId, nodes, edges), [nodeId, nodes, edges]);
  const record = useRecordFields(recordType);
  const answered = useFieldsByType(
    before.map((node) => answeredRecordType(node.data)).filter(Boolean),
  );

  const scope = useMemo((): StepScope => {
    const own = startFields(start, record.data ?? []);
    const fields = own.length === 0 && isAboutAnyRecord(start) && !recordType ? ANY_RECORD : own;
    return {
      recordType,
      fields,
      startedFor,
      called: start?.event === WEBHOOK_EVENT,
      results: before
        .map((node) => stepResults(node, catalog.data, (type) => answered.data?.[type] ?? []))
        .filter((step) => step.fields.length > 0),
      // An event with fields of its own names them even when the record's did not load.
      state:
        record.data || hasOwnPayload(start?.event ?? '')
          ? 'ready'
          : !recordType
            ? 'none'
            : record.error
              ? 'failed'
              : 'loading',
      retry: record.reload,
    };
  }, [
    answered.data,
    before,
    catalog.data,
    record.data,
    record.error,
    record.reload,
    recordType,
    start,
    startedFor,
  ]);

  return <StepScopeContext.Provider value={scope}>{children}</StepScopeContext.Provider>;
}
