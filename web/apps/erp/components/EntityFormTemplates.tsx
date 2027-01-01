import { Suspense, useEffect, useMemo, useRef, useState } from 'react';
import {
  ChevronDownIcon,
  ChevronRightIcon,
  LayoutTemplateIcon,
  Share2Icon,
  Trash2Icon,
  UsersIcon,
  XIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, RADIUS_CTRL, useToast } from '@linearbits/sdk/ui';
import { nounInSentence, type ErpEntityField, type ErpEntitySurface } from '@erp/kit/entity';
import { formatList } from '@erp/kit/format';
import { elsewhereNote } from '@erp/kit/savedTemplates';
import { RecordTemplateGallery, RecordTemplateSave } from './lazyTemplates';
import { Sheet } from './Sheet';
import { useRecordTemplates, type RecordTemplate } from './useRecordTemplates';

const CHIP_COUNT = 5;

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
  headless = false,
  onPick,
  onReplaceKept,
}: {
  readonly surface: ErpEntitySurface;
  readonly activeId: string | null;
  /** Chosen as the form opens, from a link or side rail. */
  readonly startWith?: string | undefined;
  /** Fields that kept what was typed when the template was applied. */
  readonly kept: readonly ErpEntityField[];
  /** When true, applies `startWith` and renders only the kept-fields notice (side rail owns the picker UI). */
  readonly headless?: boolean | undefined;
  readonly onPick: (template: RecordTemplate | null) => void;
  readonly onReplaceKept: () => void;
}) {
  const {
    view,
    gallery,
    ranked,
    loading,
    sharing,
    personalCount,
    sharedCount,
    personalTemplates,
    sharedTemplates,
    shareToCompany,
    importPersonalToCompany,
    removeServerTemplate,
    updateServerTemplate,
  } = useRecordTemplates(surface);
  const { push } = useToast();
  const [expanded, setExpanded] = useState(true);
  const [browsing, setBrowsing] = useState(false);
  const [editing, setEditing] = useState<RecordTemplate | null>(null);
  const active = ranked.find((item) => item.id === activeId) ?? null;
  const leftOut = active?.leftOut ?? [];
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
  if (headless) {
    if (!active || (leftOut.length === 0 && kept.length === 0)) return null;
    return (
      <div
        role="status"
        className="mb-2 rounded-[var(--radius)] border border-edge bg-panel2/60 px-2.5 py-1.5"
      >
        {leftOut.length > 0 && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            {elsewhereNote(`the records picked in ${formatList([...leftOut])}`)}
          </p>
        )}
        {kept.length > 0 && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            Kept what you typed in {formatList(kept.map((field) => field.label))}.{' '}
            <button tabIndex={0} type="button" onClick={onReplaceKept} className={LINK_BTN}>
              Use the template’s instead
            </button>
          </p>
        )}
      </div>
    );
  }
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
      <div className={cn('flex min-h-6 items-center justify-between gap-2', expanded && 'mb-1.5')}>
        <button
          tabIndex={0}
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpanded((prev) => !prev)}
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex items-center gap-1.5 rounded px-1 py-0.5 font-medium text-ink2 hover:text-ink',
          )}
        >
          {expanded ? (
            <ChevronDownIcon aria-hidden="true" className="size-3.5 text-ink3" />
          ) : (
            <ChevronRightIcon aria-hidden="true" className="size-3.5 text-ink3" />
          )}
          <LayoutTemplateIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          Start from a template
          {sharedCount > 0 && (
            <Chip tone="muted">
              <UsersIcon aria-hidden="true" className="size-3" />
              {sharedCount} shared
            </Chip>
          )}
        </button>
        <div className="flex items-center gap-1.5">
          {personalCount > 0 && (
            <button
              tabIndex={0}
              type="button"
              disabled={sharing}
              onClick={() => {
                void importPersonalToCompany()
                  .then((count) => {
                    if (count > 0) {
                      push(
                        `Shared ${count} personal template${count === 1 ? '' : 's'} with your company.`,
                        'success',
                      );
                    }
                  })
                  .catch((err) => {
                    push(
                      err instanceof Error
                        ? err.message
                        : 'Could not share templates with your company.',
                      'error',
                    );
                  });
              }}
              className={LINK_BTN}
            >
              <Share2Icon aria-hidden="true" className="mr-0.5 inline size-3" />
              Share personal
            </button>
          )}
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
      </div>
      {expanded && (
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
                {template.visibility === 'company' && (
                  <UsersIcon aria-hidden="true" className="size-3 shrink-0 opacity-70" />
                )}
                {selected && <XIcon aria-hidden="true" className="size-3 shrink-0" />}
              </button>
            );
          })}
        </div>
      )}
      <div role="status">
        {leftOut.length > 0 && (
          <p className={cn(chromeText.xs, 'mt-1.5 mb-0 text-ink3')}>
            {elsewhereNote(`the records picked in ${formatList([...leftOut])}`)}
          </p>
        )}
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
        <Sheet
          open
          size="lg"
          onClose={() => setBrowsing(false)}
          title={`${surface.noun} templates`}
          subtitle={`Pick one to start the ${nounInSentence(surface.noun)}`}
        >
          <Suspense fallback={null}>
            <RecordTemplateGallery
              surface={surface}
              gallery={gallery}
              activeId={activeId}
              onEdit={setEditing}
              onPick={(template) => {
                setBrowsing(false);
                pick(template);
              }}
              gridClassName="@3xl:grid-cols-2"
            />
          </Suspense>
          {(personalTemplates.length > 0 || sharedTemplates.length > 0) && (
            <section
              aria-label="Company template sharing"
              className="mt-4 border-t border-edge pt-3"
            >
              <h3 className={cn(chromeText.xs, 'm-0 mb-2 font-semibold text-ink2')}>
                Company sharing
              </h3>
              <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
                {sharedTemplates.map((template) => (
                  <li
                    key={template.id}
                    className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] border border-edge bg-panel2/50 px-2.5 py-1.5"
                  >
                    <span
                      className={cn(
                        chromeText.xs,
                        'inline-flex min-w-0 items-center gap-1.5 text-ink',
                      )}
                    >
                      <UsersIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
                      <span className="truncate font-medium">{template.title}</span>
                      <Chip tone="muted">Shared</Chip>
                    </span>
                    <Btn
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={sharing || !template.serverId}
                      aria-label={`Remove shared template ${template.title}`}
                      onClick={() => {
                        if (!template.serverId) return;
                        void removeServerTemplate(template.serverId)
                          .then(() =>
                            push(`Removed shared template “${template.title}”.`, 'success'),
                          )
                          .catch((err) =>
                            push(
                              err instanceof Error
                                ? err.message
                                : 'Could not remove shared template.',
                              'error',
                            ),
                          );
                      }}
                    >
                      <Trash2Icon aria-hidden="true" className="size-3.5" />
                      Remove
                    </Btn>
                  </li>
                ))}
                {personalTemplates.map((template) => (
                  <li
                    key={template.id}
                    className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] border border-edge bg-panel px-2.5 py-1.5"
                  >
                    <span
                      className={cn(
                        chromeText.xs,
                        'inline-flex min-w-0 items-center gap-1.5 text-ink',
                      )}
                    >
                      <span className="truncate font-medium">{template.title}</span>
                      <Chip tone="muted">Personal</Chip>
                    </span>
                    <Btn
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={sharing}
                      aria-label={`Share ${template.title} with company`}
                      onClick={() => {
                        void shareToCompany(template)
                          .then((ok) => {
                            if (ok)
                              push(`Shared “${template.title}” with your company.`, 'success');
                          })
                          .catch((err) =>
                            push(
                              err instanceof Error ? err.message : 'Could not share template.',
                              'error',
                            ),
                          );
                      }}
                    >
                      <Share2Icon aria-hidden="true" className="size-3.5" />
                      Share
                    </Btn>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </Sheet>
      )}
      {editing && (
        <Suspense fallback={null}>
          <RecordTemplateSave
            surface={surface}
            editing={editing}
            onUpdateServer={editing.serverId ? updateServerTemplate : undefined}
            onClose={() => setEditing(null)}
          />
        </Suspense>
      )}
    </div>
  );
}
