import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  ChevronRightIcon,
  LayoutGridIcon,
  ListIcon,
  SearchIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { countOf } from '@erp/kit/format';
import { DOC_CATALOG } from '../content/catalog';
import { ROW_FOCUS, ROW_LIST, ROW_PAD } from '../components/rows';
import { SearchField } from '../components/SearchField';
import { SavedDocs } from '../components/SavedDocs';
import { docEntry, sectionDocs } from '../lib/catalogIndex';
import { docsPaths } from '../lib/paths';
import {
  DEFAULT_DOC_ID,
  DOC_GROUPS,
  DOC_SECTIONS,
  sectionsIn,
  type DocSection,
} from '../lib/sections';

type LibraryView = 'cards' | 'list';

const VIEWS: readonly ViewToggleOption<LibraryView>[] = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'list', label: 'List', icon: ListIcon },
];
const VIEW_MODES = VIEWS.map((view) => view.value);
const PREVIEW_PAGES = 4;
const GROUPS = DOC_GROUPS.map((group) => {
  const sections = sectionsIn(group);
  const pages = sections.reduce((sum, section) => sum + sectionDocs(section.id).length, 0);
  return { group, sections, pages };
});

function SectionIcon({ section }: { readonly section: DocSection }) {
  const Icon = section.icon;
  return (
    <span
      aria-hidden="true"
      className="erp-chip erp-chip--solid grid size-8 shrink-0 place-items-center"
    >
      <Icon className="size-4" />
    </span>
  );
}

function SectionCard({
  section,
  everyPage,
}: {
  readonly section: DocSection;
  readonly everyPage: boolean;
}) {
  const order = sectionDocs(section.id);
  const first = order[0];
  const shown = everyPage ? order : order.slice(0, PREVIEW_PAGES);
  return (
    <article className="flex h-full flex-col rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)] transition-colors hover:border-[var(--eh-line)] motion-reduce:transition-none">
      <header className="flex items-start gap-2.5">
        <SectionIcon section={section} />
        <div className="min-w-0 flex-1">
          <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>
            {first ? (
              <Link
                to={docsPaths.doc(first)}
                className={cn(focusRing, 'rounded-sm hover:underline')}
              >
                {section.label}
              </Link>
            ) : (
              section.label
            )}
          </h3>
          <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
            {countOf(order.length, 'page')}
          </p>
        </div>
      </header>
      <p className={cn(chromeText.xs, 'mt-2 text-ink2')}>{section.blurb}</p>
      <ul className="mt-2 flex flex-col gap-0.5">
        {shown.map((id) => (
          <li key={id}>
            <Link
              to={docsPaths.doc(id)}
              className={cn(
                chromeText.xs,
                focusRing,
                'block truncate rounded-sm text-[var(--eh-ink)] hover:underline',
              )}
            >
              {docEntry(id)?.title ?? id}
            </Link>
          </li>
        ))}
      </ul>
      {order.length > shown.length && first && (
        <Link
          to={docsPaths.doc(first)}
          className={cn(
            chromeText.xs,
            focusRing,
            'mt-auto inline-flex items-center gap-1 self-start rounded-sm pt-2 text-ink3 hover:text-ink',
          )}
        >
          All {countOf(order.length, 'page')}
          <ArrowRightIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
        </Link>
      )}
    </article>
  );
}

function SectionRow({ section }: { readonly section: DocSection }) {
  const order = sectionDocs(section.id);
  const first = order[0];
  const body = (
    <>
      <SectionIcon section={section} />
      <span className="min-w-0 flex-1">
        <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>{section.label}</span>
        <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{section.blurb}</span>
      </span>
      <span className={cn(chromeText.xs, 'erp-num shrink-0 text-ink3')}>
        {countOf(order.length, 'page')}
      </span>
    </>
  );
  const rowClass = cn(ROW_PAD, 'flex items-center gap-3');
  return (
    <li>
      {first ? (
        <Link
          to={docsPaths.doc(first)}
          className={cn(
            ROW_FOCUS,
            rowClass,
            'transition-colors hover:bg-[var(--eh-soft)] motion-reduce:transition-none',
          )}
        >
          {body}
          <ChevronRightIcon
            aria-hidden="true"
            className="size-4 shrink-0 text-ink3 rtl:-scale-x-100"
          />
        </Link>
      ) : (
        <div className={rowClass}>{body}</div>
      )}
    </li>
  );
}

/** The library home: search, then every docs section by group. */
export default function DocsHomePage() {
  const [view, setView] = useViewMode<LibraryView>(VIEW_MODES, 'cards');
  const [everyPage, setEveryPage] = useScreenPref<boolean>('everyPage', false);
  return (
    <ErpPage
      size="default"
      title="Docs library"
      description="How the Linear ERP is built: its architecture and every backend module."
    >
      <ErpStack>
        <section className="relative overflow-hidden rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] px-[calc(var(--hpad,1rem)*1.25)] py-[calc(var(--erp-section-gap,1.25rem)*1.25)]">
          <div
            aria-hidden="true"
            className="absolute inset-x-0 top-0 h-1 bg-[image:var(--eh-grad)]"
          />
          <h2 className="text-[1.5rem] font-bold tracking-tight text-ink">
            Linear ERP Documentation
          </h2>
          <p className={cn(chromeText.sm, 'mt-1 max-w-[60ch] text-ink2')}>
            How the ERP is built: backend and frontend architecture and every backend module. The
            platform's own guides live in each repository's docs folder.
          </p>
          <div
            data-print="hide"
            className="mt-[var(--erp-section-gap,1rem)] flex flex-wrap items-center gap-[var(--erp-gap,0.75rem)]"
          >
            <SearchField className="w-full max-w-md" />
            <Link
              to={docsPaths.doc(DEFAULT_DOC_ID)}
              className={cn(
                focusRing,
                chromeText.sm,
                'inline-flex items-center gap-1.5 rounded-[var(--radius)] bg-[image:var(--eh-grad)] px-3 py-1.5 font-semibold text-[var(--eh-contrast)] shadow-sm hover:opacity-95',
              )}
            >
              Start with the backend
              <ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
            </Link>
          </div>
          <p className={cn(chromeText.xs, 'mt-3 flex items-center gap-1 text-ink3')}>
            <SearchIcon aria-hidden="true" className="size-3" data-print="hide" />
            {countOf(DOC_CATALOG.length, 'page')} across {countOf(DOC_SECTIONS.length, 'section')}.{' '}
            <span data-print="hide">Press / to search.</span>
          </p>
        </section>

        <SavedDocs />
        <ErpToolbar
          sticky
          label="Library layout"
          start={
            <p className={cn(chromeText.xs, 'font-semibold tracking-wide text-ink3 uppercase')}>
              Browse by section
            </p>
          }
          end={
            <>
              {view === 'cards' && (
                <ErpSwitch label="Every page" checked={everyPage} onChange={setEveryPage} />
              )}
              <ViewToggle label="Library view" options={VIEWS} value={view} onChange={setView} />
            </>
          }
        />

        {GROUPS.map(({ group, sections, pages }) => (
          <ErpSection
            key={group}
            title={group}
            description={`${countOf(sections.length, 'section')} · ${countOf(pages, 'page')}`}
            padded={view === 'cards'}
            landmark
            resetKeys={[view, everyPage]}
          >
            {view === 'cards' ? (
              <ErpGrid as="ul" min="18rem" label={`${group} sections`}>
                {sections.map((section) => (
                  <li key={section.id}>
                    <SectionCard section={section} everyPage={everyPage} />
                  </li>
                ))}
              </ErpGrid>
            ) : (
              <ul aria-label={`${group} sections`} className={ROW_LIST}>
                {sections.map((section) => (
                  <SectionRow key={section.id} section={section} />
                ))}
              </ul>
            )}
          </ErpSection>
        ))}
      </ErpStack>
    </ErpPage>
  );
}
