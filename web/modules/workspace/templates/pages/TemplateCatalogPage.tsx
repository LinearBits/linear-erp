import { useMemo, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  FileTextIcon,
  LayoutGridIcon,
  LayoutTemplateIcon,
  ListIcon,
  PackageIcon,
  PuzzleIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyStatePresentational, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatDate, showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { KpiStripSkeleton, LoadFailed as LoadFailedLine } from '@erp/components/CommerceBlocks';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Timestamp } from '@erp/components/Timestamp';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import {
  DOCUMENT_KINDS,
  filterTemplates,
  readTemplateRows,
  summarizeKinds,
  type DocumentKind,
  type PartialRow,
  type TemplateRow,
} from '../lib/catalog';
import type { PreviewTarget } from '../lib/preview';
import { loadPartials, newPartialPath } from '../lib/requests';
import { KindCard } from '../components/KindCard';
import { PartialSheet } from '../components/PartialSheet';
import { PreviewSheet } from '../components/PreviewSheet';
import { StarterTemplatesSection } from '../components/StarterTemplatesSection';
import { TemplateTable } from '../components/TemplateTable';

const TEMPLATE_LIMIT = 200;
const CARD_MIN = '15rem';

type KindFilter = DocumentKind | '';
type View = 'cards' | 'table';

const KIND_FILTERS: readonly KindFilter[] = DOCUMENT_KINDS.map((k) => k.value);

const VIEWS = [
  { value: 'cards', label: 'By document type', icon: LayoutGridIcon },
  { value: 'table', label: 'Every template', icon: ListIcon },
] as const;
const VIEW_VALUES: readonly View[] = VIEWS.map((v) => v.value);

const PARTIAL_COLUMNS: readonly DataTableColumn<PartialRow>[] = [
  {
    key: 'name',
    header: 'Partial',
    render: (p) => <span className="font-mono text-ink">{`{{> ${p.name}}}`}</span>,
  },
  {
    key: 'description',
    header: 'What it is',
    render: (p) => p.description || <span className="text-ink3">—</span>,
  },
  {
    key: 'lines',
    header: 'Lines',
    align: 'right',
    render: (p) => (
      <span className="erp-num">{formatCount(p.content ? p.content.split('\n').length : 0)}</span>
    ),
  },
];

const LINK = cn(chromeText.sm, focusRing, 'font-medium text-[var(--eh-ink)] underline');

function NoTemplates({ canCreate }: { readonly canCreate: boolean }) {
  return (
    <EmptyStatePresentational
      icon={FileTextIcon}
      title={canCreate ? 'Make your first template' : 'No templates of your own yet'}
      description={
        canCreate
          ? 'Every document prints with the standard layout. Copy it into a new template to change how documents look.'
          : 'Every document prints with the standard layout.'
      }
    >
      <ButtonLink to={erpModulePath('templates', 'standard')}>Open the standard layout</ButtonLink>
    </EmptyStatePresentational>
  );
}

/**
 * `/erp/templates/catalog`: what each document type prints with, every
 * template and partial the company keeps, and a rendered preview of any of
 * them against sample data (`POST /templates/preview`).
 */
export default function TemplateCatalogPage() {
  const can = useErpCan();
  // Partials are written with update rights (POST /templates/partials needs template:edit).
  const canEditPartials = can('templates:update');
  const canCreate = can('templates:create');
  const [kind, setKind] = useQueryParam<KindFilter>('kind', '', { allowed: KIND_FILTERS });
  const [query, setQuery] = useQueryText('q');
  const [view, setView] = useViewMode<View>(VIEW_VALUES, 'cards');
  const [showInactive, setShowInactive] = useScreenPref<boolean>('inactive', true);
  const [preview, setPreview] = useState<PreviewTarget | null>(null);
  const [partialId, setPartialId] = useState('');
  const [partialQuery, setPartialQuery] = useState('');
  const templates = useReviewResource('templates:catalog', async (signal) => {
    const page = await listEntities('Template', {
      size: TEMPLATE_LIMIT,
      sort: '-updated_at',
      fields: ['id', 'name', 'category', 'is_default', 'is_active', 'updated_at', 'description'],
      signal,
    });
    return { rows: readTemplateRows(page.items), total: page.total };
  });
  const partials = useReviewResource('templates:catalog:partials', loadPartials);
  const partial = partials.data?.find((item) => item.id === partialId) ?? null;
  const search = partialQuery.trim().toLocaleLowerCase();
  const filteredPartials = (partials.data ?? []).filter(
    (item) =>
      !search ||
      [item.name, item.description, item.content].some((value) =>
        value.toLocaleLowerCase().includes(search),
      ),
  );
  const rows: readonly TemplateRow[] = useMemo(() => templates.data?.rows ?? [], [templates.data]);
  const total = Math.max(templates.data?.total ?? 0, rows.length);
  const kinds = useMemo(() => summarizeKinds(rows), [rows]);
  const listed = useMemo(
    () => filterTemplates(rows, kind, showInactive, query),
    [rows, kind, showInactive, query],
  );
  const shown = kind ? kinds.filter((k) => k.kind === kind) : kinds;
  const active = useMemo(() => rows.filter((r) => r.isActive).length, [rows]);
  const withDefault = kinds.filter((k) => k.defaultTemplate).length;
  const latest = rows[0];
  const limitNote =
    total > rows.length
      ? `${showingOf(rows.length, total, 'template')}, the ones changed most recently.`
      : null;

  const clearFilters = () => {
    setKind(null);
    setQuery('');
    setShowInactive(true);
  };

  const partialsTile =
    partials.data || partials.error ? (
      <StatTile
        label="Partials"
        value={partials.error && !partials.data ? '—' : formatCount(partials.data?.length ?? 0)}
        hint="Shared blocks templates include"
      />
    ) : (
      <StatTileSkeleton />
    );

  let kpis: ReactNode;
  if (templates.data) {
    kpis = (
      <KpiRow
        label="Template summary"
        busy={templates.loading}
        className="sm:grid-cols-2 lg:grid-cols-4"
      >
        <StatTile
          label="Templates"
          value={formatCount(total)}
          hint={`${formatCount(active)} active`}
        />
        <StatTile
          label="Own defaults"
          value={`${formatCount(withDefault)} of ${formatCount(DOCUMENT_KINDS.length)}`}
          hint={
            withDefault < DOCUMENT_KINDS.length
              ? 'Others print the standard layout'
              : 'Every document type'
          }
        />
        <StatTile
          label="Last changed"
          value={
            latest && formatDate(latest.updatedAt) ? (
              <Timestamp value={latest.updatedAt} show="date" />
            ) : (
              '—'
            )
          }
          hint={latest?.name ?? 'No templates yet'}
        />
        {partialsTile}
      </KpiRow>
    );
  } else if (templates.error) {
    kpis = (
      <KpiRow label="Template summary" className="sm:grid-cols-2 lg:grid-cols-4">
        {partialsTile}
      </KpiRow>
    );
  } else {
    kpis = <KpiStripSkeleton count={4} />;
  }

  let body: ReactNode;
  if (templates.error && !templates.data) {
    body = (
      <LoadFailed
        title="Could not load the templates"
        error={templates.error}
        onRetry={templates.reload}
      />
    );
  } else if (view === 'table' && templates.data && rows.length === 0) {
    body = <NoTemplates canCreate={canCreate} />;
  } else if (view === 'table') {
    body = (
      <ErpSection
        id="all-templates"
        title="Templates"
        count={templates.data ? listed.length : undefined}
        landmark
        resetKeys={[kind, showInactive, query]}
      >
        <TemplateTable
          rows={listed}
          loading={!templates.data}
          onPreview={setPreview}
          empty={noMatchesEmpty({
            title: 'No templates to show',
            hint: 'Pick another document type, or show inactive templates.',
            onClear: clearFilters,
          })}
        />
        {limitNote && (
          <p className={cn(chromeText.xs, 'border-t border-edge px-3 py-2 text-ink3')}>
            {limitNote}
          </p>
        )}
      </ErpSection>
    );
  } else if (!templates.data) {
    body = (
      <ErpGrid min={CARD_MIN} fit aria-busy="true">
        {Array.from({ length: DOCUMENT_KINDS.length }, (_, i) => (
          <Skeleton key={i} className="h-44" ariaLabel="Loading templates" />
        ))}
      </ErpGrid>
    );
  } else {
    body = (
      <>
        <ErpGrid min={CARD_MIN} fit>
          {shown.map((summary) => (
            <KindCard
              key={summary.kind}
              summary={summary}
              showInactive={showInactive}
              query={query}
              onPreview={setPreview}
            />
          ))}
        </ErpGrid>
        {limitNote && <p className={cn(chromeText.xs, 'text-ink3')}>{limitNote}</p>}
        {rows.length === 0 && <NoTemplates canCreate={canCreate} />}
      </>
    );
  }

  return (
    <ErpPage
      size="large"
      icon={LayoutTemplateIcon}
      eyebrow="Templates"
      title="Template catalog"
      description="See what each document prints with, pick a ready-made layout, or change a copy to fit your company."
      actions={
        <>
          <RefreshButton
            loading={templates.loading || partials.loading}
            onClick={() => {
              templates.reload();
              partials.reload();
            }}
            updatedAt={[templates.updatedAt, partials.updatedAt]}
          />
          <ButtonLink
            to={erpModulePath('templates', 'packs')}
            variant="primary"
            icon={<PackageIcon aria-hidden="true" className="size-3.5" />}
          >
            Industry packs
          </ButtonLink>
        </>
      }
    >
      <ErpStack>
        {kpis}

        <ErpToolbar
          label="Templates to show"
          sticky
          start={
            <>
              <SearchField
                label="Search templates and layouts"
                placeholder="Search, for example “hours” or “Arabic”"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                slashFocus
                className="w-full sm:w-72"
              />
              <Segments
                label="Document type"
                options={[
                  { value: '' as KindFilter, label: 'All', count: rows.length },
                  ...kinds.map((k) => ({
                    value: k.kind as KindFilter,
                    label: k.label,
                    count: k.total,
                  })),
                ]}
                value={kind}
                onChange={setKind}
              />
            </>
          }
          end={
            <>
              <ErpSwitch
                label="Inactive templates"
                checked={showInactive}
                onChange={setShowInactive}
              />
              <ViewToggle label="Catalog layout" options={VIEWS} value={view} onChange={setView} />
            </>
          }
        />

        {templates.error && templates.data && (
          <LoadFailedLine
            quiet
            what="the templates"
            error={templates.error}
            onRetry={templates.reload}
          />
        )}
        {body}

        <StarterTemplatesSection
          kind={kind}
          query={query}
          existing={templates.data}
          onPreview={setPreview}
          onInstalled={templates.reload}
          onClear={clearFilters}
        />

        <ErpSection
          title="Partials"
          description={<>Blocks a template includes with {'{{> name}}'}</>}
          count={partials.data ? filteredPartials.length : undefined}
          actions={
            partials.data?.length ? (
              <SearchField
                label="Search partials"
                placeholder="Name, description or markup"
                className="w-56 max-w-full"
                value={partialQuery}
                onChange={setPartialQuery}
                onClear={() => setPartialQuery('')}
              />
            ) : undefined
          }
          landmark
        >
          {partials.error && !partials.data ? (
            <LoadFailed
              title="Could not load the partials"
              error={partials.error}
              onRetry={partials.reload}
              bare
            />
          ) : (
            <>
              {partials.error && (
                <LoadFailedLine
                  quiet
                  what="the partials"
                  error={partials.error}
                  onRetry={partials.reload}
                  className="m-[var(--erp-panel-pad,0.75rem)] mb-0"
                />
              )}
              <DataTable
                label="Template partials"
                columns={PARTIAL_COLUMNS}
                rows={filteredPartials}
                rowKey={(p) => p.id}
                loading={partials.loading}
                failed={partials.error !== null}
                onRowActivate={(item) => setPartialId(item.id)}
                empty={
                  search
                    ? noMatchesEmpty({
                        title: 'No matching partials',
                        clearLabel: 'Clear partial search',
                        onClear: () => setPartialQuery(''),
                      })
                    : {
                        icon: <PuzzleIcon />,
                        title: 'No partials yet',
                        hint: 'A partial is a block (a header, a totals table) several templates share.',
                        ...(canEditPartials
                          ? {
                              action: (
                                <Link to={newPartialPath()} className={LINK}>
                                  Add one in the designer
                                </Link>
                              ),
                            }
                          : {}),
                      }
                }
              />
            </>
          )}
        </ErpSection>
      </ErpStack>

      <PreviewSheet target={templates.data ? preview : null} onClose={() => setPreview(null)} />
      <PartialSheet
        partial={partial}
        rows={partials.data ?? []}
        onOpen={setPartialId}
        onClose={() => setPartialId('')}
      />
    </ErpPage>
  );
}
