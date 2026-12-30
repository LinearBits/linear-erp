import { textOf } from './records';
import { byClock, type QueueItem, type QueueLane } from './sla';

export const QUEUE_VIEWS = ['all', 'breached', 'due_soon', 'unassigned'] as const;
export type QueueView = (typeof QUEUE_VIEWS)[number];

/** How the queue is laid out: a lane per priority, or one list across priorities. */
export const QUEUE_LAYOUTS = ['lanes', 'list'] as const;

/** The `?show=` view, `all` for anything unknown. */
export function queueView(raw: string | null): QueueView {
  return QUEUE_VIEWS.find((view) => view === raw) ?? 'all';
}

const unassigned = (item: QueueItem) => !textOf(item.record, 'assigned_to_id');

export function inQueueView(item: QueueItem, view: QueueView): boolean {
  if (view === 'breached' || view === 'due_soon') return item.clock.state === view;
  if (view === 'unassigned') return unassigned(item);
  return true;
}

interface QueueTotals {
  readonly open: number;
  readonly breached: number;
  readonly dueSoon: number;
  readonly unassigned: number;
}

export function queueTotals(lanes: readonly QueueLane[]): QueueTotals {
  let open = 0;
  let breached = 0;
  let dueSoon = 0;
  let nobody = 0;
  for (const lane of lanes) {
    open += lane.items.length;
    breached += lane.breached;
    dueSoon += lane.dueSoon;
    nobody += lane.items.filter(unassigned).length;
  }
  return { open, breached, dueSoon, unassigned: nobody };
}

/** The view's items across every lane in one list, the one closest to (or furthest past) its target first. */
export function dueFirst(lanes: readonly QueueLane[], view: QueueView): QueueItem[] {
  return lanes
    .flatMap((lane) => lane.items.filter((item) => inQueueView(item, view)))
    .sort(byClock);
}
