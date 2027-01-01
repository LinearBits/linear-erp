import { useMemo, useState } from 'react';
import {
  ArrowRightIcon,
  Grid3x3Icon,
  LayoutGridIcon,
  LayoutTemplateIcon,
  ShieldCheckIcon,
  Table2Icon,
} from 'lucide-react';
import {
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import { countOf, formatCount, showingOf } from '@erp/kit/format';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpEmpty, ErpGrid, ErpStack, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { StatTile } from '@erp/components/charts/StatParts';
import { roleLabel } from '../lib/roles';
import {
  areaCount,
  filterTemplates,
  loadBaseRoles,
  loadTemplates,
  templateCategories,
  type RoleTemplate,
} from '../lib/roleTemplates';
import type { CursorMark } from '../components/cursorMark';
import { RoleTemplateDetail } from './RoleTemplateDetail';

const CARD_MIN = '17rem';
const VIEWS = ['cards', 'table'] as const;
type TemplateView = (typeof VIEWS)[number];
const VIEW_OPTIONS = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'table', label: 'Table', icon: Table2Icon },
] as const;

const TEMPLATE_COLUMNS: readonly DataTableColumn<RoleTemplate>[] = [
  {
    key: 'name',
    header: 'Template',
    render: (t) => <span className="font-medium text-ink">{t.name}</span>,
  },
  {
    key: 'category',
    header: 'Area of work',
    render: (t) => (
      <Chip tone="accent" icon={null}>
        {humanize(t.category)}
      </Chip>
    ),
  },
  {
    key: 'base',
    header: 'Based on',
    render: (t) => (t.baseRole ? roleLabel(t.baseRole) : <span className="text-ink3">—</span>),
  },
  {
    key: 'areas',
    header: 'Areas',
    align: 'right',
    render: (t) => formatCount(areaCount(t.index)),
  },
  {
    key: 'usage',
    header: 'Roles made',
    align: 'right',
    render: (t) => formatCount(t.usage),
  },
];

function TemplateCard({
  template,
  onOpen,
  cursor,
}: {
  readonly template: RoleTemplate;
  readonly onOpen: () => void;
  readonly cursor: CursorMark;
}) {
  return (
    <button
      type="button"
      onClick={onOpen}
      tabIndex={0}
      {...cursor}
      className={cn(
        focusRing,
        'erp-cursor-row group flex h-full w-full flex-col gap-1.5 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)] text-start transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)] motion-reduce:transition-none',
      )}
    >
      <span className="flex items-center gap-2">
        <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-semibold text-ink')}>
          {template.name}
        </span>
        <ArrowRightIcon
          aria-hidden="true"
          className="size-3.5 text-ink3 transition-transform group-hover:translate-x-0.5 motion-reduce:transition-none rtl:-scale-x-100 rtl:group-hover:-translate-x-0.5"
        />
      </span>
      <span className={cn(chromeText.xs, 'line-clamp-2 text-ink3')}>
        {template.description || 'No description.'}
      </span>
      <span className="mt-auto flex flex-wrap items-center gap-1.5 pt-1">
        <Chip tone="accent" icon={null}>
          {humanize(template.category)}
        </Chip>
        {template.baseRole && (
          <Chip tone="muted" icon={null}>
            {`On ${roleLabel(template.baseRole)}`}
          </Chip>
        )}
        <span className={cn(chromeText.xs, 'erp-num ms-auto text-ink3')}>
          {countOf(areaCount(template.index), 'area')}
        </span>
      </span>
    </button>
  );
}

/**
 * `/erp/access/role-templates`: starting points for custom roles (`RoleTemplate`),
 * each with what it adds to the built-in role it is based on. A template grants
 * nothing by itself; "Create a role" makes a custom role with its grants
 * (`createCustomRole`), minus any the creator's own role does not hold.
 */
export default function RoleTemplatesPage() {
  const [view, setView] = useViewMode<TemplateView>(VIEWS, 'cards');
  const [query, setQuery] = useQueryText('q');
  const [category, setCategory] = useQueryParam('category', '');
  const [openId, setOpenId] = useQueryParam('template', '');
  const templates = useReviewResource('access:role-templates', loadTemplates);
  const baseRoles = useReviewResource(openId ? 'access:role-templates:base' : null, loadBaseRoles);
  const error = templates.lastError || templates.error;
  const baseError = baseRoles.lastError || baseRoles.error;
  const all = useMemo(() => templates.data ?? [], [templates.data]);
  const categories = useMemo(() => templateCategories(all), [all]);
  const shown = useMemo(() => filterTemplates(all, query, category), [all, query, category]);
  const totalUsage = useMemo(() => all.reduce((sum, t) => sum + t.usage, 0), [all]);
  const open = (openId && all.find((t) => t.id === openId)) || null;
  const ready = !templates.loading && !error;
  const openTemplate = (t: RoleTemplate) => {
    if (ready) setOpenId(t.id);
  };
  const cursor = useListCursor(shown, (t) => t.id, { onOpen: openTemplate });
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const closeTemplate = () =>
    guard(() => {
      setDirty(false);
      setOpenId(null);
    });
  const filtered = noMatchesEmpty({
    query,
    onClear: () => {
      setQuery('');
      setCategory(null);
    },
    clearLabel: 'Show every template',
    title: 'No template matches',
    hint: 'Try another word, or show every area of work.',
  });

  return (
    <ErpPage
      size="large"
      icon={LayoutTemplateIcon}
      eyebrow="People and access"
      title="Role templates"
      description="Ready-made sets of permissions to start a custom role from, compared with the role each is based on."
      actions={
        <>
          <ButtonLink
            to={erpModulePath('access', 'matrix')}
            variant="quiet"
            icon={<Grid3x3Icon className="size-3.5" />}
          >
            Permission matrix
          </ButtonLink>
          <RefreshButton
            loading={templates.loading}
            onClick={templates.reload}
            updatedAt={templates.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {templates.data ? (
          <KpiRow label="Templates at a glance" className="xl:grid-cols-3" busy={templates.loading}>
            <StatTile label="Templates" value={formatCount(all.length)} icon={LayoutTemplateIcon} />
            <StatTile label="Areas of work" value={formatCount(categories.length)} />
            <StatTile label="Roles made from them" value={formatCount(totalUsage)} />
          </KpiRow>
        ) : (
          !templates.error && <KpiStripSkeleton count={3} />
        )}
        <ErpStack tight>
          <ErpToolbar
            label="Filter templates"
            sticky
            start={
              <>
                <SearchField
                  value={query}
                  onChange={setQuery}
                  label="Search templates"
                  placeholder="Name, area or permission"
                  className="max-w-xs min-w-[12rem] flex-1"
                  slashFocus
                />
                {categories.length > 1 && (
                  <Segments
                    label="Area of work"
                    value={category}
                    onChange={(value) => setCategory(value, { push: true })}
                    options={[
                      { value: '', label: 'All', count: all.length },
                      ...categories.map(([value, count]) => ({
                        value,
                        label: humanize(value),
                        count,
                      })),
                    ]}
                  />
                )}
              </>
            }
            end={
              <>
                {templates.data && (
                  <span className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                    {showingOf(shown.length, all.length, 'template')}
                  </span>
                )}
                <ViewToggle
                  label="Show templates as"
                  options={VIEW_OPTIONS}
                  value={view}
                  onChange={setView}
                />
              </>
            }
          />
          {templates.data && error && (
            <RefreshFailed
              quiet
              what="the role templates"
              error={error}
              onRetry={templates.reload}
            />
          )}
          {error && !templates.data ? (
            <LoadFailed
              title="Role templates could not load"
              error={error}
              onRetry={templates.reload}
            />
          ) : !templates.data ? (
            <ErpGrid min={CARD_MIN} role="status" aria-label="Loading role templates">
              {[0, 1, 2, 3, 4, 5].map((i) => (
                <Skeleton key={i} className="h-24" />
              ))}
            </ErpGrid>
          ) : shown.length === 0 ? (
            all.length === 0 ? (
              <EmptyStatePresentational
                icon={LayoutTemplateIcon}
                title="No role templates yet"
                description="A template is a ready set of permissions to start a custom role from. The roles you have are under Roles."
              >
                <ButtonLink
                  to={erpModulePath('access', 'roles')}
                  variant="quiet"
                  icon={<ShieldCheckIcon className="size-3.5" />}
                >
                  Open Roles
                </ButtonLink>
              </EmptyStatePresentational>
            ) : (
              <ErpEmpty className="py-5" {...filtered} />
            )
          ) : view === 'table' ? (
            <DataTable
              label="Role templates"
              columns={TEMPLATE_COLUMNS}
              rows={shown}
              rowKey={(t) => t.id}
              onRowActivate={openTemplate}
              activeKey={cursor.activeKey ?? (openId || null)}
              empty={filtered}
            />
          ) : (
            <ErpGrid as="ul" min={CARD_MIN} label="Role templates">
              {shown.map((t) => (
                <li key={t.id}>
                  <TemplateCard
                    template={t}
                    onOpen={() => openTemplate(t)}
                    cursor={cursor.rowProps(t.id)}
                  />
                </li>
              ))}
            </ErpGrid>
          )}
        </ErpStack>
      </ErpStack>
      <Sheet
        size="lg"
        open={open !== null}
        onClose={closeTemplate}
        title={open?.name ?? ''}
        subtitle="Role template"
      >
        {open && (
          <>
            {baseError && (
              <div className="mb-2 flex flex-wrap items-center gap-2" role="status">
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  Base role details could not load; comparison may be incomplete.
                </span>
                <RefreshButton
                  label="Retry"
                  loading={baseRoles.loading}
                  onClick={baseRoles.reload}
                />
              </div>
            )}
            <RoleTemplateDetail
              key={open.id}
              template={open}
              base={baseRoles.data?.get(open.baseRole)}
              baseLoading={baseRoles.loading}
              blocked={!ready || Boolean(baseError || baseRoles.loading)}
              templates={all}
              onDirtyChange={setDirty}
              guard={guard}
            />
          </>
        )}
      </Sheet>
      {prompt}
    </ErpPage>
  );
}
