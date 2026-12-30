import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightIcon, ListTreeIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpPage } from '@erp/components/ErpPage';
import { NoMatches } from '@erp/components/HubParts';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import {
  groupSettings,
  searchSettings,
  settingHref,
  type SettingsPageGroup,
} from '../lib/settingsSearch';
import {
  SettingsResults,
  SettingsSearchField,
  useSettingsSearch,
  useVisibleSettings,
} from '../components/SettingsFinder';

type IndexSection = SettingsPageGroup['sections'][number];

/** A section whose only setting carries its own name needs no heading of its own. */
function needsHeading(section: IndexSection, page: string): boolean {
  const only = section.entries.length === 1 ? section.entries[0] : undefined;
  return section.title !== page && only?.label !== section.title;
}

function PagePanel({
  group,
  showHints,
}: {
  readonly group: SettingsPageGroup;
  readonly showHints: boolean;
}) {
  const count = group.sections.reduce((sum, section) => sum + section.entries.length, 0);
  return (
    <ErpSection
      title={group.page}
      count={count}
      padded
      className="mb-[var(--erp-gap,0.5rem)] break-inside-avoid"
      actions={
        <ButtonLink
          to={group.to}
          variant="quiet"
          size="xs"
          aria-label={`Open ${group.page}`}
          title={`Open ${group.page}`}
        >
          <ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
        </ButtonLink>
      }
    >
      <div className="flex flex-col gap-2">
        {group.sections.map((section) => (
          <section key={section.title} className="flex flex-col gap-0.5">
            {needsHeading(section, group.page) && (
              <h3
                className={cn(
                  chromeText.xs,
                  'font-semibold tracking-wide text-[var(--eh-ink)] uppercase',
                )}
              >
                {section.title}
              </h3>
            )}
            <ul className="flex flex-col">
              {section.entries.map((entry) => (
                <li key={entry.id}>
                  <Link
                    to={settingHref(entry)}
                    title={entry.hint}
                    className={cn(
                      focusRing,
                      'flex min-h-8 flex-col justify-center rounded px-1 py-0.5 text-ink2 hover:bg-[var(--eh-soft)] hover:text-ink',
                    )}
                  >
                    <span className={cn(chromeText.sm, 'block truncate')}>{entry.label}</span>
                    {showHints && entry.hint && (
                      <span className={cn(chromeText.xs, 'block text-ink3')}>{entry.hint}</span>
                    )}
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    </ErpSection>
  );
}

/**
 * `/erp/settings/all`: every setting the viewer can open, by page and panel,
 * with one search box that drives the list from the keyboard (type, ↑/↓,
 * Enter). Opening a setting lands on its page with the control focused. The
 * query lives in the URL (`?q=`), so a search is a link.
 */
export default function SettingsIndexPage() {
  const entries = useVisibleSettings();
  const groups = useMemo(() => groupSettings(entries), [entries]);
  const [area, setArea] = useQueryParam('area', '');
  const [section, setSection] = useQueryParam('section', '');
  const selected = groups.find((group) => group.page === area);
  const selectedSection = selected?.sections.find((item) => item.title === section);
  const scoped = useMemo(
    () =>
      selectedSection?.entries ??
      (selected ? entries.filter((entry) => entry.page === selected.page) : entries),
    [entries, selected, selectedSection],
  );
  const search = useSettingsSearch(scoped);
  const { query, finder } = search;
  const [showHints, setShowHints] = useScreenPref<boolean>('hints', false);

  const shown =
    selectedSection && selected
      ? [{ ...selected, sections: [selectedSection] }]
      : selected
        ? [selected]
        : groups;
  const matching = useMemo(
    () => (query.trim() ? searchSettings(entries, query) : entries),
    [entries, query],
  );
  const link = new URL(erpModulePath('settings', 'all'), window.location.origin);
  if (selected) link.searchParams.set('area', selected.page);
  if (selectedSection) link.searchParams.set('section', selectedSection.title);
  if (query.trim()) link.searchParams.set('q', query.trim());
  return (
    <ErpPage
      size="small"
      icon={ListTreeIcon}
      eyebrow="Settings"
      title="All settings"
      description={
        selected
          ? `${countOf(scoped.length, 'setting')} in ${selected.page}${selectedSection ? ` · ${selectedSection.title}` : ''}. Select All pages to search every area.`
          : `${countOf(entries.length, 'setting')} on ${countOf(groups.length, 'page')}. Type to search, use ↑ ↓ to choose, then Enter to open.`
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Find and show settings"
          sticky
          start={
            <SettingsSearchField
              search={search}
              label="Find a setting"
              placeholder="Find a setting: currency, returns, two-step, payroll…"
              large
              autoFocus
            />
          }
          end={
            <>
              {groups.length > 1 && (
                <select
                  className={cn(INPUT_CLS, 'erp-select min-w-0 max-w-[min(100%,15rem)]')}
                  aria-label="Settings page"
                  value={selected?.page ?? ''}
                  onChange={(event) => {
                    finder.setActive(0);
                    setArea(event.target.value || null, { resets: ['section'] });
                  }}
                >
                  <option value="">All pages ({matching.length})</option>
                  {groups.map((group) => (
                    <option key={group.page} value={group.page}>
                      {group.page} ({matching.filter((entry) => entry.page === group.page).length})
                    </option>
                  ))}
                </select>
              )}
              {selected && selected.sections.length > 1 && (
                <select
                  aria-label="Settings section"
                  value={selectedSection?.title ?? ''}
                  className={cn(INPUT_CLS, 'erp-select min-w-0 max-w-[min(100%,15rem)]')}
                  onChange={(event) => {
                    finder.setActive(0);
                    setSection(event.target.value || null);
                  }}
                >
                  <option value="">All sections</option>
                  {selected.sections.map((item) => (
                    <option key={item.title} value={item.title}>
                      {item.title}
                    </option>
                  ))}
                </select>
              )}
              <CopyButton label="Copy settings link" value={link.href} />
              {!query.trim() && (
                <ErpSwitch label="Descriptions" checked={showHints} onChange={setShowHints} />
              )}
            </>
          }
        />

        {entries.length === 0 ? (
          <EmptyState
            title="No settings available"
            hint="Your role and the active apps determine which settings you can open."
          />
        ) : query.trim() ? (
          finder.results.length > 0 ? (
            <PanelBoundary what="the matching settings" resetKeys={[query]}>
              <SettingsResults
                finder={finder}
                query={query}
                footer={
                  <p className={cn(chromeText.xs, 'text-ink3')} aria-live="polite">
                    {`${formatCount(finder.results.length)} ${finder.results.length === 1 ? 'setting matches' : 'settings match'}.`}
                  </p>
                }
              />
            </PanelBoundary>
          ) : (
            <NoMatches
              title={`No setting matches “${query.trim()}”`}
              hint={
                selectedSection
                  ? `Searching ${selectedSection.title}. Select All sections to include the rest of this page.`
                  : selected
                    ? `Searching ${selected.page}. Select All pages to include other settings.`
                    : 'Try a shorter word, like tax, till or leave.'
              }
              onClear={search.clear}
              clearLabel="Clear search"
            />
          )
        ) : (
          <div
            className={cn(
              'columns-1 gap-[var(--erp-gap,0.5rem)]',
              selected ? 'max-w-3xl' : 'md:columns-2 2xl:columns-3',
            )}
          >
            {shown.map((group) => (
              <PagePanel key={group.page} group={group} showHints={showHints} />
            ))}
          </div>
        )}
        <p className={cn(chromeText.xs, 'text-ink3')} data-print="hide">
          To see each area with its current values, visit{' '}
          <Link className="text-[var(--eh-ink)] underline" to={erpModulePath('settings')}>
            the settings overview
          </Link>
          .
        </p>
      </ErpStack>
    </ErpPage>
  );
}
