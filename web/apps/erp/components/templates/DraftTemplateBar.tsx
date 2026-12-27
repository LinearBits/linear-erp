import { useMemo, useState, type ReactNode } from 'react';
import { BookmarkPlusIcon, LayoutTemplateIcon, XIcon } from 'lucide-react';
import type { TemplateDefinition } from '@linearbits/shared/templates';
import { RecordTemplateDialog, TemplateGallery } from '@linearbits/shared/templates/ui';
import { Btn, chromeText, cn, focusRing, RADIUS_CTRL, useToast } from '@linearbits/sdk/ui';
import { useRankedTemplates, useTemplateGalleryActions, useTemplateLibrary } from '@/lib/templates';
import type { ErpEntityField } from '@erp/kit/entity';
import { formatList } from '@erp/kit/format';
import { pickValues, type KeepableValue, type RecordValues } from '@erp/kit/recordTemplates';
import { elsewhereNote, isFromElsewhere, TEMPLATE_COMPANY } from '@erp/kit/savedTemplates';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { RecordTemplateFacts } from '../RecordTemplateFacts';
import { Sheet } from '../Sheet';

export type DraftTemplate = TemplateDefinition<RecordValues>;

export interface DraftTemplateContext {
  readonly refLabels: ReadonlyMap<string, string>;
  readonly fallbackCurrency: string | undefined;
}

export interface DraftTemplateBarProps {
  /** Where the person's own templates of this page are kept. */
  readonly surface: string;
  /** What the page makes, as in a sentence: "purchase order". */
  readonly noun: string;
  readonly builtIn: readonly DraftTemplate[];
  /** Leaves out templates the role or the page cannot use. */
  readonly usable?: ((template: DraftTemplate) => boolean) | undefined;
  /** Which usable templates are a button here; the rest are in the list. */
  readonly near?: ((template: DraftTemplate) => boolean) | undefined;
  /** The fields of a template that name other records, to show those by name. */
  readonly refFields?: readonly ErpEntityField[] | undefined;
  /** The rows to look for those names in; the values themselves when left out. */
  readonly refRows?: ((values: RecordValues) => readonly RecordValues[]) | undefined;
  /** A template's values in words, each with whether to keep it when saving. */
  readonly describe: (
    values: RecordValues,
    context: DraftTemplateContext,
  ) => readonly KeepableValue[];
  /**
   * What a template saved in another company can still start here, or null for
   * nothing: products, customers and accounts belong to one company.
   */
  readonly elsewhere: (values: RecordValues) => RecordValues | null;
  /** What the page holds now; null while there is nothing worth keeping. */
  readonly current: RecordValues | null;
  /** Kept with every template saved here, such as the kind of document. */
  readonly fixed?: RecordValues | undefined;
  readonly category?: string | undefined;
  readonly activeId: string | null;
  /** Labels of what was typed and stayed when the template was used. */
  readonly kept: readonly string[];
  readonly onPick: (template: DraftTemplate | null) => void;
  readonly onReplaceKept: () => void;
  /** Off for a saved document: its values can become a template, but none is laid over it. */
  readonly pickable?: boolean | undefined;
  readonly children?: ReactNode;
}

const ELSEWHERE = elsewhereNote('the records and amounts of that company');
const CHIP_COUNT = 5;

const LINK_BTN = cn(
  chromeText.xs,
  focusRing,
  'rounded px-1 py-0.5 font-medium text-ink2 underline-offset-2 hover:text-ink hover:underline pointer-coarse:min-h-11',
);

/**
 * Templates of a page that writes a document line by line: a few to start
 * from, the rest one click deeper, and the page as it stands kept as another.
 */
export function DraftTemplateBar({
  surface,
  noun,
  builtIn,
  usable,
  near,
  refFields = [],
  refRows,
  describe,
  elsewhere,
  current,
  fixed,
  category,
  activeId,
  kept,
  onPick,
  onReplaceKept,
  pickable = true,
  children,
}: DraftTemplateBarProps) {
  const view = useTemplateLibrary<RecordValues>('erp', surface, builtIn, { partial: true });
  const gallery = useTemplateGalleryActions(view);
  const [browsing, setBrowsing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [editing, setEditing] = useState<DraftTemplate | null>(null);

  const company = useErpCompany()?.id;
  const stored = useRankedTemplates(view);
  const all = useMemo(
    () =>
      stored.flatMap((item) => {
        if (!isFromElsewhere(item.payload, company)) return item;
        const { [TEMPLATE_COMPANY]: _home, ...values } = item.payload;
        const payload = elsewhere(values);
        return payload ? { ...item, description: item.description ?? ELSEWHERE, payload } : [];
      }),
    [company, elsewhere, stored],
  );
  /** As it was saved, so that a new name or a copy made here loses nothing its company has. */
  const original = (template: DraftTemplate) =>
    stored.find((item) => item.id === template.id) ?? template;
  const ranked = useMemo(() => all.filter((item) => usable?.(item) ?? true), [all, usable]);
  const active = ranked.find((item) => item.id === activeId) ?? null;
  const first = ranked.filter((item) => near?.(item) ?? true).slice(0, CHIP_COUNT);
  const chips =
    active && !first.includes(active) ? [...first.slice(0, CHIP_COUNT - 1), active] : first;

  const pick = (template: DraftTemplate | null) => {
    if (template) view.library.markUsed(template.id);
    onPick(template);
  };
  const labels = { describe, refFields, refRows };
  const saveButton = (current || active) && (
    <Btn
      size="xs"
      variant="quiet"
      aria-haspopup="dialog"
      title={`Keep the lines and terms of this ${noun}`}
      disabled={!current}
      icon={<BookmarkPlusIcon aria-hidden="true" className="size-3.5" />}
      onClick={() => setSaving(true)}
    >
      Save as template
      {/* A page can have another one, for the text of its notes. */}
      <span className="sr-only">{` (whole ${noun})`}</span>
    </Btn>
  );
  const dialogs = (
    <>
      {saving && current && (
        <DraftTemplateSave
          {...labels}
          noun={noun}
          values={current}
          onClose={() => setSaving(false)}
          onSave={(title, values) => {
            const saved = view.library.save<RecordValues>({
              title,
              category,
              payload: { ...fixed, ...(company ? { [TEMPLATE_COMPANY]: company } : {}), ...values },
            });
            return `Saved “${saved.title}”. Pick it when you start a ${noun}.`;
          }}
        />
      )}
      {editing && (
        <DraftTemplateSave
          {...labels}
          key={editing.id}
          noun={noun}
          title={editing.title}
          values={editing.payload}
          onClose={() => setEditing(null)}
          onSave={(title, values) => {
            const always = Object.fromEntries(
              [TEMPLATE_COMPANY, ...Object.keys(fixed ?? {})].flatMap((key) =>
                key in editing.payload ? [[key, editing.payload[key]] as const] : [],
              ),
            );
            const saved = view.library.save<RecordValues>({
              ...editing,
              title,
              payload: { ...always, ...values },
            });
            return `Saved “${saved.title}”`;
          }}
        />
      )}
    </>
  );

  if (!pickable) {
    return current ? (
      <div data-print="hide" className="flex justify-end">
        {saveButton}
        {dialogs}
      </div>
    ) : null;
  }
  return (
    <div
      role="region"
      aria-label="Templates"
      data-print="hide"
      className="rounded-[var(--radius)] border border-edge bg-panel2/60 p-2.5"
    >
      <div className="mb-1.5 flex min-h-6 flex-wrap items-center gap-x-2 gap-y-1">
        <span
          className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink2')}
        >
          <LayoutTemplateIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          Start from a template
        </span>
        <span className="ms-auto flex items-center gap-1">
          {saveButton}
          <button
            tabIndex={0}
            type="button"
            onClick={() => setBrowsing(true)}
            className={LINK_BTN}
            aria-haspopup="dialog"
          >
            {ranked.length > chips.length ? `See all ${ranked.length}` : 'Manage'}
          </button>
        </span>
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
              ? `Kept what you typed in ${formatList([...kept])}. `
              : active.description}
            {kept.length > 0 && (
              <button tabIndex={0} type="button" onClick={onReplaceKept} className={LINK_BTN}>
                Use the template’s instead
              </button>
            )}
          </p>
        )}
      </div>
      {children}
      {browsing && (
        <DraftTemplateSheet
          {...labels}
          noun={noun}
          templates={ranked}
          gallery={{ ...gallery, onDuplicate: (item) => gallery.onDuplicate(original(item)) }}
          activeId={activeId}
          onEdit={(item) => setEditing(original(item))}
          onClose={() => setBrowsing(false)}
          onPick={(template) => {
            setBrowsing(false);
            pick(template);
          }}
        />
      )}
      {dialogs}
    </div>
  );
}

type Labels = Pick<DraftTemplateBarProps, 'describe' | 'refFields' | 'refRows'>;

function useDescribed({ refFields = [], refRows }: Labels, all: readonly RecordValues[]) {
  const rows = useMemo(() => (refRows ? all.flatMap(refRows) : all), [all, refRows]);
  const refLabels = useRefLabels(refFields, rows);
  const fallbackCurrency = useErpCompany()?.currency;
  return useMemo(() => ({ refLabels, fallbackCurrency }), [fallbackCurrency, refLabels]);
}

function DraftTemplateSave({
  noun,
  values,
  title,
  onSave,
  onClose,
  ...labels
}: Labels & {
  readonly noun: string;
  readonly values: RecordValues;
  readonly title?: string | undefined;
  /** Keeps the template and says so. Throws an `Error` that tells the person why it cannot. */
  readonly onSave: (title: string, values: RecordValues) => string;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  // The page goes on changing behind the dialog; what is saved is what it showed.
  const [shown] = useState(() => [values]);
  const context = useDescribed(labels, shown);
  const fields = shown.flatMap((item) => labels.describe(item, context));
  return (
    <RecordTemplateDialog
      open
      onClose={onClose}
      noun={noun}
      suggestedTitle={title}
      fields={title ? fields.map((field) => ({ ...field, keep: true })) : fields}
      onSave={({ title: name, keys }) =>
        toast.push(onSave(name, pickValues(fields, keys)), 'success')
      }
    />
  );
}

function DraftTemplateSheet({
  noun,
  templates,
  gallery,
  activeId,
  onEdit,
  onPick,
  onClose,
  ...labels
}: Labels & {
  readonly noun: string;
  readonly templates: readonly DraftTemplate[];
  readonly gallery: ReturnType<typeof useTemplateGalleryActions<RecordValues>>;
  readonly activeId: string | null;
  readonly onEdit: (template: DraftTemplate) => void;
  readonly onPick: (template: DraftTemplate) => void;
  readonly onClose: () => void;
}) {
  const payloads = useMemo(() => templates.map((item) => item.payload), [templates]);
  const context = useDescribed(labels, payloads);
  const categories = useMemo(
    () =>
      [...new Set(templates.flatMap((item) => item.category ?? []))].map((label) => ({
        id: label,
        label,
      })),
    [templates],
  );
  return (
    <Sheet
      open
      onClose={onClose}
      title="Templates"
      subtitle={`Pick one to start the ${noun}. Those you save follow your account; colleagues do not see them.`}
    >
      <TemplateGallery
        {...gallery}
        templates={templates}
        activeId={activeId}
        categories={categories}
        onPick={onPick}
        onEdit={onEdit}
        gridClassName="@3xl:grid-cols-2"
        renderPreview={(template) => (
          <RecordTemplateFacts facts={labels.describe(template.payload, context)} />
        )}
      />
    </Sheet>
  );
}
