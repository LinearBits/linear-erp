import { useId, useRef, useState, type DragEvent } from 'react';
import {
  ArrowDownIcon,
  ArrowUpIcon,
  GripVerticalIcon,
  LayoutGridIcon,
  LayoutTemplateIcon,
  RotateCcwIcon,
} from 'lucide-react';
import { announce, Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpDialog } from '@erp/components/ErpDialog';
import { ErpSwitch } from '@erp/components/PageKit';
import { countOf, formatCount } from '@erp/kit/format';
import {
  canResize,
  isDefaultLayout,
  moveWidget,
  placeWidget,
  resizeWidget,
  toggleWidget,
  visibleWidgets,
  widgetMeta,
  widgetSpan,
  DEFAULT_DASHBOARD_LAYOUT,
  type DashboardLayout,
  type DashboardWidgetId,
} from '../lib/dashboardLayout';
import type { DashboardDisplay } from '../hooks/useDashboardDisplay';
import { announceMove, IconButton, SpanPicker } from './ArrangeControls';
import { WIDGET_ICONS } from './widgetIcons';

const DRAG_TYPE = 'application/x-erp-dashboard-widget';

/**
 * The widget catalog (linear-erp WidgetCatalog / DashboardDesigner): how the
 * widgets draw, then every widget the dashboard offers, shown or hidden, in
 * the viewer's order (drag a row, or use its arrows) and at the width they pick.
 */
export function WidgetCatalogSheet({
  open,
  onClose,
  layout,
  onChange,
  display,
  onTemplates,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly layout: DashboardLayout;
  readonly onChange: (change: (layout: DashboardLayout) => DashboardLayout) => void;
  readonly display: DashboardDisplay;
  /** Opens the ready dashboards instead of this sheet. */
  readonly onTemplates?: (() => void) | undefined;
}) {
  const widgetsId = useId();
  const shown = visibleWidgets(layout).length;
  const isDefault = isDefaultLayout(layout) && display.charts && display.comparisons;
  const [dragging, setDragging] = useState<DashboardWidgetId | null>(null);
  const [over, setOver] = useState<DashboardWidgetId | null>(null);
  const doneRef = useRef<HTMLButtonElement>(null);

  const drop = (event: DragEvent<HTMLElement>, target: DashboardWidgetId) => {
    event.preventDefault();
    const id = (event.dataTransfer.getData(DRAG_TYPE) as DashboardWidgetId) || dragging;
    setDragging(null);
    setOver(null);
    if (id && id !== target)
      onChange((current) => placeWidget(current, id, current.order.indexOf(target)));
  };

  const move = (id: DashboardWidgetId, index: number, delta: -1 | 1) => {
    onChange((current) => moveWidget(current, id, delta));
    announceMove(widgetMeta(id).title, index + delta + 1, layout.order.length);
  };

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="xlarge"
      leading={
        <span className="erp-chip hidden size-8 sm:grid">
          <LayoutGridIcon className="size-4" aria-hidden="true" />
        </span>
      }
      title="Customize the dashboard"
      subtitle={`${formatCount(shown)} of ${countOf(layout.order.length, 'widget')} shown`}
      className="md:max-w-[min(62rem,calc(100vw-2rem))]"
      headerActions={
        onTemplates && (
          <Btn
            icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
            aria-label="See templates"
            size="sm"
            onClick={onTemplates}
          >
            Templates
          </Btn>
        )
      }
      footer={
        <>
          <Btn
            variant="ghost"
            className="me-auto"
            icon={<RotateCcwIcon className="size-3.5" />}
            disabled={isDefault}
            onClick={() => {
              onChange(() => DEFAULT_DASHBOARD_LAYOUT);
              display.setCharts(true);
              display.setComparisons(true);
              announce('The dashboard is back to its default widgets.');
              doneRef.current?.focus();
            }}
          >
            Reset to default
          </Btn>
          <Btn ref={doneRef} variant="primary" onClick={onClose}>
            Done
          </Btn>
        </>
      }
    >
      <div className="flex min-w-0 flex-col gap-3">
        <section
          aria-label="Display"
          className="grid grid-cols-1 gap-2 rounded-[var(--radius)] border border-edge bg-panel2/40 px-3 py-2 sm:grid-cols-2 sm:gap-5"
        >
          <ErpSwitch label="Trend charts" checked={display.charts} onChange={display.setCharts} />
          <ErpSwitch
            label="Compare with the previous period"
            checked={display.comparisons}
            onChange={display.setComparisons}
          />
        </section>
        <section aria-labelledby={widgetsId} className="flex min-w-0 flex-col gap-2">
          <div className="flex flex-wrap items-center justify-between gap-1">
            <h3 id={widgetsId} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
              Widgets
            </h3>
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              S: 1 column · M: 2 columns · L: full width
            </p>
          </div>
          <ol
            className="grid grid-cols-1 gap-2 @min-[48rem]:grid-cols-2"
            aria-label="Dashboard widgets"
          >
            {layout.order.map((id, index) => {
              const meta = widgetMeta(id);
              const Icon = WIDGET_ICONS[id];
              const visible = !layout.hidden.includes(id);
              const inputId = `dashboard-widget-${id}`;
              return (
                <li
                  key={id}
                  draggable
                  onDragStart={(event) => {
                    event.dataTransfer.setData(DRAG_TYPE, id);
                    event.dataTransfer.effectAllowed = 'move';
                    setDragging(id);
                  }}
                  onDragEnd={() => {
                    setDragging(null);
                    setOver(null);
                  }}
                  onDragOver={(event) => {
                    if (!dragging || dragging === id) return;
                    event.preventDefault();
                    event.dataTransfer.dropEffect = 'move';
                    setOver(id);
                  }}
                  onDragLeave={() => setOver((current) => (current === id ? null : current))}
                  onDrop={(event) => drop(event, id)}
                  className={cn(
                    'flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 rounded-[var(--radius)] border px-2.5 py-1.5 transition-colors motion-reduce:transition-none',
                    visible
                      ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]'
                      : 'border-edge bg-panel2',
                    dragging === id && 'opacity-40',
                    over === id && 'ring-2 ring-[var(--eh)] ring-inset',
                  )}
                >
                  <GripVerticalIcon
                    aria-hidden="true"
                    className="size-3.5 shrink-0 cursor-grab text-ink3 active:cursor-grabbing pointer-coarse:hidden"
                  />
                  <input
                    id={inputId}
                    type="checkbox"
                    checked={visible}
                    aria-description={meta.description}
                    onChange={() => onChange((current) => toggleWidget(current, id))}
                    className="size-4 shrink-0 accent-[var(--eh)]"
                  />
                  <span aria-hidden="true" className="erp-chip size-6">
                    <Icon className="size-3.5" />
                  </span>
                  <label
                    htmlFor={inputId}
                    title={meta.description}
                    className={cn(
                      chromeText.sm,
                      'min-w-0 flex-[1_1_9rem] cursor-pointer py-1 font-medium text-ink',
                    )}
                  >
                    {meta.title}
                  </label>
                  <span className="ms-auto flex shrink-0 items-center gap-2 pointer-coarse:[&_button]:min-h-10 pointer-coarse:[&_button]:min-w-10">
                    {canResize(id) ? (
                      <SpanPicker
                        title={meta.title}
                        value={widgetSpan(layout, id)}
                        onChange={(span) => onChange((current) => resizeWidget(current, id, span))}
                      />
                    ) : (
                      <span className={cn(chromeText.xs, 'text-ink3')}>Full width</span>
                    )}
                    <span className="flex items-center">
                      <IconButton
                        label={`Move ${meta.title} up`}
                        icon={ArrowUpIcon}
                        control="move"
                        disabled={index === 0}
                        onClick={() => move(id, index, -1)}
                      />
                      <IconButton
                        label={`Move ${meta.title} down`}
                        icon={ArrowDownIcon}
                        control="move"
                        disabled={index === layout.order.length - 1}
                        onClick={() => move(id, index, 1)}
                      />
                    </span>
                  </span>
                </li>
              );
            })}
          </ol>
        </section>
      </div>
    </ErpDialog>
  );
}
