import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { PlusIcon, SparklesIcon } from 'lucide-react';
import { chromeText, cn, EmptyStatePresentational, focusRing } from '@linearbits/sdk/ui';
import { Field, INPUT_CLS } from '@linearbits/design/ui/formControls';
import { useMediaQuery } from '@/lib/utils/useMediaQuery';
import { countOf, formatCount } from '@erp/kit/format';
import { nounInSentence } from '@erp/kit/entity';
import { withTemplate } from '@erp/kit/templateLinks';
import { matchTerms } from '@erp/kit/termSearch';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpColumns, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RecordTemplateGallery } from '@erp/components/RecordTemplateGallery';
import { RecordTemplateSave } from '@erp/components/RecordTemplateSave';
import { useRecordTemplates, type RecordTemplate } from '@erp/components/useRecordTemplates';
import { useTemplateDirectory, type ListedKind } from '../hooks/useTemplateDirectory';

const COLUMNS = '16rem minmax(0, 1fr)';
/** Enough to scan; a longer list means the search needs another word. */
const MAX_FOUND = 60;

/** One kind's templates, with everything the form's own list can do. */
function KindTemplates({
  kind,
  onFirstSaved,
}: {
  readonly kind: ListedKind;
  readonly onFirstSaved: () => Promise<void>;
}) {
  const { surface, createHref } = kind;
  const navigate = useNavigate();
  const { gallery } = useRecordTemplates(surface);
  // The list beside it knows only the kinds that had one of your own when it was read.
  const unlisted = gallery.savedIds.size > 0 && !kind.templates.some((item) => item.own);
  useEffect(() => {
    if (unlisted) void onFirstSaved();
  }, [onFirstSaved, unlisted]);
  const [editing, setEditing] = useState<RecordTemplate | null>(null);
  return (
    <ErpPanel
      title={surface.title}
      collapsible={false}
      landmark
      padded
      resetKeys={[kind.key]}
      actions={
        <ButtonLink
          to={createHref}
          size="xs"
          icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
        >
          Empty {nounInSentence(surface.noun)}
        </ButtonLink>
      }
    >
      <RecordTemplateGallery
        surface={surface}
        gallery={gallery}
        onEdit={setEditing}
        onPick={(template) => navigate(withTemplate(createHref, template.id))}
      />
      <RecordTemplateSave surface={surface} editing={editing} onClose={() => setEditing(null)} />
    </ErpPanel>
  );
}

function KindList({
  kinds,
  active,
  onChoose,
}: {
  readonly kinds: readonly ListedKind[];
  readonly active: string;
  readonly onChoose: (key: string) => void;
}) {
  // Beside the templates it is a list; above them it would be a scroller in a scroller.
  const beside = useMediaQuery('(min-width: 1024px)');
  const apps = useMemo(() => {
    const groups = new Map<string, ListedKind[]>();
    for (const kind of kinds) {
      const group = groups.get(kind.module.title);
      if (group) group.push(kind);
      else groups.set(kind.module.title, [kind]);
    }
    return [...groups];
  }, [kinds]);
  if (!beside) {
    return (
      <Field label="Kind of record">
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          value={active}
          onChange={(event) => onChoose(event.target.value)}
        >
          {apps.map(([title, group]) => (
            <optgroup key={title} label={title}>
              {group.map((kind) => (
                <option key={kind.key} value={kind.key}>
                  {`${kind.surface.title} (${formatCount(kind.templates.length)})`}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </Field>
    );
  }
  return (
    <nav
      aria-label="Kinds of record"
      className="sticky top-0 -m-1 flex max-h-[calc(100dvh-8rem)] flex-col gap-3 overflow-y-auto p-1"
    >
      {apps.map(([title, group]) => (
        <section key={title} aria-label={title}>
          <h2 className={cn(chromeText.xs, 'mb-1 px-2 font-semibold text-ink3')}>{title}</h2>
          <ul className="m-0 list-none p-0">
            {group.map((kind) => (
              <li key={kind.key}>
                <button
                  tabIndex={0}
                  type="button"
                  aria-current={kind.key === active || undefined}
                  onClick={() => onChoose(kind.key)}
                  className={cn(
                    chromeText.sm,
                    focusRing,
                    'flex w-full items-center justify-between gap-2 rounded-[var(--radius)] px-2 py-1 text-start pointer-coarse:min-h-11',
                    kind.key === active
                      ? 'bg-[var(--eh-soft)] font-medium text-[var(--eh-ink)]'
                      : 'text-ink2 hover:bg-panel2 hover:text-ink',
                  )}
                >
                  <span className="min-w-0 truncate">{kind.surface.title}</span>
                  <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                    {formatCount(kind.templates.length)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </nav>
  );
}

function FoundTemplates({
  kinds,
  query,
  onClear,
}: {
  readonly kinds: readonly ListedKind[];
  readonly query: string;
  readonly onClear: () => void;
}) {
  const found = useMemo(() => {
    const matches = matchTerms(query);
    return kinds.flatMap((kind) =>
      kind.templates
        .filter((item) =>
          matches(
            item.title,
            item.description ?? '',
            item.category ?? '',
            kind.surface.title,
            kind.surface.noun,
            kind.module.title,
          ),
        )
        .map((template) => ({ kind, template })),
    );
  }, [kinds, query]);
  return (
    <>
      <p role="status" className={cn(chromeText.xs, 'm-0 text-ink3')}>
        {found.length > MAX_FOUND
          ? `The first ${MAX_FOUND} of ${formatCount(found.length)}. Add a word to narrow it down.`
          : found.length > 0
            ? `${countOf(found.length, 'template')} found`
            : ''}
      </p>
      {found.length === 0 ? (
        <NoMatches
          query={query}
          hint="Try a kind of record, an app, or a word from the template."
          onClear={onClear}
        />
      ) : (
        <ul className="m-0 grid list-none grid-cols-1 gap-2 p-0 sm:grid-cols-2 xl:grid-cols-3">
          {found.slice(0, MAX_FOUND).map(({ kind, template }) => (
            <li key={`${kind.key}:${template.id}`} className="min-w-0">
              <Link
                to={withTemplate(kind.createHref, template.id)}
                className={cn(
                  focusRing,
                  'flex h-full flex-col gap-0.5 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2 no-underline transition-colors hover:border-edge2 motion-reduce:transition-none',
                )}
              >
                <span className={cn(chromeText.sm, 'font-medium text-ink')}>{template.title}</span>
                {template.description && (
                  <span className={cn(chromeText.xs, 'line-clamp-2 text-ink2')}>
                    {template.description}
                  </span>
                )}
                <span className={cn(chromeText.xs, 'mt-auto pt-0.5 text-ink3')}>
                  {template.own ? 'Yours · ' : ''}
                  {kind.surface.noun} · {kind.module.title}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

/**
 * `/erp/templates/start`: every ready-made starting point in the apps the
 * company has on, and the person's own. Picking one opens that record's form
 * already filled in.
 */
export default function StartFromTemplatePage() {
  const { kinds, loading, refresh } = useTemplateDirectory();
  const [kindParam, setKindParam] = useQueryParam('kind', '');
  const [query, setQuery] = useState('');
  const kind = kinds.find((item) => item.key === kindParam) ?? kinds[0];
  const total = kinds.reduce((sum, item) => sum + item.templates.length, 0);
  return (
    <ErpPage
      size="large"
      icon={SparklesIcon}
      eyebrow="Templates"
      title="Start from a template"
      description="Pick a ready-made record and change what you need, instead of filling in an empty form."
    >
      {kind ? (
        <ErpStack>
          <ErpToolbar
            label="Find a template"
            start={
              <SearchField
                label="Search every template"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-full max-w-sm"
                slashFocus
              />
            }
            end={
              <span className={cn(chromeText.sm, 'text-ink2')} aria-busy={loading || undefined}>
                {loading
                  ? 'Counting…'
                  : `${countOf(total, 'template')} for ${countOf(kinds.length, 'kind')} of record`}
              </span>
            }
          />
          {query.trim() ? (
            <FoundTemplates kinds={kinds} query={query} onClear={() => setQuery('')} />
          ) : (
            <ErpColumns template={COLUMNS}>
              <KindList kinds={kinds} active={kind.key} onChoose={setKindParam} />
              <KindTemplates key={kind.key} kind={kind} onFirstSaved={refresh} />
            </ErpColumns>
          )}
        </ErpStack>
      ) : (
        <EmptyStatePresentational
          icon={SparklesIcon}
          title="Nothing to start from here"
          description="Templates show up for the kinds of record you may add. Ask an administrator for access."
        />
      )}
    </ErpPage>
  );
}
