import { useEffect, useMemo, useRef, useState } from 'react';
import { LayoutTemplateIcon, XIcon } from 'lucide-react';
import { TemplateGallery } from '@linearbits/shared/templates/ui';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { nounInSentence, type ErpEntityField, type ErpEntitySurface } from '@erp/kit/entity';
import { formatList } from '@erp/kit/format';
import { recordFacts, type RecordValues } from '@erp/kit/recordTemplates';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { RecordTemplateFacts } from './RecordTemplateFacts';
import { RecordTemplateSave } from './RecordTemplateSave';
import { Sheet } from './Sheet';
import { useRecordTemplates, type RecordTemplate } from './useRecordTemplates';

const CHIP_COUNT = 5;
const NO_ROWS: readonly RecordValues[] = [];

const LINK_BTN = cn(
  chromeText.xs,
  focusRing,
  'rounded px-1 py-0.5 font-medium text-ink2 underline-offset-2 hover:text-ink hover:underline pointer-coarse:min-h-11',
);

/** Templates to start a new record from: a few to pick straight away, the rest one click deeper. */
export function EntityFormTemplates({
  surface,
  activeId,
  startWith,
  kept,
  onPick,
  onReplaceKept,
}: {
  readonly surface: ErpEntitySurface;
  readonly activeId: string | null;
  /** Chosen as the form opens, from a link. */
  readonly startWith?: string | undefined;
  /** Fields that kept what was typed when the template was applied. */
  readonly kept: readonly ErpEntityField[];
  readonly onPick: (template: RecordTemplate | null) => void;
  readonly onReplaceKept: () => void;
}) {
  const { view, gallery, ranked, loading } = useRecordTemplates(surface);
  const [browsing, setBrowsing] = useState(false);
  const [editing, setEditing] = useState<RecordTemplate | null>(null);
  const active = ranked.find((item) => item.id === activeId) ?? null;
  const chips = useMemo(() => {
    const first = ranked.slice(0, CHIP_COUNT);
    return active && !first.includes(active) ? [...first.slice(0, CHIP_COUNT - 1), active] : first;
  }, [active, ranked]);
  const opened = useRef(false);
  useEffect(() => {
    // It may still be on its way, so this waits for the list that holds it.
    const wanted = opened.current ? undefined : ranked.find((item) => item.id === startWith);
    if (!wanted) return;
    opened.current = true;
    view.library.markUsed(wanted.id);
    onPick(wanted);
  }, [onPick, ranked, startWith, view.library]);
  if (ranked.length === 0) {
    // Holds the bar's place, so the fields do not jump when its chunk arrives.
    return loading ? (
      <div
        aria-hidden="true"
        className="mb-2 h-[4.75rem] rounded-[var(--radius)] border border-edge bg-panel2/60"
      />
    ) : null;
  }

  const pick = (template: RecordTemplate | null) => {
    if (template) view.library.markUsed(template.id);
    onPick(template);
  };

  return (
    <div
      role="region"
      aria-label="Templates"
      className="mb-2 rounded-[var(--radius)] border border-edge bg-panel2/60 p-2.5"
    >
      <div className="mb-1.5 flex min-h-6 items-center justify-between gap-2">
        <span
          className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink2')}
        >
          <LayoutTemplateIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          Start from a template
        </span>
        <button
          tabIndex={0}
          type="button"
          onClick={() => setBrowsing(true)}
          className={LINK_BTN}
          aria-haspopup="dialog"
        >
          {ranked.length > chips.length ? `See all ${ranked.length}` : 'Manage'}
        </button>
      </div>
      <div className="flex flex-wrap gap-1.5">
        {chips.map((template) => {
          const selected = template.id === activeId;
          return (
            <button
              tabIndex={0}
              key={template.id}
              type="button"
              aria-pressed={selected}
              title={template.description}
              onClick={() => pick(selected ? null : template)}
              className={cn(
                chromeText.xs,
                RADIUS_CTRL,
                focusRing,
                'inline-flex max-w-full items-center gap-1 border px-2.5 py-1 font-medium transition-colors motion-reduce:transition-none pointer-coarse:min-h-11',
                selected
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                  : 'border-edge bg-panel text-ink2 hover:border-edge2 hover:text-ink',
              )}
            >
              <span className="truncate">{template.title}</span>
              {selected && <XIcon aria-hidden="true" className="size-3 shrink-0" />}
            </button>
          );
        })}
      </div>
      <div role="status">
        {active && (active.description || kept.length > 0) && (
          <p className={cn(chromeText.xs, 'mt-1.5 mb-0 text-ink3')}>
            {kept.length > 0
              ? `Kept what you typed in ${formatList(kept.map((field) => field.label))}. `
              : active.description}
            {kept.length > 0 && (
              <button tabIndex={0} type="button" onClick={onReplaceKept} className={LINK_BTN}>
                Use the template’s instead
              </button>
            )}
          </p>
        )}
      </div>
      {browsing && (
        <EntityTemplateSheet
          surface={surface}
          activeId={activeId}
          gallery={gallery}
          onEdit={setEditing}
          onClose={() => setBrowsing(false)}
          onPick={(template) => {
            setBrowsing(false);
            pick(template);
          }}
        />
      )}
      <RecordTemplateSave surface={surface} editing={editing} onClose={() => setEditing(null)} />
    </div>
  );
}

function EntityTemplateSheet({
  surface,
  activeId,
  gallery,
  onEdit,
  onPick,
  onClose,
}: {
  readonly surface: ErpEntitySurface;
  readonly activeId: string | null;
  readonly gallery: ReturnType<typeof useRecordTemplates>['gallery'];
  readonly onEdit: (template: RecordTemplate) => void;
  readonly onPick: (template: RecordTemplate) => void;
  readonly onClose: () => void;
}) {
  const fallbackCurrency = useErpCompany()?.currency;
  const payloads = useMemo(
    () => gallery.templates.map((item) => item.payload),
    [gallery.templates],
  );
  const refLabels = useRefLabels(surface.fields, payloads.length ? payloads : NO_ROWS);
  const facts = useMemo(
    () =>
      new Map(
        gallery.templates.map((item) => [
          item.id,
          recordFacts(surface, item.payload, { refLabels, fallbackCurrency }),
        ]),
      ),
    [fallbackCurrency, gallery.templates, refLabels, surface],
  );
  const categories = useMemo(
    () =>
      [...new Set(gallery.templates.flatMap((item) => item.category ?? []))].map((label) => ({
        id: label,
        label,
      })),
    [gallery.templates],
  );
  const noun = nounInSentence(surface.noun);
  return (
    <Sheet
      open
      onClose={onClose}
      title={`${surface.noun} templates`}
      subtitle={`Pick one to start the ${noun}`}
    >
      <TemplateGallery
        {...gallery}
        activeId={activeId}
        categories={categories}
        onPick={onPick}
        onEdit={onEdit}
        gridClassName="@3xl:grid-cols-2"
        renderPreview={(template) => <RecordTemplateFacts facts={facts.get(template.id) ?? []} />}
      />
    </Sheet>
  );
}
