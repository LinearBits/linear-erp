import { createRetryKey, type RetryKey } from '@erp/kit/retryKey';
import type { ErpRecord } from '@erp/kit/entity';
import { createEntity } from '@erp-platform/api/client';
import { errorText, recordId } from './records';

/** One record to create, and the records that hang from it once it has an id. */
export interface RunStep {
  readonly id: string;
  readonly label: string;
  readonly entity: 'Project' | 'Task';
  readonly record: Readonly<Record<string, unknown>>;
  /** The fields that tie each child to this record. */
  readonly link?: ((id: string) => Readonly<Record<string, unknown>>) | undefined;
  readonly children?: readonly RunStep[] | undefined;
}

export type RunStepStatus = 'waiting' | 'working' | 'done' | 'failed';

export interface RunStepState {
  readonly step: RunStep;
  readonly status: RunStepStatus;
  readonly error?: string | undefined;
  readonly createdId?: string | undefined;
}

export interface RunState {
  readonly running: boolean;
  readonly steps: readonly RunStepState[];
  readonly done: number;
  readonly failed: readonly RunStepState[];
  /** Every record exists. */
  readonly finished: boolean;
}

export interface TemplateRun {
  getState(): RunState;
  subscribe(listener: () => void): () => void;
  /** Create what does not exist yet. Called again, it leaves out what already does. */
  start(): Promise<RunState>;
}

export type CreateRecord = (
  entity: string,
  record: Record<string, unknown>,
  idempotencyKey?: string,
) => Promise<ErpRecord>;

/** Tasks made at the same time; the steps of one task go one by one, to keep their order. */
const AT_ONCE = 3;

function flatten(steps: readonly RunStep[]): RunStep[] {
  return steps.flatMap((step) => [step, ...flatten(step.children ?? [])]);
}

/**
 * Creates a tree of records, a parent before its children. Every record is sent
 * under its own idempotency key, kept while the outcome is unknown, so a retry
 * after a dropped connection finds the first one instead of adding a second.
 */
export function createTemplateRun(
  roots: readonly RunStep[],
  create: CreateRecord = createEntity,
): TemplateRun {
  const order = flatten(roots);
  const keys = new Map<string, RetryKey>(order.map((step) => [step.id, createRetryKey()]));
  const states = new Map<string, RunStepState>(
    order.map((step) => [step.id, { step, status: 'waiting' }]),
  );
  const listeners = new Set<() => void>();
  let running: Promise<RunState> | null = null;
  let snapshot = read();

  function read(): RunState {
    const steps = order.map((step) => states.get(step.id) ?? { step, status: 'waiting' as const });
    const done = steps.filter((item) => item.status === 'done').length;
    return {
      running: running !== null,
      steps,
      done,
      failed: steps.filter((item) => item.status === 'failed'),
      finished: done === steps.length,
    };
  }
  const emit = () => {
    snapshot = read();
    for (const listener of listeners) listener();
  };
  const set = (step: RunStep, next: Omit<RunStepState, 'step'>) => {
    states.set(step.id, { step, ...next });
    emit();
  };

  const make = async (
    step: RunStep,
    tie: Readonly<Record<string, unknown>>,
  ): Promise<string | null> => {
    const known = states.get(step.id);
    if (known?.status === 'done' && known.createdId) return known.createdId;
    const record = { ...step.record, ...tie };
    const key = keys.get(step.id);
    set(step, { status: 'working' });
    try {
      const saved = await create(step.entity, record, key?.keyFor(JSON.stringify(record)));
      const id = recordId(saved);
      if (!id) throw new Error('The server did not say what it saved.');
      key?.settle();
      set(step, { status: 'done', createdId: id });
      return id;
    } catch (error) {
      key?.settle(error);
      set(step, { status: 'failed', error: errorText(error, 'It could not be saved.') });
      return null;
    }
  };

  const grow = async (step: RunStep, tie: Readonly<Record<string, unknown>>): Promise<void> => {
    const id = await make(step, tie);
    const children = step.children ?? [];
    if (id === null || children.length === 0) return;
    const childTie = step.link?.(id) ?? {};
    const queue = [...children];
    const worker = async () => {
      for (let next = queue.shift(); next; next = queue.shift()) await grow(next, childTie);
    };
    await Promise.all(
      Array.from({ length: step.entity === 'Project' ? AT_ONCE : 1 }, () => worker()),
    );
  };

  return {
    getState: () => snapshot,
    subscribe(listener) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    start() {
      if (running) return running;
      for (const [id, state] of states) {
        if (state.status === 'failed') states.set(id, { step: state.step, status: 'waiting' });
      }
      running = (async () => {
        for (const root of roots) await grow(root, {});
        running = null;
        emit();
        return snapshot;
      })();
      emit();
      return running;
    },
  };
}
