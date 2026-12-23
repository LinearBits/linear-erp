import { MessageSquareIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { hueForName, initialsOf } from '@linearbits/sdk';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { FieldValue } from '@erp/components/FieldValue';
import { CHIP_TONE } from '@erp/components/tones';
import { text } from '../lib/records';
import { dueInfo, TASK_COLUMNS } from '../lib/workBoard';
import { PRIORITY_OPTIONS } from '../tasks';

const PRIORITY_FIELD: ErpEntityField = {
  key: 'priority',
  label: 'Priority',
  type: 'enum',
  options: PRIORITY_OPTIONS,
};

const NO_REFS: ReadonlyMap<string, string> = new Map();

/** Fields every task card and row reads. */
export const TASK_CARD_FIELDS = [
  'id',
  'title',
  'status',
  'priority',
  'due_at',
  'progress',
  'assigned_to',
  'assigned_to_name',
  'linked_entity_name',
  'estimated_hours',
  'actual_hours',
  'created_at',
] as const;

/** A person's initials on their own hue. */
export function Avatar({
  name,
  size = 'sm',
}: {
  readonly name: string;
  readonly size?: 'sm' | 'md';
}) {
  return (
    <span
      title={name}
      data-erp-hue={hueForName(name)}
      className={cn(
        chromeText.xs,
        'grid shrink-0 place-items-center rounded-full bg-[image:var(--eh-grad)] font-semibold text-[var(--eh-contrast)]',
        size === 'md' ? 'size-7' : 'size-6',
      )}
    >
      <span aria-hidden="true">{initialsOf(name)}</span>
    </span>
  );
}

/** The dashed "?" that stands in for nobody. */
export function NobodyAvatar() {
  return (
    <span
      aria-hidden="true"
      className="grid size-6 shrink-0 place-items-center rounded-full border border-dashed border-edge2 text-ink3"
    >
      ?
    </span>
  );
}

export function PriorityValue({
  task,
  currency,
}: {
  readonly task: ErpRecord;
  readonly currency: string | undefined;
}) {
  return (
    <FieldValue
      field={PRIORITY_FIELD}
      record={task}
      context={{ refLabels: NO_REFS, fallbackCurrency: currency }}
    />
  );
}

/**
 * "Overdue 3 d", "Due tomorrow"… in its urgency tone, with the full due date
 * and time as its tooltip; nothing when done or undated.
 */
export function DueChip({ task }: { readonly task: ErpRecord }) {
  const due = dueInfo(task);
  if (!due) return null;
  const at = new Date(String(task['due_at']));
  return (
    <Chip tone={CHIP_TONE[due.tone]} icon={null}>
      <time dateTime={at.toISOString()} title={formatDateTime(at)}>
        {due.label}
      </time>
    </Chip>
  );
}

/** The board stage a task is in, as a toned dot and its name. */
export function StageLabel({
  task,
  className,
}: {
  readonly task: ErpRecord;
  readonly className?: string | undefined;
}) {
  const stage = TASK_COLUMNS.find((c) => c.id === text(task, 'status'));
  if (!stage) return null;
  return (
    <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3', className)}>
      <span aria-hidden="true" data-tone={stage.tone} className="erp-dot size-1.5 rounded-full" />
      {stage.title}
    </span>
  );
}

/** Opens a task's discussion without following the card's link. */
export function CommentsButton({
  task,
  onOpen,
  className,
}: {
  readonly task: ErpRecord;
  readonly onOpen: (task: ErpRecord) => void;
  readonly className?: string | undefined;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        onOpen(task);
      }}
      aria-label={`Comments for ${text(task, 'title') || 'task'}`}
      title="Task discussion"
      className={cn(
        chromeText.xs,
        focusRing,
        'grid size-7 shrink-0 place-items-center rounded-[calc(var(--radius)-2px)] text-ink3 hover:bg-panel2 hover:text-ink',
        className,
      )}
    >
      <MessageSquareIcon aria-hidden="true" className="size-3.5" />
    </button>
  );
}
