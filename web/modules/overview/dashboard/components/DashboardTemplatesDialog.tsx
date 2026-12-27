import { useEffect, useId, useRef, useState, type RefObject } from 'react';
import { ArrowLeftIcon } from 'lucide-react';
import {
  RecordTemplateDialog,
  TemplateGallery,
  type RecordTemplateField,
} from '@linearbits/shared/templates/ui';
import {
  Btn,
  chromeText,
  cn,
  DialogFooter,
  DialogHeader,
  SectionedDialog,
  useToast,
} from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { widgetMeta, type DashboardWidgetId } from '../lib/dashboardLayout';
import {
  DASHBOARD_TEMPLATE_CATEGORIES,
  knownWidgets,
  layoutFromTemplate,
  periodName,
  sameBoard,
  templateWidgets,
  type DashboardTemplate,
  type DashboardTemplatePayload,
} from '../lib/dashboardTemplates';
import { widgetBlock, type WidgetViewer } from '../lib/widgetAccess';
import { useDashboardTemplates, type DashboardBoard } from '../hooks/useDashboardTemplates';
import { DashboardLayoutPicture } from './DashboardLayoutPicture';
import { DashboardTemplateDetail } from './DashboardTemplateDetail';

const SHOWN_NAMES = 3;

/** "Headline figures, Best sellers, Shortcuts and 2 more". */
function widgetNames(payload: DashboardTemplatePayload): string {
  const names = knownWidgets(payload).map((widget) => widgetMeta(widget.id).title);
  const more = names.length - SHOWN_NAMES;
  return more > 0 ? `${names.slice(0, SHOWN_NAMES).join(', ')} and ${more} more` : names.join(', ');
}

const onOff = (value: boolean) => (value ? 'On' : 'Off');

function templateFields(payload: DashboardTemplatePayload): readonly RecordTemplateField[] {
  const period = periodName(payload.period);
  return [
    { key: 'widgets', label: 'Widgets', display: widgetNames(payload), keep: true },
    ...(period ? [{ key: 'period', label: 'Period', display: period, keep: true }] : []),
    ...(payload.charts === undefined
      ? []
      : [{ key: 'charts', label: 'Trend charts', display: onOff(payload.charts), keep: true }]),
    ...(payload.comparisons === undefined
      ? []
      : [
          {
            key: 'comparisons',
            label: 'Compare with the period before',
            display: onOff(payload.comparisons),
            keep: true,
          },
        ]),
  ];
}

/** Only the parts a person ticked. */
function keptPayload(
  payload: DashboardTemplatePayload,
  keys: readonly string[],
): DashboardTemplatePayload {
  if (!keys.includes('widgets')) {
    throw new Error('Keep the widgets. A dashboard template is made of them.');
  }
  return {
    widgets: payload.widgets,
    ...(keys.includes('period') ? { period: payload.period } : {}),
    ...(keys.includes('charts') ? { charts: payload.charts } : {}),
    ...(keys.includes('comparisons') ? { comparisons: payload.comparisons } : {}),
    ...(payload.companyWidgets ? { companyWidgets: payload.companyWidgets } : {}),
  };
}

type Draft = Pick<DashboardTemplate, 'payload'> & Partial<DashboardTemplate>;

/**
 * Ready dashboards by role and the person's own. Picking one shows what it
 * holds; using it changes this person's arrangement only, with an Undo.
 */
export function DashboardTemplatesDialog({
  open,
  onClose,
  board,
  viewer,
  canConfigure,
  restoreFocusTo,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly board: DashboardBoard;
  readonly viewer: WidgetViewer;
  readonly canConfigure: boolean;
  readonly restoreFocusTo?: RefObject<HTMLElement | null> | undefined;
}) {
  const titleId = useId();
  const toast = useToast();
  const { view, gallery, use } = useDashboardTemplates(board);
  const [picked, setPicked] = useState<DashboardTemplate | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  const pickedId = picked?.id ?? null;
  const lastPicked = useRef<string | null>(null);

  // Swapping the list for a template (and back) removes the button that was pressed.
  useEffect(() => {
    if (lastPicked.current === pickedId) return;
    lastPicked.current = pickedId;
    bodyRef.current?.scrollTo({ top: 0 });
    bodyRef.current?.focus();
  }, [pickedId]);

  const close = () => {
    setPicked(null);
    onClose();
  };
  const blockOf = (id: DashboardWidgetId) => widgetBlock(id, viewer);
  const mine: DashboardTemplatePayload = {
    widgets: templateWidgets(board.layout),
    period: board.period,
    charts: board.display.charts,
    comparisons: board.display.comparisons,
  };
  const current = view.templates.find((item) =>
    sameBoard(layoutFromTemplate(item.payload), board.layout),
  );

  return (
    <>
      <SectionedDialog
        open={open}
        onClose={close}
        size="xlarge"
        labelledBy={titleId}
        restoreFocusTo={restoreFocusTo}
      >
        <DialogHeader
          id={titleId}
          title={picked ? picked.title : 'Dashboard templates'}
          description={
            picked
              ? picked.when
              : 'Start from a dashboard made for your work. It changes yours only.'
          }
          onClose={close}
        />
        <div
          ref={bodyRef}
          tabIndex={-1}
          className="min-h-0 flex-1 overflow-y-auto p-4 outline-none"
        >
          {picked ? (
            <DashboardTemplateDetail
              template={picked}
              blockOf={blockOf}
              canConfigure={canConfigure}
              onLeave={close}
            />
          ) : (
            <TemplateGallery
              {...gallery}
              categories={DASHBOARD_TEMPLATE_CATEGORIES}
              activeId={current?.id}
              searchLabel="Search dashboard templates"
              searchPlaceholder="Finance, warehouse, morning"
              onPick={setPicked}
              onEdit={setDraft}
              {...(mine.widgets.length > 0 ? { onCreate: () => setDraft({ payload: mine }) } : {})}
              createLabel="Save mine as a template"
              renderPreview={(template) => (
                <DashboardLayoutPicture
                  widgets={knownWidgets(template.payload)}
                  isBlocked={(id) => blockOf(id) !== null}
                />
              )}
              renderMeta={(template) => {
                const widgets = knownWidgets(template.payload);
                const blocked = widgets.filter((widget) => blockOf(widget.id)).length;
                const period = periodName(template.payload.period);
                return [
                  countOf(widgets.length, 'widget'),
                  ...(period ? [period] : []),
                  ...(blocked > 0 ? [`${blocked} not shown to you`] : []),
                ].join(' · ');
              }}
            />
          )}
        </div>
        {picked && (
          <DialogFooter>
            <p className={cn(chromeText.xs, 'm-0 me-auto text-ink3')}>
              {pickedId === current?.id
                ? 'Your dashboard has these widgets now.'
                : 'Replaces your own arrangement. You can undo it right after.'}
            </p>
            <Btn
              icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
              onClick={() => setPicked(null)}
            >
              All templates
            </Btn>
            <Btn
              variant="primary"
              onClick={() => {
                use(picked);
                close();
              }}
            >
              Use this dashboard
            </Btn>
          </DialogFooter>
        )}
      </SectionedDialog>
      <RecordTemplateDialog
        open={draft !== null}
        onClose={() => setDraft(null)}
        noun="dashboard"
        suggestedTitle={draft?.title}
        fields={draft ? templateFields(draft.payload) : []}
        onSave={({ title, keys }) => {
          if (!draft) return;
          const { id, description, when, category, tags } = draft;
          const saved = view.library.save<DashboardTemplatePayload>({
            title,
            description,
            when,
            category,
            tags,
            payload: keptPayload(draft.payload, keys),
            ...(id ? { id } : {}),
          });
          toast.push(
            id ? `Changed “${saved.title}”` : `Saved “${saved.title}” to your templates`,
            'success',
          );
        }}
      />
    </>
  );
}
