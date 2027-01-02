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
const WIDE_SECTION_THRESHOLD = 16;
const GROUPS = DOC_GROUPS.map((group) => {
  const sections = sectionsIn(group);
  const pages = sections.reduce((sum, section) => sum + sectionDocs(section.id).length, 0);
  return { group, sections, pages };
});

function SectionIcon({ section }: { readonly section: DocSection }) {
  const Icon = section.icon;
  return (
    <span aria-hidden="true" className="erp-chip grid size-8 shrink-0 place-items-center">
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
    <article className="erp-card flex h-full flex-col border p-3.5 motion-reduce:transition-none">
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
      <ul
        className={cn(
          'mt-2.5 border-t border-border-muted/60 pt-2',
          everyPage && order.length > WIDE_SECTION_THRESHOLD
            ? 'grid grid-cols-1 gap-x-6 gap-y-1 sm:grid-cols-2 lg:grid-cols-3'
            : 'flex flex-col gap-1',
        )}
      >
        {shown.map((id) => (
          <li key={id}>
            <Link
              to={docsPaths.doc(id)}
              className={cn(
                chromeText.xs,
                focusRing,
                'inline-block max-w-full truncate rounded-sm font-medium text-accent-text underline decoration-border-strong/60 underline-offset-2 transition-colors hover:decoration-current',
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
      description="How the Linear ERP is built: architecture, all 56 backend modules, suites, API reference, operations, add-ons, and ML."
    >
      <ErpStack>
        <section className="relative overflow-hidden rounded-[var(--erp-card-radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] px-4 py-4 sm:px-5 sm:py-5">
          <div
            aria-hidden="true"
            className="absolute inset-x-0 top-0 h-1 [background:var(--eh-grad)]"
          />
          <h2 className="text-xl font-semibold tracking-tight text-ink sm:text-[1.35rem]">
            Linear ERP Documentation
          </h2>
          <p className={cn(chromeText.sm, 'mt-1 max-w-[66ch] text-ink2')}>
            How the ERP is built and operated: backend and frontend architecture, every backend
            module, the eight business suites, HTTP API and rule contracts, add-ons, and the ML
            service.
          </p>
          <div
            data-print="hide"
            className="mt-3.5 flex flex-wrap items-center gap-[var(--erp-gap,0.75rem)]"
          >
            <SearchField className="w-full max-w-md" />
            <Link
              to={docsPaths.doc(DEFAULT_DOC_ID)}
              className={cn(
                focusRing,
                chromeText.sm,
                'inline-flex items-center gap-1.5 rounded-[var(--radius)] [background:var(--eh-grad)] px-3 py-1.5 font-semibold text-[var(--eh-contrast)] shadow-sm transition-opacity hover:opacity-95 active:scale-[0.98]',
              )}
            >
              Start with the backend
              <ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
            </Link>
            <Link
              to={docsPaths.doc('api-reference/http-api-surface')}
              className={cn(
                focusRing,
                chromeText.sm,
                'inline-flex items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel px-3 py-1.5 font-medium text-ink transition-colors hover:border-[var(--eh-line)] hover:bg-panel2',
              )}
            >
              API &amp; entities reference
            </Link>
          </div>
          <p className={cn(chromeText.xs, 'mt-2.5 flex items-center gap-1 text-ink3')}>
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
              <ErpGrid as="ul" min="21rem" label={`${group} sections`}>
                {sections.map((section) => {
                  const spanWide =
                    everyPage && sectionDocs(section.id).length > WIDE_SECTION_THRESHOLD;
                  return (
                    <li key={section.id} className={spanWide ? 'col-span-full' : undefined}>
                      <SectionCard section={section} everyPage={everyPage} />
                    </li>
                  );
                })}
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
