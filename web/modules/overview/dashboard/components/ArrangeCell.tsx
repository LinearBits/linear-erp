import { useState, type DragEvent, type ReactNode } from 'react';
import {
  ArrowLeftIcon,
  ArrowRightIcon,
  EyeOffIcon,
  GripVerticalIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { canResize, type DashboardWidgetId, type WidgetSpan } from '../lib/dashboardLayout';
import { SPAN_CLASS } from '@erp/components/customWidgets/WidgetFrame';
import { IconButton, SpanPicker } from './ArrangeControls';

const DRAG_TYPE = 'application/x-erp-dashboard-cell';

/** The widget being dragged on the board, shared by every cell within the runtime. */
const DASHBOARD_DRAG_TOKEN = createRuntimeToken<{ id: DashboardWidgetId | null }>(
  'erp:dashboard-drag',
);

/**
 * A widget on the dashboard while the viewer arranges it in place: a bar to
 * drag it by, move it earlier or later, set its width, or hide it. Dropping
 * a widget on another puts it before that one. The cell carries
 * `data-arrange-cell` and its hide button `data-control="hide"`, so the board
 * can hand focus on once a hidden cell leaves.
 */
export function ArrangeCell({
  id,
  title,
  icon: Icon,
  span,
  first,
  last,
  onMove,
  onPlaceBefore,
  onResize,
  onHide,
  children,
}: {
  readonly id: DashboardWidgetId;
  readonly title: string;
  readonly icon: LucideIcon;
  readonly span: WidgetSpan;
  readonly first: boolean;
  readonly last: boolean;
  readonly onMove: (delta: -1 | 1) => void;
  readonly onPlaceBefore: (dragged: DashboardWidgetId) => void;
  readonly onResize: (span: WidgetSpan) => void;
  readonly onHide: () => void;
  readonly children: ReactNode;
}) {
  const runtime = useAppRuntime();
  const dragState = runtime.get(DASHBOARD_DRAG_TOKEN, () => ({ id: null }));
  const [over, setOver] = useState(false);
  const [lifted, setLifted] = useState(false);
  const onDrop = (event: DragEvent<HTMLElement>) => {
    event.preventDefault();
    setOver(false);
    const dragged = (event.dataTransfer.getData(DRAG_TYPE) as DashboardWidgetId) || dragState.id;
    dragState.id = null;
    if (dragged && dragged !== id) onPlaceBefore(dragged);
  };
  return (
    <div
      data-arrange-cell={id}
      role="group"
      aria-label={`${title} (arranging)`}
      onDragOver={(event) => {
        if (!dragState.id || dragState.id === id) return;
        event.preventDefault();
        event.dataTransfer.dropEffect = 'move';
        setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={onDrop}
      className={cn(
        'flex min-w-0 flex-col gap-1.5 rounded-[var(--radius)] border border-dashed border-[var(--eh-line)] bg-[var(--eh-soft)] p-1.5 transition-shadow motion-reduce:transition-none',
        SPAN_CLASS[span],
        over && 'ring-2 ring-[var(--eh)] ring-inset',
        lifted && 'opacity-40',
      )}
    >
      <div
        draggable
        onDragStart={(event) => {
          event.dataTransfer.setData(DRAG_TYPE, id);
          event.dataTransfer.effectAllowed = 'move';
          dragState.id = id;
          setLifted(true);
        }}
        onDragEnd={() => {
          dragState.id = null;
          setLifted(false);
        }}
        data-print="hide"
        className="flex min-w-0 cursor-grab flex-wrap items-center gap-1 rounded-[calc(var(--radius)-2px)] bg-panel px-1.5 py-1 active:cursor-grabbing"
      >
        <GripVerticalIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
        <Icon aria-hidden="true" className="size-3.5 shrink-0 text-[var(--eh-ink)]" />
        <span className={cn(chromeText.xs, 'min-w-0 flex-1 basis-20 font-semibold text-ink')}>
          {title}
        </span>
        {canResize(id) && <SpanPicker title={title} value={span} onChange={onResize} />}
        <IconButton
          label={`Move ${title} earlier`}
          icon={ArrowLeftIcon}
          mirror
          control="move"
          disabled={first}
          onClick={() => onMove(-1)}
        />
        <IconButton
          label={`Move ${title} later`}
          icon={ArrowRightIcon}
          mirror
          control="move"
          disabled={last}
          onClick={() => onMove(1)}
        />
        <IconButton label={`Hide ${title}`} icon={EyeOffIcon} control="hide" onClick={onHide} />
      </div>
      {/* A preview: its links and buttons wait until arranging is done. */}
      <div inert className="min-w-0 select-none">
        {children}
      </div>
    </div>
  );
}
